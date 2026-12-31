package services

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/d-rouge/labcontroller/internal/assistant"
	"github.com/d-rouge/labcontroller/internal/assistant/assistanttest"
)

func open(t *testing.T, service Service, address, key string) assistant.Provider {
	t.Helper()
	provider, err := NewConnector(address).Open(service.ID, key, service.Models[0])
	if err != nil {
		t.Fatal(err)
	}
	return provider
}

// each runs a test against every service.
func each(t *testing.T, test func(t *testing.T, service Service, provider assistant.Provider, fake *assistanttest.Fake)) {
	t.Helper()
	for _, service := range All() {
		t.Run(service.ID, func(t *testing.T) {
			fake := assistanttest.New()
			server := httptest.NewServer(fake)
			t.Cleanup(server.Close)
			test(t, service, open(t, service, server.URL, assistanttest.Key), fake)
		})
	}
}

func question(tools ...assistant.Tool) assistant.Request {
	return assistant.Request{
		Instructions: "the instructions", Question: "now", Tools: tools,
		History: []assistant.Exchange{{Question: "before", Answer: "earlier answer"}},
	}
}

func TestAnswerRunsToolsAndOnlyAppends(t *testing.T) {
	// Settings meant for other programs on the same machine must not redirect the data.
	t.Setenv("ANTHROPIC_BASE_URL", "http://127.0.0.1:1")
	t.Setenv("ANTHROPIC_API_KEY", "other")
	each(t, func(t *testing.T, service Service, provider assistant.Provider, fake *assistanttest.Fake) {
		fake.Script(func(_ *http.Request, r assistanttest.Request) assistanttest.Reply {
			if len(r.Results()) == 0 {
				return assistanttest.Calls(assistanttest.Comments("I look."), assistanttest.Call("read", `{"which":"x"}`),
					assistanttest.Call("read", `{}`), assistanttest.Call("absent", `{}`))
			}
			reply := assistanttest.Says(" done ")
			reply.Output = append([]assistanttest.Item{assistanttest.Comments("I write.")}, reply.Output...)
			return reply
		})
		read := assistant.Tool{Name: "read", Run: func(_ context.Context, input json.RawMessage) (string, error) {
			if string(input) == `{}` {
				return "", errors.New("nothing to read")
			}
			return "content of " + string(input), nil
		}}
		text, usage, err := provider.Answer(t.Context(), question(read))
		if err != nil || text != "done" {
			t.Fatalf("%q, %v", text, err)
		}
		if usage != (assistant.Usage{Input: 200, CacheRead: 20, CacheWrite: 40, Output: 60}) {
			t.Errorf("usage: %+v", usage)
		}
		requests := fake.Requests()
		if len(requests) != 2 {
			t.Fatalf("%d requests", len(requests))
		}
		first, last := requests[0], requests[1]
		if first.Service != service.ID || first.Model != service.Models[0] {
			t.Errorf("sent to %s, %s", first.Service, first.Model)
		}
		for i, item := range first.Input {
			if item.Role != last.Input[i].Role || string(item.Content) != string(last.Input[i].Content) {
				t.Errorf("item %d changed: %+v", i, last.Input[i])
			}
		}
		if !strings.Contains(first.Raw, "the instructions") || !strings.Contains(first.Raw, "earlier answer") {
			t.Error("the instructions or the history are missing")
		}
		if last.Input[len(first.Input)].Encrypted != "encrypted-1" {
			t.Errorf("the reasoning did not go back: %s", last.Raw)
		}
		results := last.Results()
		if len(results) != 3 || results[0].Failed() || !strings.Contains(results[0].Output, "content of") ||
			!results[1].Failed() || !results[2].Failed() || !strings.HasPrefix(results[0].CallID, "call_1_") || results[0].CallID == results[1].CallID {
			t.Errorf("results: %+v", results)
		}
		// Without this OpenAI keeps the conversation.
		if service.ID == "openai" && (first.Store == nil || *first.Store || last.Store == nil || *last.Store) {
			t.Error("the service may store the conversation")
		}
	})
}

func TestAnswerStopsAskingForData(t *testing.T) {
	each(t, func(t *testing.T, _ Service, provider assistant.Provider, fake *assistanttest.Fake) {
		fake.Script(func(_ *http.Request, r assistanttest.Request) assistanttest.Reply {
			if r.ToolChoice == "none" {
				return assistanttest.Says("enough")
			}
			if len(r.Input) > 100 {
				return assistanttest.Reply{Status: http.StatusBadRequest}
			}
			return assistanttest.Calls(assistanttest.Call("read", `{}`))
		})
		read := assistant.Tool{Name: "read", Run: func(context.Context, json.RawMessage) (string, error) { return "more", nil }}
		if text, _, err := provider.Answer(t.Context(), question(read)); err != nil || text != "enough" {
			t.Fatalf("%q, %v after %d calls", text, err, len(fake.Requests()))
		}
	})
}

func TestAnswerFailures(t *testing.T) {
	each(t, func(t *testing.T, service Service, provider assistant.Provider, fake *assistanttest.Fake) {
		for name, test := range map[string]struct {
			reply assistanttest.Reply
			want  error
		}{
			"refusal":    {assistanttest.Refuses(), assistant.ErrRefused},
			"cut answer": {assistanttest.Reply{Incomplete: "max_output_tokens", Output: assistanttest.Says("half").Output}, assistant.ErrIncomplete},
			"no text":    {assistanttest.Reply{}, assistant.ErrIncomplete},
		} {
			fake.Script(func(*http.Request, assistanttest.Request) assistanttest.Reply { return test.reply })
			if text, _, err := provider.Answer(t.Context(), question()); text != "" || !errors.Is(err, test.want) {
				t.Errorf("%s: %q, %v", name, text, err)
			}
		}

		attempts := 0
		fake.Script(func(*http.Request, assistanttest.Request) assistanttest.Reply {
			if attempts++; attempts == 1 {
				return assistanttest.Reply{Status: http.StatusServiceUnavailable}
			}
			return assistanttest.Says("later")
		})
		if text, _, err := provider.Answer(t.Context(), question()); text != "later" {
			t.Errorf("after a temporary failure: %q, %v", text, err)
		}

		fake.Script(func(r *http.Request, _ assistanttest.Request) assistanttest.Reply {
			<-r.Context().Done()
			return assistanttest.Reply{}
		})
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		defer cancel()
		if _, _, err := provider.Answer(ctx, question()); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("deadline: %v", err)
		}

		server := httptest.NewServer(fake)
		defer server.Close()
		if _, _, err := open(t, service, server.URL, "wrong-key").Answer(t.Context(), question()); !errors.Is(err, assistant.ErrKeyRejected) {
			t.Errorf("wrong key: %v", err)
		}
		reached := false
		other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
		defer other.Close()
		redirect := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusTemporaryRedirect))
		defer redirect.Close()
		if _, _, err := open(t, service, redirect.URL, assistanttest.Key).Answer(t.Context(), question()); err == nil || reached {
			t.Errorf("followed a redirect: %v", err)
		}
	})
}
