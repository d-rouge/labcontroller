// Package assistanttest imitates the AI services for tests, without a model and without cost: the Responses API of OpenAI,
// and the Messages API of Anthropic and DeepSeek. Scripts see and return the same items for all of them.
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

// Item is a part of a conversation: a message, encrypted reasoning, a call of a tool or the result of a call.
type Item struct {
	Type      string          `json:"type,omitempty"`
	ID        string          `json:"id,omitempty"`
	Role      string          `json:"role,omitempty"`
	Phase     string          `json:"phase,omitempty"`
	Status    string          `json:"status,omitempty"`
	Content   json.RawMessage `json:"content,omitempty"`
	CallID    string          `json:"call_id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Arguments string          `json:"arguments,omitempty"`
	Output    string          `json:"output,omitempty"`
	Encrypted string          `json:"encrypted_content,omitempty"`
}

// Failed tells whether a result reports an error to the model.
func (i Item) Failed() bool { return strings.HasPrefix(i.Output, "Error: ") }

// Request is the part of a request that the tests look at.
type Request struct {
	Model string `json:"model"`
	Input []Item `json:"input"`
	Tools []struct {
		Name string `json:"name"`
	} `json:"tools"`
	ToolChoice string `json:"tool_choice"`
	Store      *bool  `json:"store"`
	// Service is openai, anthropic or deepseek, and Raw is the request as it arrived.
	Service string `json:"-"`
	Raw     string `json:"-"`
}

// Results are the results of the calls at the end of the conversation.
func (r Request) Results() []Item {
	start := len(r.Input)
	for start > 0 && r.Input[start-1].Type == "function_call_output" {
		start--
	}
	return r.Input[start:]
}

// Reply is what the model says next. The zero HTTP status means success, and Incomplete is the reason for stopping early.
type Reply struct {
	Status     int
	Incomplete string
	Output     []Item
}

// Call asks for a tool. The input is JSON.
func Call(name, input string) Item {
	return Item{Type: "function_call", Name: name, Arguments: input}
}

func Calls(calls ...Item) Reply { return Reply{Output: calls} }

func Says(text string) Reply {
	return Reply{Output: []Item{content("final_answer", "output_text", "text", text)}}
}

// Comments is a remark that comes before the answer.
func Comments(text string) Item { return content("commentary", "output_text", "text", text) }

func Refuses() Reply {
	return Reply{Output: []Item{content("final_answer", "refusal", "refusal", "I cannot help with that.")}}
}

func content(phase, kind, field, text string) Item {
	parts, _ := json.Marshal([]map[string]any{{"type": kind, field: text}})
	return Item{Type: "message", Role: "assistant", Phase: phase, Content: parts}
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
	service, known := map[string]string{"/v1/responses": "openai", "/v1/messages": "anthropic", "/anthropic/v1/messages": "deepseek"}[r.URL.Path]
	var request Request
	raw := json.RawMessage{}
	if !known || r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&raw) != nil {
		fail(w, http.StatusBadRequest, "invalid_request")
		return
	}
	var err error
	if service == "openai" {
		err = json.Unmarshal(raw, &request)
	} else {
		request, err = readMessages(raw)
	}
	if err != nil || len(request.Input) == 0 {
		fail(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if r.Header.Get("Authorization") != "Bearer "+Key {
		fail(w, http.StatusUnauthorized, "invalid_api_key")
		return
	}
	request.Service = service
	request.Raw = string(raw)
	f.mu.Lock()
	f.requests = append(f.requests, request)
	call, script := len(f.requests), f.script
	f.mu.Unlock()

	reply := script(r, request)
	if reply.Status != 0 {
		fail(w, reply.Status, "server_error")
		return
	}
	if service != "openai" {
		answer(w, http.StatusOK, message(request, reply, call))
		return
	}
	// The reasoning is returned encrypted and must come back unchanged.
	output := []Item{{Type: "reasoning", ID: fmt.Sprintf("rs_%d", call), Encrypted: fmt.Sprintf("encrypted-%d", call)}}
	for i, item := range reply.Output {
		item.ID, item.Status = fmt.Sprintf("item_%d_%d", call, i), "completed"
		if item.Type == "function_call" {
			item.CallID = fmt.Sprintf("call_%d_%d", call, i)
		}
		output = append(output, item)
	}
	status, incomplete := "completed", any(nil)
	if reply.Incomplete != "" {
		status, incomplete = "incomplete", map[string]string{"reason": reply.Incomplete}
	}
	answer(w, http.StatusOK, map[string]any{
		"id": fmt.Sprintf("resp_%d", call), "object": "response", "model": request.Model, "status": status,
		"error": nil, "incomplete_details": incomplete, "output": output,
		"usage": map[string]any{
			"input_tokens": 130, "input_tokens_details": map[string]int{"cached_tokens": 10, "cache_write_tokens": 20}, "output_tokens": 30,
		},
	})
}

func fail(w http.ResponseWriter, status int, code string) {
	answer(w, status, map[string]any{"error": map[string]string{"code": code, "message": "fake failure"}})
}

func answer(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// Summary reads the portfolio, the whole analysis and the journal when allowed, and answers with figures from them.
func Summary(request Request) Reply {
	results := request.Results()
	if len(results) == 0 {
		calls := []Item{Call("portfolio", `{}`), Call("analysis", `{"mode":"paper","period":"all"}`)}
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
		if json.Unmarshal([]byte(result.Output), &read) != nil {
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
