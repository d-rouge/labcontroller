// Package openai answers with the models of OpenAI, through the Responses API.
package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/d-rouge/labcontroller/internal/assistant"
)

const (
	// maxOutput also covers the reasoning, which is not returned in clear.
	maxOutput  = 25000
	maxCalls   = 8
	retryPause = time.Second
)

var errorCode = regexp.MustCompile(`^[a-z0-9_]{1,60}$`)

// Provider calls the Responses API with the key of whoever pays for the assistant.
type Provider struct {
	client              *http.Client
	address, key, model string
}

// New prepares the calls, without contacting the service.
func New(client *http.Client, address, key, model string) *Provider {
	return &Provider{client: client, address: address, key: key, model: model}
}

type request struct {
	Model        string `json:"model"`
	Instructions string `json:"instructions"`
	Input        []any  `json:"input"`
	Tools        []tool `json:"tools,omitempty"`
	ToolChoice   string `json:"tool_choice"`
	MaxOutput    int    `json:"max_output_tokens"`
	Reasoning    struct {
		Effort string `json:"effort"`
	} `json:"reasoning"`
	// Store is always sent: when it is missing, the service keeps the conversation for later retrieval.
	Store bool `json:"store"`
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type tool struct {
	Type        string         `json:"type"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
	Strict      bool           `json:"strict"`
}

type callResult struct {
	Type   string `json:"type"`
	CallID string `json:"call_id"`
	Output string `json:"output"`
}

type response struct {
	Status     string `json:"status"`
	Incomplete struct {
		Reason string `json:"reason"`
	} `json:"incomplete_details"`
	Error struct {
		Code string `json:"code"`
	} `json:"error"`
	Output []json.RawMessage `json:"output"`
	Usage  struct {
		Input   int64 `json:"input_tokens"`
		Details struct {
			Cached  int64 `json:"cached_tokens"`
			Written int64 `json:"cache_write_tokens"`
		} `json:"input_tokens_details"`
		Output int64 `json:"output_tokens"`
	} `json:"usage"`
}

type item struct {
	Type      string `json:"type"`
	Phase     string `json:"phase"`
	CallID    string `json:"call_id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
	Content   []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
}

// Answer sends the whole conversation at each call, because the service is told not to keep it.
func (p *Provider) Answer(ctx context.Context, question assistant.Request) (string, assistant.Usage, error) {
	next := request{Model: p.model, Instructions: question.Instructions, ToolChoice: "auto", MaxOutput: maxOutput}
	next.Reasoning.Effort = "medium"
	run := make(map[string]assistant.Tool, len(question.Tools))
	for _, t := range question.Tools {
		run[t.Name] = t
		next.Tools = append(next.Tools, tool{Type: "function", Name: t.Name, Description: t.Description, Parameters: schema(t.Parameters)})
	}
	for _, exchange := range question.History {
		next.Input = append(next.Input, message{"user", exchange.Question}, message{"assistant", exchange.Answer})
	}
	next.Input = append(next.Input, message{"user", question.Question})

	var usage assistant.Usage
	for call := 1; call <= maxCalls; call++ {
		if call == maxCalls {
			// The last call must answer with what was read so far.
			next.ToolChoice = "none"
		}
		reply, err := p.call(ctx, next)
		if err != nil {
			return "", usage, err
		}
		usage.Input += reply.Usage.Input - reply.Usage.Details.Cached - reply.Usage.Details.Written
		usage.CacheRead += reply.Usage.Details.Cached
		usage.CacheWrite += reply.Usage.Details.Written
		usage.Output += reply.Usage.Output

		text, calls, err := read(reply)
		if err != nil {
			return "", usage, err
		}
		if len(calls) == 0 {
			if text == "" {
				return "", usage, assistant.ErrIncomplete
			}
			return text, usage, nil
		}
		// Everything goes back unchanged, with the encrypted reasoning that the model needs to continue.
		for _, raw := range reply.Output {
			next.Input = append(next.Input, raw)
		}
		for _, c := range calls {
			next.Input = append(next.Input, callResult{Type: "function_call_output", CallID: c.CallID, Output: result(ctx, run, c)})
		}
	}
	return "", usage, assistant.ErrIncomplete
}

// read returns the text for the user and the calls that the model waits for.
func read(reply *response) (string, []item, error) {
	switch {
	case reply.Status == "completed":
	case reply.Incomplete.Reason == "content_filter", strings.Contains(reply.Error.Code, "policy"):
		return "", nil, assistant.ErrRefused
	case reply.Status == "incomplete":
		return "", nil, fmt.Errorf("%w: reason %q", assistant.ErrIncomplete, reply.Incomplete.Reason)
	default:
		return "", nil, fmt.Errorf("response with status %q, code %q", reply.Status, code(reply.Error.Code))
	}
	var text strings.Builder
	var calls []item
	for _, raw := range reply.Output {
		var part item
		if err := json.Unmarshal(raw, &part); err != nil {
			return "", nil, errors.New("unusable response")
		}
		switch part.Type {
		case "function_call":
			calls = append(calls, part)
		case "message":
			for _, content := range part.Content {
				if content.Type == "refusal" {
					return "", nil, assistant.ErrRefused
				}
				// Commentary announces the next step and is not part of the answer.
				if content.Type == "output_text" && part.Phase != "commentary" {
					text.WriteString(content.Text)
				}
			}
		}
	}
	return strings.TrimSpace(text.String()), calls, nil
}

func result(ctx context.Context, tools map[string]assistant.Tool, call item) string {
	known, ok := tools[call.Name]
	if !ok {
		return "Error: unknown tool"
	}
	content, err := known.Run(ctx, json.RawMessage(call.Arguments))
	if err != nil {
		return "Error: " + err.Error()
	}
	return content
}

func schema(parameters map[string]assistant.Parameter) map[string]any {
	properties := make(map[string]any, len(parameters))
	required := []string{}
	for name, parameter := range parameters {
		property := map[string]any{"type": "string", "description": parameter.Description}
		if len(parameter.Values) != 0 {
			property["enum"] = parameter.Values
		}
		properties[name] = property
		if parameter.Required {
			required = append(required, name)
		}
	}
	slices.Sort(required)
	return map[string]any{"type": "object", "properties": properties, "required": required, "additionalProperties": false}
}

// call tries again once when the failure looks temporary.
func (p *Provider) call(ctx context.Context, next request) (*response, error) {
	body, err := json.Marshal(next)
	if err != nil {
		return nil, errors.New("encode the request")
	}
	reply, temporary, err := p.send(ctx, body)
	if err != nil && temporary && ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case <-time.After(retryPause):
			reply, _, err = p.send(ctx, body)
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return reply, err
}

// send returns errors that help to fix the installation. The message of the service could quote the request, so it is left out.
func (p *Provider) send(ctx context.Context, body []byte) (reply *response, temporary bool, err error) {
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, p.address+"/v1/responses", bytes.NewReader(body))
	if err != nil {
		return nil, false, errors.New("prepare the request")
	}
	r.Header.Set("Authorization", "Bearer "+p.key)
	r.Header.Set("Content-Type", "application/json")
	answer, err := p.client.Do(r)
	if err != nil {
		var failure *url.Error
		if errors.As(err, &failure) {
			err = failure.Err
		}
		return nil, true, fmt.Errorf("no answer: %w", err)
	}
	defer func() { _ = answer.Body.Close() }()
	reply = &response{}
	err = json.NewDecoder(answer.Body).Decode(reply)
	if answer.StatusCode == http.StatusUnauthorized {
		return nil, false, assistant.ErrKeyRejected
	}
	if answer.StatusCode != http.StatusOK {
		temporary = answer.StatusCode == http.StatusTooManyRequests || answer.StatusCode >= 500
		return nil, temporary, fmt.Errorf("status %d, code %q", answer.StatusCode, code(reply.Error.Code))
	}
	if err != nil {
		return nil, false, errors.New("unusable response")
	}
	return reply, false, nil
}

// code keeps out of the log anything that is not one of the short codes of the service.
func code(value string) string {
	if !errorCode.MatchString(value) {
		return ""
	}
	return value
}
