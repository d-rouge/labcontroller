//go:build integration

package web

import (
	"net/http"
	"strings"
	"testing"

	"github.com/d-rouge/labcontroller/internal/contract"
	"github.com/d-rouge/labcontroller/internal/controller/controllertest"
)

var backtestJSON = strings.NewReplacer(`"mode":"paper",`, "", `"leverage":2}}`, `"leverage":2},"from":"2026-10-01","to":"2026-10-31"}`).Replace(botJSON)

func (h harness) newBacktest(t *testing.T, settings string, owner *http.Cookie) string {
	t.Helper()
	return "/api/backtests/" + decode[contract.Backtest](t, h.send("POST", "/api/backtests", settings, owner), 201).BacktestId
}

func TestBacktestLifecycle(t *testing.T) {
	h := setup(t)
	operator := h.login(t, "operator")
	target := h.newBacktest(t, backtestJSON, operator)
	read := func() contract.Backtest {
		t.Helper()
		return decode[contract.Backtest](t, h.send("GET", target, "", operator), 200)
	}
	if got := read(); got.State != contract.BacktestStatePreparing || got.Progress == nil || got.Summary != nil {
		t.Fatalf("unfinished backtest: %+v", got)
	}
	assertProblem(t, h.send("GET", target+"/report", "", operator), 409, "backtest_not_completed")
	assertProblem(t, h.send("GET", target+"/trades", "", operator), 409, "backtest_not_completed")
	read()
	done := read()
	if done.State != contract.BacktestStateCompleted || done.Progress != nil || done.Summary == nil || done.Summary.ClosedTrades == 0 {
		t.Fatalf("completed backtest: %+v", done)
	}
	if kind, err := done.Settings.Strategy.Discriminator(); err != nil || kind != "emaAtrPullback" || done.Settings.From.String() != "2026-10-01" {
		t.Fatalf("settings changed on the way: %+v", done.Settings)
	}
	if report := decode[contract.BacktestReport](t, h.send("GET", target+"/report", "", operator), 200); len(report.Curve) < 2 || report.ResultHash == "" {
		t.Fatalf("report: %+v", report)
	}
	page := decode[contract.BotTradePage](t, h.send("GET", target+"/trades?limit=1", "", operator), 200)
	if len(page.Items) != 1 || page.Next == nil {
		t.Fatalf("trades: %+v", page)
	}
	assertProblem(t, h.send("POST", target+"/cancel", "", operator), 409, "backtest_finished")

	router := strings.NewReplacer(botStrategyJSON(t), `{"kind":"regimeRouter","stopScale":1}`, "Pullback BTC", controllertest.StuckBacktest).Replace(backtestJSON)
	stuck := h.newBacktest(t, router, operator)
	if got := decode[contract.Backtest](t, h.send("POST", stuck+"/cancel", "", operator), 200); got.State != contract.BacktestStateCancelled {
		t.Fatalf("cancelled backtest: %+v", got)
	}
}

func botStrategyJSON(t *testing.T) string {
	t.Helper()
	_, rest, found := strings.Cut(botJSON, `"strategy":`)
	strategy, _, closed := strings.Cut(rest, `,"risk"`)
	if !found || !closed {
		t.Fatal("the bot fixture has no strategy")
	}
	return strategy
}

func TestBacktestsBelongToTheirOwner(t *testing.T) {
	h := setup(t)
	operator, analyst, admin := h.login(t, "operator"), h.login(t, "analyst"), h.admin(t)
	first := h.newBacktest(t, backtestJSON, operator)
	second := h.newBacktest(t, backtestJSON, operator)

	for name, other := range map[string]*http.Cookie{"user": analyst, "admin": admin} {
		for _, call := range [][2]string{{"GET", ""}, {"POST", "/cancel"}, {"GET", "/report"}, {"GET", "/trades"}} {
			assertProblem(t, h.send(call[0], first+call[1], "", other), 404, "backtest_not_found")
		}
		if list := decode[contract.BacktestPage](t, h.send("GET", "/api/backtests", "", other), 200); len(list.Items) != 0 {
			t.Fatalf("%s listed another account's backtests", name)
		}
	}
	assertProblem(t, h.call("GET", first, ""), 401, "session_required")

	list := decode[contract.BacktestPage](t, h.send("GET", "/api/backtests?limit=1", "", operator), 200)
	if len(list.Items) != 1 || !strings.HasSuffix(second, list.Items[0].BacktestId) || list.Next == nil {
		t.Fatalf("first page: %+v", list)
	}
	list = decode[contract.BacktestPage](t, h.send("GET", "/api/backtests?limit=1&before="+*list.Next, "", operator), 200)
	if len(list.Items) != 1 || !strings.HasSuffix(first, list.Items[0].BacktestId) || list.Next != nil {
		t.Fatalf("second page: %+v", list)
	}
}

func TestBacktestValidation(t *testing.T) {
	h := setup(t)
	operator := h.login(t, "operator")
	for _, test := range []struct{ old, new, code string }{
		{`"market":"BTC"`, `"market":"BTC","mode":"paper"`, "invalid_request"},
		{`"emaAtrPullback"`, `"regimeRouter"`, "invalid_request"},
		{`"emaAtrPullback"`, `"unknown"`, "invalid_request"},
		{`"2026-10-31"`, `"2026-10-32"`, "invalid_request"},
		{`"2026-10-31"`, `"2026-09-30"`, "invalid_period"},
		{`"1000.5"`, `"0.00"`, "invalid_capital"},
		{`"slowPeriod":50`, `"slowPeriod":20`, "invalid_strategy"},
		{`"riskPerTrade":0.005`, `"riskPerTrade":0.5`, "invalid_risk"},
		{`"leverage":2`, `"leverage":500`, "leverage_above_venue_max"},
		{`"market":"BTC"`, `"market":"NOPE"`, "backtest_settings_refused"},
	} {
		body := strings.Replace(backtestJSON, test.old, test.new, 1)
		if body == backtestJSON {
			t.Fatalf("%s is not in the fixture", test.old)
		}
		assertProblem(t, h.send("POST", "/api/backtests", body, operator), 400, test.code)
	}
	for range 20 {
		h.newBacktest(t, backtestJSON, operator)
	}
	assertProblem(t, h.send("POST", "/api/backtests", backtestJSON, operator), 409, "backtest_queue_full")
}
