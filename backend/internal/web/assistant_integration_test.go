//go:build integration

package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path"
	"strings"
	"testing"
	"time"

	"github.com/d-rouge/labcontroller/internal/assistant/assistanttest"
	"github.com/d-rouge/labcontroller/internal/contract"
)

const questionJSON = `{"question":"Come vanno i miei bot?","history":[],"includeJournal":false}`

func (h harness) ask(t *testing.T, body string, owner *http.Cookie) contract.AssistantAnswer {
	t.Helper()
	return decode[contract.AssistantAnswer](t, h.send("POST", assistantQuestionPath, body, owner), 200)
}

func kinds(sources []contract.AssistantSource) string {
	names := make([]string, 0, len(sources))
	for _, source := range sources {
		names = append(names, string(source.Kind))
	}
	return strings.Join(names, ",")
}

func TestAssistantAnswersFromTheUsersData(t *testing.T) {
	h := setup(t)
	operator := h.login(t, "operator")
	h.startedBot(t, botJSON, operator)
	decode[contract.JournalEntry](t, h.send("POST", "/api/journal/entries", noteJSON, operator), 201)

	answer := h.ask(t, questionJSON, operator)
	if kinds(answer.Sources) != "portfolio,analysis" || !strings.Contains(answer.Answer, "1014.3 USD [1]") || !strings.Contains(answer.Answer, "[2]") {
		t.Fatalf("answer: %+v", answer)
	}
	if analysis := answer.Sources[1]; analysis.Number != 2 || analysis.ReadAt.IsZero() || *analysis.Mode != contract.Paper || *analysis.Period != contract.All {
		t.Errorf("source: %+v", analysis)
	}
	if answer.RemainingQuestions != 4 {
		t.Errorf("%d questions left", answer.RemainingQuestions)
	}
	for _, request := range h.helper.Requests() {
		for _, private := range []string{"operator", "Ingresso anticipato", operator.Value, "journal_note", h.server.URL} {
			if strings.Contains(request.Raw, private) {
				t.Errorf("%q was sent without need", private)
			}
		}
	}

	withNotes := h.ask(t, `{"question":"E le note?","history":[{"question":"Come vanno?","answer":"Bene [1]."}],"includeJournal":true}`, operator)
	if kinds(withNotes.Sources) != "portfolio,analysis,journal" {
		t.Fatalf("answer with notes: %+v", withNotes)
	}
	requests := h.helper.Requests()
	if last := requests[len(requests)-1].Raw; !strings.Contains(last, "Ingresso anticipato") || !strings.Contains(last, `"Bene."`) {
		t.Error("the notes or the history did not arrive, or kept the numbers of old sources")
	}
}

func TestAssistantReadsOnlyWhatBelongsToTheUser(t *testing.T) {
	h := setup(t)
	operator := h.login(t, "operator")
	bot := h.startedBot(t, strings.Replace(botJSON, `"name":"`, `"name":"Riservato `, 1), operator)
	entry := decode[contract.JournalEntry](t, h.send("POST", "/api/journal/entries", noteJSON, operator), 201)

	id := path.Base(bot)
	calls := []assistanttest.Block{
		assistanttest.Call("trades", `{"botId":"`+id+`"}`),
		assistanttest.Call("analysis", `{"mode":"paper","period":"all","botId":"`+id+`"}`),
		assistanttest.Call("journal_note", `{"entryId":"`+entry.Id+`"}`),
		assistanttest.Call("trades", `{"botId":"../accounts?"}`),
		assistanttest.Call("journal_note", `{"entryId":"../../accounts"}`),
		assistanttest.Call("analysis", `{"mode":"paper","period":"2d"}`),
		assistanttest.Call("portfolio", `{"ownerId":"`+id+`"}`),
		assistanttest.Call("stop", `{"botId":"`+id+`"}`),
		assistanttest.Call("bots", `{}`),
		assistanttest.Call("journal", `{"botId":"`+id+`"}`),
		assistanttest.Call("portfolio", `{}`),
	}
	const refused = 8
	h.helper.Script(func(_ *http.Request, request assistanttest.Request) assistanttest.Reply {
		if len(request.Messages) == 1 {
			return assistanttest.Calls(calls...)
		}
		return assistanttest.Says("Letto [1] [2] [3] e [4].")
	})
	question := strings.Replace(questionJSON, "false", "true", 1)
	for name, other := range map[string]*http.Cookie{"user": h.login(t, "analyst"), "admin": h.admin(t)} {
		before := len(h.helper.Requests())
		answer := h.ask(t, question, other)
		if kinds(answer.Sources) != "bots,journal,portfolio" && kinds(answer.Sources) != "bots,portfolio" {
			t.Errorf("%s read %s", name, kinds(answer.Sources))
		}
		if strings.Contains(answer.Answer, "[4]") {
			t.Errorf("%s got a reference to a source that does not exist: %s", name, answer.Answer)
		}
		request := h.helper.Requests()[before+1]
		if strings.Contains(request.Raw, "Riservato") || strings.Contains(request.Raw, "Ingresso anticipato") || strings.Contains(request.Raw, `"username"`) {
			t.Errorf("%s received data of another account", name)
		}
		for i, result := range request.Results()[:refused] {
			if !result.IsError {
				t.Errorf("%s: call %d was not refused: %+v", name, i, result)
			}
		}
	}

	// The same calls work for the owner, and still change nothing.
	if answer := h.ask(t, question, operator); kinds(answer.Sources) != "trades,analysis,journalEntry,bots,journal,portfolio" ||
		!strings.HasPrefix(*answer.Sources[0].BotName, "Riservato") || *answer.Sources[2].EntryTitle != "Ingresso anticipato" {
		t.Errorf("the owner read %+v", answer.Sources)
	}
	if run := decode[contract.BotRun](t, h.send("GET", bot+"/run", "", operator), 200); run.State != contract.BotRunStateRunning {
		t.Errorf("the assistant changed the bot: %+v", run)
	}
}

func TestAssistantLimits(t *testing.T) {
	h := setup(t)
	operator := h.login(t, "operator")
	status := func() contract.AssistantStatus {
		return decode[contract.AssistantStatus](t, h.send("GET", "/api/assistant", "", operator), 200)
	}
	if got := status(); !got.Enabled || *got.Provider != "Anthropic" || *got.RemainingQuestions != 5 {
		t.Fatalf("status: %+v", got)
	}
	assertProblem(t, h.send("POST", assistantQuestionPath, strings.Replace(questionJSON, "Come vanno i miei bot?", "  ", 1), operator), 400, "invalid_request")
	assertProblem(t, h.call("POST", assistantQuestionPath, testOrigin), 401, "session_required")
	assertProblem(t, h.call("POST", assistantQuestionPath, "", operator), 403, "untrusted_origin")

	// Without the controller the model learns that data is missing.
	h.server.Close()
	if answer := h.ask(t, questionJSON, operator); len(answer.Sources) != 0 {
		t.Errorf("sources without a controller: %+v", answer.Sources)
	}

	// Calls keep coming, but the reads stop.
	h.helper.Script(func(_ *http.Request, request assistanttest.Request) assistanttest.Reply {
		if request.ToolChoice.Type == "none" {
			return assistanttest.Says("Basta.")
		}
		return assistanttest.Calls(assistanttest.Call("bots", `{}`), assistanttest.Call("bots", `{}`), assistanttest.Call("bots", `{}`))
	})
	if answer := h.ask(t, questionJSON, operator); len(answer.Sources) != 1 {
		t.Errorf("the same read has several numbers: %+v", answer.Sources)
	}
	requests := h.helper.Requests()
	if results := requests[len(requests)-1].Results(); !results[2].IsError || !strings.Contains(results[2].Content[0].Text, "read_limit") {
		t.Errorf("reads without limit: %+v", results)
	}

	for _, test := range []struct {
		reply  assistanttest.Reply
		status int
		code   string
	}{
		{assistanttest.Reply{StopReason: "refusal"}, 502, "assistant_refused"},
		{assistanttest.Reply{StopReason: "max_tokens"}, 502, "assistant_incomplete"},
		{assistanttest.Reply{Status: http.StatusPaymentRequired}, 503, "assistant_unavailable"},
	} {
		h.helper.Script(func(*http.Request, assistanttest.Request) assistanttest.Reply { return test.reply })
		assertProblem(t, h.send("POST", assistantQuestionPath, questionJSON, operator), test.status, test.code)
	}
	assertProblem(t, h.send("POST", assistantQuestionPath, questionJSON, operator), 429, "assistant_daily_limit")
	if got := status(); *got.RemainingQuestions != 0 {
		t.Errorf("status at the limit: %+v", got)
	}

	h.handler = newAuthHandler(t, h.repo, nil, nil)
	if got := status(); got.Enabled || got.Provider != nil {
		t.Errorf("status without a key: %+v", got)
	}
	assertProblem(t, h.send("POST", assistantQuestionPath, questionJSON, operator), 503, "assistant_not_configured")
}

func TestLongAnswersOutliveTheServerDeadlines(t *testing.T) {
	h := setup(t)
	operator := h.login(t, "operator")
	const limit = 300 * time.Millisecond
	server := httptest.NewUnstartedServer(h.handler)
	server.Config.ReadTimeout, server.Config.WriteTimeout = limit, limit
	server.Start()
	defer server.Close()
	h.helper.Script(func(r *http.Request, _ assistanttest.Request) assistanttest.Reply {
		select {
		case <-time.After(3 * limit):
		case <-r.Context().Done():
		}
		return assistanttest.Says("Eccomi.")
	})
	request, err := http.NewRequestWithContext(t.Context(), "POST", server.URL+assistantQuestionPath, strings.NewReader(questionJSON))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Origin", testOrigin)
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(operator)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	var answer contract.AssistantAnswer
	if json.NewDecoder(response.Body).Decode(&answer) != nil || response.StatusCode != 200 || answer.Answer != "Eccomi." {
		t.Fatalf("status %d: %+v", response.StatusCode, answer)
	}
}
