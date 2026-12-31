package claude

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

func start(t *testing.T, key string) (*Provider, *assistanttest.Fake) {
	t.Helper()
	fake := assistanttest.New()
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	provider, err := New(server.URL, key, DefaultModel)
	if err != nil {
		t.Fatal(err)
	}
	return provider, fake
}

func question(tools ...assistant.Tool) assistant.Request {
	return assistant.Request{
		Instructions: "instructions", Question: "now", Tools: tools,
		History: []assistant.Exchange{{Question: "before", Answer: "earlier answer"}},
	}
}

func TestAnswerRunsToolsAndOnlyAppends(t *testing.T) {
	// Settings meant for other programs on the same machine must not redirect the data.
	t.Setenv("ANTHROPIC_BASE_URL", "http://127.0.0.1:1")
	t.Setenv("ANTHROPIC_API_KEY", "other")
	provider, fake := start(t, assistanttest.Key)
	fake.Script(func(_ *http.Request, r assistanttest.Request) assistanttest.Reply {
		if len(r.Messages) == 3 {
			return assistanttest.Calls(assistanttest.Call("read", `{"which":"x"}`), assistanttest.Call("read", `{}`), assistanttest.Call("absent", `{}`))
		}
		return assistanttest.Says(" done ")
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
	last := requests[1]
	if len(requests) != 2 || len(last.Messages) != 5 || last.Messages[1].Role != "assistant" || last.Messages[3].Content[0].Signature != "signature-1" {
		t.Fatalf("the reasoning or the history changed: %s", last.Raw)
	}
	results := last.Results()
	if len(results) != 3 || results[0].IsError || !strings.Contains(results[0].Content[0].Text, "content of") ||
		!results[1].IsError || !results[2].IsError || results[0].ToolUseID != last.Messages[3].Content[1].ID {
		t.Errorf("results: %+v", results)
	}
}

func TestAnswerStopsAskingForData(t *testing.T) {
	provider, fake := start(t, assistanttest.Key)
	fake.Script(func(_ *http.Request, r assistanttest.Request) assistanttest.Reply {
		if r.ToolChoice.Type == "none" {
			return assistanttest.Says("enough")
		}
		return assistanttest.Calls(assistanttest.Call("read", `{}`))
	})
	read := assistant.Tool{Name: "read", Run: func(context.Context, json.RawMessage) (string, error) { return "more", nil }}
	if text, _, err := provider.Answer(t.Context(), question(read)); err != nil || text != "enough" || len(fake.Requests()) != maxCalls {
		t.Fatalf("%q, %v after %d calls", text, err, len(fake.Requests()))
	}
}

func TestAnswerFailures(t *testing.T) {
	for name, test := range map[string]struct {
		reply assistanttest.Reply
		want  error
	}{
		"refusal":     {assistanttest.Reply{StopReason: "refusal"}, assistant.ErrRefused},
		"cut answer":  {assistanttest.Reply{StopReason: "max_tokens", Content: assistanttest.Says("half").Content}, assistant.ErrIncomplete},
		"no text":     {assistanttest.Reply{StopReason: "end_turn"}, assistant.ErrIncomplete},
		"missing use": {assistanttest.Reply{StopReason: "tool_use"}, assistant.ErrIncomplete},
	} {
		t.Run(name, func(t *testing.T) {
			provider, fake := start(t, assistanttest.Key)
			fake.Script(func(*http.Request, assistanttest.Request) assistanttest.Reply { return test.reply })
			if text, _, err := provider.Answer(t.Context(), question()); text != "" || !errors.Is(err, test.want) {
				t.Fatalf("%q, %v", text, err)
			}
		})
	}
	t.Run("wrong key", func(t *testing.T) {
		provider, _ := start(t, "wrong-key")
		_, _, err := provider.Answer(t.Context(), question())
		if err == nil || !strings.Contains(err.Error(), "401") || strings.Contains(err.Error(), "wrong-key") {
			t.Fatalf("%v", err)
		}
	})
	t.Run("deadline", func(t *testing.T) {
		provider, fake := start(t, assistanttest.Key)
		fake.Script(func(r *http.Request, _ assistanttest.Request) assistanttest.Reply {
			<-r.Context().Done()
			return assistanttest.Reply{}
		})
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		defer cancel()
		if _, _, err := provider.Answer(ctx, question()); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("%v", err)
		}
	})
	t.Run("redirect", func(t *testing.T) {
		reached := false
		other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
		defer other.Close()
		server := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusTemporaryRedirect))
		defer server.Close()
		provider, err := New(server.URL, assistanttest.Key, DefaultModel)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := provider.Answer(t.Context(), question()); err == nil || reached {
			t.Fatalf("followed a redirect: %v", err)
		}
	})
}

func TestNewRefusesUnsafeSettings(t *testing.T) {
	for _, test := range [][3]string{
		{"http://api.example.com", "key", DefaultModel},
		{"https://api.example.com/v1", "key", DefaultModel},
		{"https://user@api.example.com", "key", DefaultModel},
		{DefaultURL, " key", DefaultModel},
		{DefaultURL, "key", "other model"},
	} {
		if _, err := New(test[0], test[1], test[2]); err == nil {
			t.Errorf("accepted %q", test)
		}
	}
}
