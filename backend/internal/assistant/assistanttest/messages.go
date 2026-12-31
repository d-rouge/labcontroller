package assistanttest

import (
	"encoding/json"
	"errors"
	"fmt"
)

type block struct {
	Type      string          `json:"type"`
	Text      string          `json:"text,omitempty"`
	Signature string          `json:"signature,omitempty"`
	Thinking  *string         `json:"thinking,omitempty"`
	ID        string          `json:"id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Input     json.RawMessage `json:"input,omitempty"`
	ToolUseID string          `json:"tool_use_id,omitempty"`
	Content   []block         `json:"content,omitempty"`
}

// readMessages turns a request of the Messages API into the items of the Responses API.
func readMessages(raw json.RawMessage) (Request, error) {
	var sent struct {
		Model    string `json:"model"`
		Messages []struct {
			Role    string  `json:"role"`
			Content []block `json:"content"`
		} `json:"messages"`
		Tools []struct {
			Name string `json:"name"`
			// DeepSeek rejects tools that state it.
			Type string `json:"type"`
		} `json:"tools"`
		ToolChoice struct {
			Type string `json:"type"`
		} `json:"tool_choice"`
	}
	if err := json.Unmarshal(raw, &sent); err != nil {
		return Request{}, err
	}
	request := Request{Model: sent.Model, ToolChoice: sent.ToolChoice.Type}
	for _, tool := range sent.Tools {
		if tool.Type != "" {
			return Request{}, errors.New("tool with a type")
		}
		request.Tools = append(request.Tools, struct {
			Name string `json:"name"`
		}{tool.Name})
	}
	for _, m := range sent.Messages {
		for _, b := range m.Content {
			item := Item{Role: m.Role}
			switch b.Type {
			case "text":
				item.Content, _ = json.Marshal(b.Text)
			case "thinking":
				item = Item{Type: "reasoning", Encrypted: b.Signature}
			case "tool_use":
				item = Item{Type: "function_call", CallID: b.ID, Name: b.Name, Arguments: string(b.Input)}
			case "tool_result":
				item = Item{Type: "function_call_output", CallID: b.ToolUseID}
				for _, part := range b.Content {
					item.Output += part.Text
				}
			}
			request.Input = append(request.Input, item)
		}
	}
	return request, nil
}

// message turns a reply into an answer of the Messages API.
func message(request Request, reply Reply, call int) map[string]any {
	empty, stop := "", "end_turn"
	content := []block{{Type: "thinking", Thinking: &empty, Signature: fmt.Sprintf("encrypted-%d", call)}}
	for i, item := range reply.Output {
		if item.Type == "function_call" {
			stop = "tool_use"
			content = append(content, block{Type: "tool_use", ID: fmt.Sprintf("call_%d_%d", call, i), Name: item.Name, Input: json.RawMessage(item.Arguments)})
			continue
		}
		var parts []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		_ = json.Unmarshal(item.Content, &parts)
		for _, part := range parts {
			switch {
			case part.Type == "refusal":
				stop = "refusal"
			// The Messages API returns such remarks as reasoning.
			case item.Phase != "commentary":
				content = append(content, block{Type: "text", Text: part.Text})
			}
		}
	}
	if reply.Incomplete != "" {
		stop = "max_tokens"
	}
	return map[string]any{
		"id": fmt.Sprintf("msg_%d", call), "type": "message", "role": "assistant", "model": request.Model,
		"content": content, "stop_reason": stop, "stop_sequence": nil,
		"usage": map[string]int{"input_tokens": 100, "cache_creation_input_tokens": 20, "cache_read_input_tokens": 10, "output_tokens": 30},
	}
}
