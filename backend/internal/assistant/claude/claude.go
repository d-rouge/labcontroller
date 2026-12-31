// Package claude answers through the Messages API of Anthropic, which DeepSeek also offers for its own models.
package claude

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"github.com/d-rouge/labcontroller/internal/assistant"
)

const (
	// maxOutput also covers the reasoning.
	maxOutput = 16000
	maxCalls  = 8
)

// Provider calls the Messages API with the key of whoever pays for the assistant.
type Provider struct {
	client   anthropic.Client
	model    string
	deepSeek bool
}

// New prepares the calls to Anthropic, without contacting it.
func New(client *http.Client, address, key, model string) *Provider {
	return &Provider{model: model, client: anthropic.NewClient(
		// Without this the client would also take credentials and addresses meant for other programs.
		option.WithoutEnvironmentDefaults(), option.WithoutOpenTelemetry(),
		option.WithBaseURL(address), option.WithAPIKey(key), option.WithHTTPClient(client), option.WithMaxRetries(1),
	)}
}

// NewDeepSeek prepares the calls to DeepSeek, which differs in how it takes the effort and the earlier exchanges.
func NewDeepSeek(client *http.Client, address, key, model string) *Provider {
	p := New(client, address, key, model)
	p.deepSeek = true
	return p
}

// Answer only appends to the conversation, because the API ties the model's reasoning to what came before it.
func (p *Provider) Answer(ctx context.Context, request assistant.Request) (string, assistant.Usage, error) {
	params := anthropic.MessageNewParams{
		Model: p.model, MaxTokens: maxOutput,
		System:       []anthropic.TextBlockParam{{Text: request.Instructions}},
		OutputConfig: anthropic.OutputConfigParam{Effort: anthropic.OutputConfigEffortMedium},
		// Each call repeats the previous ones, so the repeated part is read from the cache.
		CacheControl: anthropic.NewCacheControlEphemeralParam(),
	}
	if p.deepSeek {
		// It has no medium effort.
		params.OutputConfig.Effort = anthropic.OutputConfigEffortHigh
	}
	run := make(map[string]assistant.Tool, len(request.Tools))
	for _, tool := range request.Tools {
		run[tool.Name] = tool
		params.Tools = append(params.Tools, anthropic.ToolUnionParam{OfTool: &anthropic.ToolParam{
			Name: tool.Name, Description: anthropic.String(tool.Description), InputSchema: schema(tool.Parameters),
		}})
	}
	question := request.Question
	if p.deepSeek {
		// It wants the reasoning back with its earlier answers. The panel does not keep it, so those answers go in the question.
		question = withHistory(request)
	} else {
		for _, exchange := range request.History {
			params.Messages = append(params.Messages,
				anthropic.NewUserMessage(anthropic.NewTextBlock(exchange.Question)),
				anthropic.NewAssistantMessage(anthropic.NewTextBlock(exchange.Answer)))
		}
	}
	params.Messages = append(params.Messages, anthropic.NewUserMessage(anthropic.NewTextBlock(question)))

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

func withHistory(request assistant.Request) string {
	if len(request.History) == 0 {
		return request.Question
	}
	var text strings.Builder
	text.WriteString("Earlier in this conversation:\n\n")
	for _, exchange := range request.History {
		text.WriteString("Question: " + exchange.Question + "\nYour answer: " + exchange.Answer + "\n\n")
	}
	text.WriteString("Question to answer now: " + request.Question)
	return text.String()
}

func result(ctx context.Context, tools map[string]assistant.Tool, use anthropic.ToolUseBlock) (content string, failed bool) {
	tool, known := tools[use.Name]
	if !known {
		return "Error: unknown tool", true
	}
	content, err := tool.Run(ctx, json.RawMessage(use.JSON.Input.Raw()))
	if err != nil {
		// DeepSeek ignores the mark of a failed call, so the text says it too.
		return "Error: " + err.Error(), true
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
		if refusal.StatusCode == http.StatusUnauthorized {
			return assistant.ErrKeyRejected
		}
		return fmt.Errorf("status %d, %s, request %s", refusal.StatusCode, refusal.Type(), refusal.RequestID)
	}
	var failure *url.Error
	if errors.As(err, &failure) {
		return fmt.Errorf("no answer: %w", failure.Err)
	}
	return errors.New("unusable response")
}
