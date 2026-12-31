// Package assistanttest imitates the Messages API of Anthropic for tests, without a model and without cost.
package assistanttest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
)

// Key is what the fake expects from the panel. It is not a real key.
const Key = "fixture-assistant-key"

// Block is a part of a message: a text, a call of a tool or the result of a call.
type Block struct {
	Type      string          `json:"type"`
	Text      string          `json:"text,omitempty"`
	ID        string          `json:"id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Input     json.RawMessage `json:"input,omitempty"`
	ToolUseID string          `json:"tool_use_id,omitempty"`
	IsError   bool            `json:"is_error,omitempty"`
	Content   []Block         `json:"content,omitempty"`
	Thinking  *string         `json:"thinking,omitempty"`
	Signature string          `json:"signature,omitempty"`
}

// Request is the part of a request that the tests look at.
type Request struct {
	Model    string  `json:"model"`
	System   []Block `json:"system"`
	Messages []struct {
		Role    string  `json:"role"`
		Content []Block `json:"content"`
	} `json:"messages"`
	Tools []struct {
		Name string `json:"name"`
	} `json:"tools"`
	ToolChoice struct {
		Type string `json:"type"`
	} `json:"tool_choice"`
	Raw string `json:"-"`
}

// Results are the results of the calls that the last message answers.
func (r Request) Results() []Block { return r.Messages[len(r.Messages)-1].Content }

// Reply is what the model says next. The zero status means success.
type Reply struct {
	Status     int
	StopReason string
	Content    []Block
}

// Call asks for a tool. The input is JSON.
func Call(name, input string) Block {
	return Block{Type: "tool_use", Name: name, Input: json.RawMessage(input)}
}

func Calls(calls ...Block) Reply { return Reply{StopReason: "tool_use", Content: calls} }

func Says(text string) Reply {
	return Reply{StopReason: "end_turn", Content: []Block{{Type: "text", Text: text}}}
}

// Fake answers with what Script returns for each request, and keeps the requests.
type Fake struct {
	mu       sync.Mutex
	script   func(r *http.Request, request Request) Reply
	requests []Request
}

// New uses Summary until another script is set.
func New() *Fake {
	return &Fake{script: func(_ *http.Request, request Request) Reply { return Summary(request) }}
}

func (f *Fake) Script(script func(r *http.Request, request Request) Reply) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.script, f.requests = script, nil
}

func (f *Fake) Requests() []Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.requests
}

func (f *Fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var request Request
	raw := json.RawMessage{}
	if r.Method != http.MethodPost || r.URL.Path != "/v1/messages" || json.NewDecoder(r.Body).Decode(&raw) != nil ||
		json.Unmarshal(raw, &request) != nil || len(request.Messages) == 0 {
		fail(w, http.StatusBadRequest, "invalid_request_error")
		return
	}
	if r.Header.Get("Authorization") != "Bearer "+Key {
		fail(w, http.StatusUnauthorized, "authentication_error")
		return
	}
	request.Raw = string(raw)
	f.mu.Lock()
	f.requests = append(f.requests, request)
	call, script := len(f.requests), f.script
	f.mu.Unlock()

	reply := script(r, request)
	if reply.Status != 0 {
		fail(w, reply.Status, "api_error")
		return
	}
	// Models that always reason return an empty block with a signature, which must come back unchanged.
	empty := ""
	content := []Block{{Type: "thinking", Thinking: &empty, Signature: fmt.Sprintf("signature-%d", call)}}
	for i, block := range reply.Content {
		if block.Type == "tool_use" {
			block.ID = fmt.Sprintf("toolu_%d_%d", call, i)
		}
		content = append(content, block)
	}
	answer(w, http.StatusOK, map[string]any{
		"id": fmt.Sprintf("msg_%d", call), "type": "message", "role": "assistant", "model": request.Model,
		"content": content, "stop_reason": reply.StopReason, "stop_sequence": nil,
		"usage": map[string]int{"input_tokens": 100, "cache_creation_input_tokens": 20, "cache_read_input_tokens": 10, "output_tokens": 30},
	})
}

func fail(w http.ResponseWriter, status int, kind string) {
	answer(w, status, map[string]any{"type": "error", "error": map[string]string{"type": kind, "message": "fake failure"}})
}

func answer(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// Summary reads the portfolio, the whole analysis and the journal when allowed, and answers with figures from them.
func Summary(request Request) Reply {
	results := request.Results()
	if results[0].Type != "tool_result" {
		calls := []Block{Call("portfolio", `{}`), Call("analysis", `{"mode":"paper","period":"all"}`)}
		for _, tool := range request.Tools {
			if tool.Name == "journal" {
				calls = append(calls, Call("journal", `{}`))
			}
		}
		return Calls(calls...)
	}
	var lines []string
	for _, result := range results {
		var read struct {
			Source int `json:"source"`
			Data   struct {
				Groups []struct {
					Totals struct {
						EquityUSD string `json:"equityUsd"`
					} `json:"totals"`
				} `json:"groups"`
				Summary *struct {
					ClosedTrades int    `json:"closedTrades"`
					NetUSD       string `json:"netUsd"`
				} `json:"summary"`
				Items []struct{} `json:"items"`
			} `json:"data"`
		}
		if result.IsError || len(result.Content) == 0 || json.Unmarshal([]byte(result.Content[0].Text), &read) != nil {
			lines = append(lines, "Una parte dei dati non è leggibile.")
			continue
		}
		switch {
		case read.Data.Summary != nil:
			lines = append(lines, fmt.Sprintf("- Le %d operazioni chiuse hanno un risultato netto di %s USD [%d].",
				read.Data.Summary.ClosedTrades, read.Data.Summary.NetUSD, read.Source))
		case len(read.Data.Groups) != 0:
			lines = append(lines, fmt.Sprintf("I bot paper valgono %s USD [%d].", read.Data.Groups[0].Totals.EquityUSD, read.Source))
		default:
			lines = append(lines, fmt.Sprintf("- Hai %d note nel journal [%d].", len(read.Data.Items), read.Source))
		}
	}
	return Says(strings.Join(lines, "\n"))
}
