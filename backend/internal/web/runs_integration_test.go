//go:build integration

package web

import (
	"net/http"
	"strings"
	"testing"

	"github.com/d-rouge/labcontroller/internal/contract"
)

func (h harness) newBot(t *testing.T, settings string, owner *http.Cookie) string {
	t.Helper()
	return "/api/bots/" + decode[contract.Bot](t, h.send("POST", "/api/bots", settings, owner), 201).Id
}

func TestBotLifecycle(t *testing.T) {
	h := setup(t)
	operator := h.login(t, "operator")
	bot := h.newBot(t, botJSON, operator)
	state := func(method, suffix, body string) contract.BotRun {
		t.Helper()
		return decode[contract.BotRun](t, h.send(method, bot+suffix, body, operator), 200)
	}
	if run := state("GET", "/run", ""); run.State != contract.BotRunStateNeverStarted {
		t.Fatalf("new bot: %+v", run)
	}
	assertProblem(t, h.send("GET", bot+"/results", "", operator), 404, "bot_never_started")
	assertProblem(t, h.send("POST", bot+"/stop", "", operator), 409, "bot_stopped")
	assertProblem(t, h.send("POST", bot+"/start", `{"revision":2}`, operator), 409, "revision_conflict")

	if run := state("POST", "/start", `{"revision":1}`); run.State != contract.BotRunStateRunning || !run.Responding || run.Revision == nil {
		t.Fatalf("started bot: %+v", run)
	}
	if run := state("POST", "/pause", ""); run.State != contract.BotRunStatePaused || run.EntriesAllowed == nil || *run.EntriesAllowed {
		t.Fatalf("paused bot: %+v", run)
	}
	if run := state("POST", "/resume", ""); run.State != contract.BotRunStateRunning {
		t.Fatalf("resumed bot: %+v", run)
	}
	h.controller.SetSilent(true)
	list := decode[contract.BotRunList](t, h.send("GET", "/api/bot-runs", "", operator), 200)
	if len(list.Items) != 1 || list.Items[0].Responding || state("GET", "/run", "").Responding {
		t.Fatalf("a silent bot counts as responding: %+v", list.Items)
	}
	if run := state("POST", "/stop", ""); run.State != contract.BotRunStateStopped || !run.Responding {
		t.Fatalf("stopped bot: %+v", run)
	}
	assertProblem(t, h.send("POST", bot+"/pause", "", operator), 409, "bot_stopped")

	// Results stay readable while the bot is stopped.
	results := decode[contract.BotResults](t, h.send("GET", bot+"/results", "", operator), 200)
	if results.CapitalUsd != "1000.50" || results.Position == nil {
		t.Fatalf("results: %+v", results)
	}
	page := decode[contract.BotTradePage](t, h.send("GET", bot+"/trades?limit=2", "", operator), 200)
	if len(page.Items) != 2 || page.Next == nil || page.Items[0].ClosedAt != nil {
		t.Fatalf("first page of trades: %+v", page)
	}
	oldest := page.Items[1]
	for _, id := range []string{oldest.TradeId, strings.ReplaceAll(oldest.TradeId, ":", "%3A")} {
		if trade := decode[contract.BotTrade](t, h.send("GET", bot+"/trades/"+id, "", operator), 200); trade.Number != oldest.Number {
			t.Fatalf("trade %s: %+v", id, trade)
		}
	}
	assertProblem(t, h.send("GET", bot+"/trades/BTC:9:long", "", operator), 404, "trade_not_found")
	assertProblem(t, h.send("GET", bot+"/trades/..%2Fresults", "", operator), 404, "api_not_found")

	changed := `{"revision":1,"settings":` + strings.Replace(botJSON, `"1000.5"`, `"2000"`, 1) + `}`
	decode[contract.Bot](t, h.send("PUT", bot, changed, operator), 200)
	assertProblem(t, h.send("POST", bot+"/start", `{"revision":2}`, operator), 409, "ledger_conflict")
}

func TestStartRespectsTheVenue(t *testing.T) {
	h := setup(t)
	operator := h.login(t, "operator")
	markets := decode[contract.MarketList](t, h.send("GET", "/api/markets", "", operator), 200)
	if len(markets.Items) == 0 || markets.Items[0].MaxLeverage < 1 || markets.ReadAt.IsZero() {
		t.Fatalf("markets: %+v", markets)
	}
	testnet := decode[contract.MarketList](t, h.send("GET", "/api/markets?mode=testnet", "", operator), 200)
	if len(testnet.Items) == 0 || testnet.Items[0].MaxLeverage == markets.Items[0].MaxLeverage {
		t.Fatalf("testnet markets: %+v", testnet)
	}
	risky := h.newBot(t, strings.Replace(botJSON, `"leverage":2`, `"leverage":500`, 1), operator)
	assertProblem(t, h.send("POST", risky+"/start", `{"revision":1}`, operator), 400, "leverage_above_venue_max")
	unknown := h.newBot(t, strings.Replace(botJSON, `"market":"BTC"`, `"market":"NOPE"`, 1), operator)
	assertProblem(t, h.send("POST", unknown+"/start", `{"revision":1}`, operator), 400, "bot_settings_refused")
}

func TestRunsBelongToTheirOwner(t *testing.T) {
	h := setup(t)
	operator, analyst, admin := h.login(t, "operator"), h.login(t, "analyst"), h.admin(t)
	bot := h.newBot(t, botJSON, operator)
	decode[contract.BotRun](t, h.send("POST", bot+"/start", `{"revision":1}`, operator), 200)
	for _, other := range []*http.Cookie{analyst, admin} {
		for _, target := range []string{"/run", "/results", "/trades", "/trades/BTC:1000:long"} {
			assertProblem(t, h.send("GET", bot+target, "", other), 404, "bot_not_found")
		}
		for _, command := range []string{"/pause", "/resume", "/stop"} {
			assertProblem(t, h.send("POST", bot+command, "", other), 404, "bot_not_found")
		}
		assertProblem(t, h.send("POST", bot+"/start", `{"revision":1}`, other), 404, "bot_not_found")
		if list := decode[contract.BotRunList](t, h.send("GET", "/api/bot-runs", "", other), 200); len(list.Items) != 0 {
			t.Fatal("listed the bots of another account")
		}
	}
	if run := decode[contract.BotRun](t, h.send("GET", bot+"/run", "", operator), 200); run.State != contract.BotRunStateRunning {
		t.Fatalf("another account changed the bot: %+v", run)
	}
}

func TestMissingController(t *testing.T) {
	h := setup(t)
	operator := h.login(t, "operator")
	bot := h.newBot(t, botJSON, operator)
	requests := func(code string) {
		t.Helper()
		assertProblem(t, h.send("GET", "/api/bot-runs", "", operator), 503, code)
		assertProblem(t, h.send("GET", "/api/markets", "", operator), 503, code)
		assertProblem(t, h.send("GET", exchangeAccounts, "", operator), 503, code)
		assertProblem(t, h.send("GET", bot+"/run", "", operator), 503, code)
		assertProblem(t, h.send("POST", bot+"/start", `{"revision":1}`, operator), 503, code)
		assertProblem(t, h.send("POST", bot+"/stop", "", operator), 503, code)
		decode[contract.Bot](t, h.send("GET", bot, "", operator), 200)
	}
	h.server.Close()
	requests("controller_unavailable")
	h.handler = newAuthHandler(t, h.repo, nil, nil)
	requests("controller_not_configured")
}
