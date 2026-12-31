//go:build integration

package web

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path"
	"strings"
	"testing"
	"time"

	"github.com/d-rouge/labcontroller/internal/assistant/assistanttest"
	"github.com/d-rouge/labcontroller/internal/contract"
)

const questionJSON = `{"question":"Come vanno i miei bot?","history":[],"includeJournal":false,"service":"openai","model":"gpt-test"}`

const settingsPath = "/api/assistant/settings"

// configure enters a key for the account, which can then ask five questions a day.
func (h harness) configure(t *testing.T, service, model string, owner *http.Cookie) contract.AssistantSettings {
	t.Helper()
	body := `{"service":"` + service + `","model":"` + model + `","dailyQuestions":5,"apiKey":"` + assistanttest.Key + `"}`
	return decode[contract.AssistantSettings](t, h.send("PUT", settingsPath, body, owner), 200)
}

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
	h.configure(t, "openai", "gpt-test", operator)
	h.startedBot(t, botJSON, operator)
	decode[contract.JournalEntry](t, h.send("POST", "/api/journal/entries", noteJSON, operator), 201)

	answer := h.ask(t, questionJSON, operator)
	if kinds(answer.Sources) != "portfolio,analysis" || !strings.Contains(answer.Answer, "1014.3 USD [1]") || !strings.Contains(answer.Answer, "[2]") {
		t.Fatalf("answer: %+v", answer)
	}
	if analysis := answer.Sources[1]; analysis.Number != 2 || analysis.ReadAt.IsZero() || *analysis.Mode != contract.BotModePaper || *analysis.Period != contract.All {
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

	withNotes := h.ask(t, `{"question":"E le note?","history":[{"question":"Come vanno?","answer":"Bene [1]."}],"includeJournal":true,"service":"openai","model":"gpt-test"}`, operator)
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
	h.configure(t, "openai", "gpt-test", operator)
	bot := h.startedBot(t, strings.Replace(botJSON, `"name":"`, `"name":"Riservato `, 1), operator)
	entry := decode[contract.JournalEntry](t, h.send("POST", "/api/journal/entries", noteJSON, operator), 201)

	id := path.Base(bot)
	backtest := h.newBacktest(t, strings.Replace(backtestJSON, `"name":"`, `"name":"Riservato `, 1), operator)
	// The stand-in completes it after a few readings.
	for range 4 {
		decode[contract.Backtest](t, h.send("GET", backtest, "", operator), 200)
	}
	calls := []assistanttest.Item{
		assistanttest.Call("backtest_trades", `{"backtestId":"`+path.Base(backtest)+`"}`),
		assistanttest.Call("trades", `{"botId":"`+id+`"}`),
		assistanttest.Call("analysis", `{"mode":"paper","period":"all","botId":"`+id+`"}`),
		assistanttest.Call("journal_note", `{"entryId":"`+entry.Id+`"}`),
		assistanttest.Call("trades", `{"botId":"../accounts?"}`),
		assistanttest.Call("journal_note", `{"entryId":"../../accounts"}`),
		assistanttest.Call("analysis", `{"mode":"paper","period":"2d"}`),
		assistanttest.Call("portfolio", `{"ownerId":"`+id+`"}`),
		assistanttest.Call("stop", `{"botId":"`+id+`"}`),
		assistanttest.Call("bots", `{}`),
		assistanttest.Call("backtests", `{}`),
		assistanttest.Call("journal", `{"botId":"`+id+`"}`),
		assistanttest.Call("portfolio", `{}`),
	}
	const refused = 9
	h.helper.Script(func(_ *http.Request, request assistanttest.Request) assistanttest.Reply {
		if len(request.Input) == 1 {
			return assistanttest.Calls(calls...)
		}
		return assistanttest.Says("Letto [1] [2] [3] e [9].")
	})
	question := strings.Replace(questionJSON, "false", "true", 1)
	for name, other := range map[string]*http.Cookie{"user": h.login(t, "analyst"), "admin": h.admin(t)} {
		h.configure(t, "openai", "gpt-test", other)
		before := len(h.helper.Requests())
		answer := h.ask(t, question, other)
		if kinds(answer.Sources) != "bots,backtests,journal,portfolio" && kinds(answer.Sources) != "bots,backtests,portfolio" {
			t.Errorf("%s read %s", name, kinds(answer.Sources))
		}
		if strings.Contains(answer.Answer, "[9]") {
			t.Errorf("%s got a reference to a source that does not exist: %s", name, answer.Answer)
		}
		request := h.helper.Requests()[before+1]
		if strings.Contains(request.Raw, "Riservato") || strings.Contains(request.Raw, "Ingresso anticipato") || strings.Contains(request.Raw, `"username"`) {
			t.Errorf("%s received data of another account", name)
		}
		for i, result := range request.Results()[:refused] {
			if !result.Failed() {
				t.Errorf("%s: call %d was not refused: %+v", name, i, result)
			}
		}
	}

	// The same calls work for the owner, and still change nothing.
	if answer := h.ask(t, question, operator); kinds(answer.Sources) != "backtestTrades,trades,analysis,journalEntry,bots,backtests,journal,portfolio" ||
		!strings.HasPrefix(*answer.Sources[1].BotName, "Riservato") ||
		!strings.HasPrefix(*answer.Sources[0].BacktestName, "Riservato") || *answer.Sources[3].EntryTitle != "Ingresso anticipato" {
		t.Errorf("the owner read %+v", answer.Sources)
	}
	if run := decode[contract.BotRun](t, h.send("GET", bot+"/run", "", operator), 200); run.State != contract.BotRunStateRunning {
		t.Errorf("the assistant changed the bot: %+v", run)
	}
}

func TestAssistantLimits(t *testing.T) {
	h := setup(t)
	operator := h.login(t, "operator")
	h.configure(t, "openai", "gpt-test", operator)
	status := func() contract.AssistantStatus {
		return decode[contract.AssistantStatus](t, h.send("GET", "/api/assistant", "", operator), 200)
	}
	if got := status(); !got.Enabled || *got.Provider != "OpenAI" || *got.RemainingQuestions != 5 {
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
		if request.ToolChoice == "none" {
			return assistanttest.Says("Basta.")
		}
		return assistanttest.Calls(assistanttest.Call("bots", `{}`), assistanttest.Call("bots", `{}`), assistanttest.Call("bots", `{}`))
	})
	if answer := h.ask(t, questionJSON, operator); len(answer.Sources) != 1 {
		t.Errorf("the same read has several numbers: %+v", answer.Sources)
	}
	requests := h.helper.Requests()
	if results := requests[len(requests)-1].Results(); !results[2].Failed() || !strings.Contains(results[2].Output, "read_limit") {
		t.Errorf("reads without limit: %+v", results)
	}

	// A higher limit applies at once and keeps the count of today.
	decode[contract.AssistantSettings](t, h.send("PUT", settingsPath, `{"service":"openai","model":"gpt-test","dailyQuestions":6}`, operator), 200)
	for _, test := range []struct {
		reply  assistanttest.Reply
		status int
		code   string
	}{
		{assistanttest.Refuses(), 502, "assistant_refused"},
		{assistanttest.Reply{Incomplete: "max_output_tokens"}, 502, "assistant_incomplete"},
		{assistanttest.Reply{Status: http.StatusPaymentRequired}, 503, "assistant_unavailable"},
		{assistanttest.Reply{Status: http.StatusUnauthorized}, 503, "assistant_key_rejected"},
	} {
		h.helper.Script(func(*http.Request, assistanttest.Request) assistanttest.Reply { return test.reply })
		assertProblem(t, h.send("POST", assistantQuestionPath, questionJSON, operator), test.status, test.code)
	}
	assertProblem(t, h.send("POST", assistantQuestionPath, questionJSON, operator), 429, "assistant_daily_limit")
	if got := status(); *got.RemainingQuestions != 0 {
		t.Errorf("status at the limit: %+v", got)
	}
}

func TestAssistantSettingsBelongToOneAccount(t *testing.T) {
	h := setup(t)
	operator, admin := h.login(t, "operator"), h.admin(t)
	status := func(owner *http.Cookie) contract.AssistantStatus {
		return decode[contract.AssistantStatus](t, h.send("GET", "/api/assistant", "", owner), 200)
	}
	assertProblem(t, h.send("POST", assistantQuestionPath, questionJSON, operator), 503, "assistant_not_configured")
	const withoutKey = `{"service":"deepseek","model":"deepseek-flash","dailyQuestions":7}`
	assertProblem(t, h.send("PUT", settingsPath, withoutKey, operator), 409, "assistant_key_required")
	for _, invalid := range []string{
		`{"service":"other","model":"gpt-test","dailyQuestions":5,"apiKey":"fixture-key"}`,
		`{"service":"anthropic","model":"gpt-test","dailyQuestions":5,"apiKey":"fixture-key"}`,
		`{"service":"openai","model":"gpt-test","dailyQuestions":5,"apiKey":"fixture key"}`,
		`{"service":"openai","model":"gpt-test","dailyQuestions":0,"apiKey":"fixture-key"}`,
	} {
		assertProblem(t, h.send("PUT", settingsPath, invalid, operator), 400, "invalid_request")
	}

	// Every service answers with the same reads.
	for _, service := range [][2]string{{"openai", "gpt-test"}, {"anthropic", "claude-test"}, {"deepseek", "deepseek-test"}} {
		h.configure(t, service[0], service[1], operator)
		question := strings.NewReplacer("openai", service[0], "gpt-test", service[1]).Replace(questionJSON)
		if answer := h.ask(t, question, operator); len(answer.Sources) == 0 || h.helper.Requests()[0].Service != "openai" {
			t.Errorf("%s: %+v", service[0], answer)
		}
		requests := h.helper.Requests()
		if last := requests[len(requests)-1]; last.Service != service[0] || last.Model != service[1] {
			t.Errorf("the question went to %s, %s", last.Service, last.Model)
		}
	}
	// What the page told the user is no longer true.
	assertProblem(t, h.send("POST", assistantQuestionPath, questionJSON, operator), 409, "assistant_service_changed")

	// The key stays when only the rest changes, and never comes back.
	saved := h.send("PUT", settingsPath, withoutKey, operator)
	body, err := io.ReadAll(saved.Body)
	if err != nil || saved.StatusCode != 200 || strings.Contains(string(body), assistanttest.Key) || !strings.Contains(string(body), `"dailyQuestions":7`) {
		t.Fatalf("status %d: %s", saved.StatusCode, body)
	}
	if got := status(operator); !got.Enabled || *got.Provider != "DeepSeek" || *got.RemainingQuestions != 4 {
		t.Errorf("status: %+v", got)
	}
	var row string
	if err := h.db.QueryRow(t.Context(), `SELECT encode(sealed_key,'escape') FROM lab_assistant_settings`).Scan(&row); err != nil || strings.Contains(row, assistanttest.Key) {
		t.Errorf("the key is stored in clear: %v", err)
	}

	// Another account, even an administrator, neither sees nor uses nor removes it.
	if settings := decode[contract.AssistantSettings](t, h.send("GET", settingsPath, "", admin), 200); settings.Current != nil || status(admin).Enabled {
		t.Errorf("the administrator got %+v", settings.Current)
	}
	if response := h.send("DELETE", settingsPath, "", admin); response.StatusCode != 204 {
		t.Errorf("delete without settings: %d", response.StatusCode)
	}
	if _, err := h.db.Exec(t.Context(), `INSERT INTO lab_assistant_settings(owner_id,service,model,daily_questions,sealed_key)
		SELECT a.id,s.service,s.model,s.daily_questions,s.sealed_key FROM lab_accounts a, lab_assistant_settings s WHERE a.role='admin'`); err != nil {
		t.Fatal(err)
	}
	if settings := decode[contract.AssistantSettings](t, h.send("GET", settingsPath, "", admin), 200); settings.Current.KeyReadable || status(admin).Enabled {
		t.Error("a key copied to another account works")
	}

	if response := h.send("DELETE", settingsPath, "", operator); response.StatusCode != 204 || status(operator).Enabled {
		t.Errorf("delete: %d", response.StatusCode)
	}
	h.handler = newAuthHandler(t, h.repo, nil, nil)
	assertProblem(t, h.send("PUT", settingsPath, strings.Replace(withoutKey, "}", `,"apiKey":"fixture-key"}`, 1), operator), 503, "assistant_encryption_missing")
}

func TestLongAnswersOutliveTheServerDeadlines(t *testing.T) {
	h := setup(t)
	operator := h.login(t, "operator")
	h.configure(t, "openai", "gpt-test", operator)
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
