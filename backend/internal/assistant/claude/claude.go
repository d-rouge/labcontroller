// Package claude answers with the Claude models of Anthropic, through the Messages API.
package claude

import (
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

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"github.com/d-rouge/labcontroller/internal/assistant"
)

const (
	// DefaultModel needs an organization that accepts Anthropic's 30-day retention.
	DefaultModel = "claude-opus-5-6"
	DefaultURL   = "https://api.anthropic.com"

	// maxOutput also covers the reasoning, which is not returned.
	maxOutput       = 16000
	maxCalls        = 8
	callTimeout     = 90 * time.Second
	maxResponseSize = 4 << 20
)

var modelName = regexp.MustCompile(`^claude-[a-z0-9.-]{1,60}$`)

// Provider calls the Messages API with the key of whoever installs the panel.
type Provider struct {
	client anthropic.Client
	model  string
}

// New checks the settings without contacting the service. Plain HTTP is accepted only for a stand-in on this machine.
func New(address, key, model string) (*Provider, error) {
	u, err := url.Parse(address)
	if err != nil || u.Hostname() == "" || u.Scheme+"://"+u.Host != address ||
		(u.Scheme != "https" && (u.Scheme != "http" || u.Hostname() != "127.0.0.1")) {
		return nil, errors.New("ASSISTANT_URL must be an HTTPS address with scheme and host only")
	}
	if !modelName.MatchString(model) {
		return nil, errors.New("ASSISTANT_MODEL must be the ID of a Claude model")
	}
	if key == "" || strings.TrimSpace(key) != key {
		return nil, errors.New("ASSISTANT_API_KEY must not be empty or hold spaces around the key")
	}
	client := &http.Client{
		Transport: limitedTransport{&http.Transport{
			Proxy: http.ProxyFromEnvironment, ForceAttemptHTTP2: true, TLSHandshakeTimeout: 10 * time.Second,
			MaxIdleConns: 4, IdleConnTimeout: 60 * time.Second,
		}},
		// A redirect could carry the key and the data elsewhere.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return &Provider{model: model, client: anthropic.NewClient(
		// Without this the client would also take credentials and addresses meant for other programs.
		option.WithoutEnvironmentDefaults(), option.WithoutOpenTelemetry(),
		option.WithBaseURL(address), option.WithAPIKey(key), option.WithHTTPClient(client),
		option.WithRequestTimeout(callTimeout), option.WithMaxRetries(1),
	)}, nil
}

type limitedTransport struct{ next http.RoundTripper }

func (t limitedTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	response, err := t.next.RoundTrip(r)
	if err == nil {
		response.Body = http.MaxBytesReader(nil, response.Body, maxResponseSize)
	}
	return response, err
}

func (p *Provider) Name() string  { return "Anthropic" }
func (p *Provider) Model() string { return p.model }

// Answer only appends to the conversation, because the API ties the model's reasoning to what came before it.
func (p *Provider) Answer(ctx context.Context, request assistant.Request) (string, assistant.Usage, error) {
	params := anthropic.MessageNewParams{
		Model: p.model, MaxTokens: maxOutput,
		System:       []anthropic.TextBlockParam{{Text: request.Instructions}},
		OutputConfig: anthropic.OutputConfigParam{Effort: anthropic.OutputConfigEffortMedium},
		// Each call repeats the previous ones, so the repeated part is read from the cache.
		CacheControl: anthropic.NewCacheControlEphemeralParam(),
	}
	run := make(map[string]assistant.Tool, len(request.Tools))
	for _, tool := range request.Tools {
		run[tool.Name] = tool
		params.Tools = append(params.Tools, anthropic.ToolUnionParam{OfTool: &anthropic.ToolParam{
			Name: tool.Name, Description: anthropic.String(tool.Description), InputSchema: schema(tool.Parameters),
		}})
	}
	for _, exchange := range request.History {
		params.Messages = append(params.Messages,
			anthropic.NewUserMessage(anthropic.NewTextBlock(exchange.Question)),
			anthropic.NewAssistantMessage(anthropic.NewTextBlock(exchange.Answer)))
	}
	params.Messages = append(params.Messages, anthropic.NewUserMessage(anthropic.NewTextBlock(request.Question)))

	var usage assistant.Usage
	for call := 1; call <= maxCalls; call++ {
		if call == maxCalls {
			// The last call must answer with what was read so far.
			params.ToolChoice = anthropic.ToolChoiceUnionParam{OfNone: &anthropic.ToolChoiceNoneParam{}}
		}
		message, err := p.client.Messages.New(ctx, params)
		if err != nil {
			return "", usage, describe(ctx, err)
		}
		usage.Input += message.Usage.InputTokens
		usage.CacheRead += message.Usage.CacheReadInputTokens
		usage.CacheWrite += message.Usage.CacheCreationInputTokens
		usage.Output += message.Usage.OutputTokens
		switch message.StopReason {
		case anthropic.StopReasonEndTurn:
			text := textOf(message)
			if text == "" {
				return "", usage, assistant.ErrIncomplete
			}
			return text, usage, nil
		case anthropic.StopReasonRefusal:
			return "", usage, assistant.ErrRefused
		case anthropic.StopReasonToolUse:
		default:
			return "", usage, fmt.Errorf("%w: stop reason %q", assistant.ErrIncomplete, message.StopReason)
		}
		var results []anthropic.ContentBlockParamUnion
		for _, block := range message.Content {
			if use, ok := block.AsAny().(anthropic.ToolUseBlock); ok {
				content, failed := result(ctx, run, use)
				results = append(results, anthropic.NewToolResultBlock(use.ID, content, failed))
			}
		}
		if len(results) == 0 {
			return "", usage, assistant.ErrIncomplete
		}
		params.Messages = append(params.Messages, message.ToParam(), anthropic.NewUserMessage(results...))
	}
	return "", usage, assistant.ErrIncomplete
}

func result(ctx context.Context, tools map[string]assistant.Tool, use anthropic.ToolUseBlock) (content string, failed bool) {
	tool, known := tools[use.Name]
	if !known {
		return "unknown tool", true
	}
	content, err := tool.Run(ctx, json.RawMessage(use.JSON.Input.Raw()))
	if err != nil {
		return err.Error(), true
	}
	return content, false
}

func schema(parameters map[string]assistant.Parameter) anthropic.ToolInputSchemaParam {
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
	return anthropic.ToolInputSchemaParam{
		Properties: properties, Required: required, ExtraFields: map[string]any{"additionalProperties": false},
	}
}

func textOf(message *anthropic.Message) string {
	var text strings.Builder
	for _, block := range message.Content {
		if part, ok := block.AsAny().(anthropic.TextBlock); ok {
			text.WriteString(part.Text)
		}
	}
	return strings.TrimSpace(text.String())
}

// describe keeps what helps to fix the installation. The message of the service could quote the request.
func describe(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var refusal *anthropic.Error
	if errors.As(err, &refusal) {
		return fmt.Errorf("status %d, %s, request %s", refusal.StatusCode, refusal.Type(), refusal.RequestID)
	}
	var failure *url.Error
	if errors.As(err, &failure) {
		return fmt.Errorf("no answer: %w", failure.Err)
	}
	return errors.New("unusable response")
}
