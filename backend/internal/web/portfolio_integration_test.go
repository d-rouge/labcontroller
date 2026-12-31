//go:build integration

package web

import (
	"net/http"
	"path"
	"strings"
	"testing"

	"github.com/d-rouge/labcontroller/internal/contract"
	"github.com/d-rouge/labcontroller/internal/performance"
)

func (h harness) startedBot(t *testing.T, settings string, owner *http.Cookie) string {
	t.Helper()
	bot := h.newBot(t, settings, owner)
	decode[contract.BotRun](t, h.send("POST", bot+"/start", `{"revision":1}`, owner), 200)
	return bot
}

func TestPortfolioEqualsTheSumOfItsBots(t *testing.T) {
	h := setup(t)
	operator := h.login(t, "operator")
	portfolio := func() contract.Portfolio {
		t.Helper()
		return decode[contract.Portfolio](t, h.send("GET", "/api/portfolio", "", operator), 200)
	}
	if empty := portfolio(); len(empty.Groups) != 0 {
		t.Fatalf("no bots: %+v", empty)
	}
	started := []string{
		h.startedBot(t, botJSON, operator),
		h.startedBot(t, strings.Replace(botJSON, `"1000.5"`, `"250.25"`, 1), operator),
	}
	decode[contract.BotRun](t, h.send("POST", started[1]+"/stop", "", operator), 200)
	h.newBot(t, botJSON, operator)

	var capital, equity, realized performance.Sum
	for _, bot := range started {
		results := decode[contract.BotResults](t, h.send("GET", bot+"/results", "", operator), 200)
		for sum, amount := range map[*performance.Sum]string{&capital: results.CapitalUsd, &equity: results.EquityUsd, &realized: results.RealizedPnlUsd} {
			if err := sum.Add(amount); err != nil {
				t.Fatal(err)
			}
		}
	}
	got := portfolio()
	if len(got.Groups) != 1 || got.Groups[0].Mode != contract.BotModePaper || len(got.Groups[0].Bots) != 3 {
		t.Fatalf("groups: %+v", got)
	}
	totals := got.Groups[0].Totals
	if totals.CapitalUsd != capital.String() || totals.EquityUsd != equity.String() || totals.RealizedPnlUsd != realized.String() {
		t.Errorf("totals differ from the bots: %+v", totals)
	}
	if totals.CountedBots != 2 || totals.NeverStartedBots != 1 || totals.OpenPositions != 2 || totals.PositionsValueUsd != "1205" {
		t.Errorf("counts: %+v", totals)
	}
	if idle := got.Groups[0].Bots[2]; idle.Results != nil || idle.Run.State != contract.BotRunStateNeverStarted || idle.CapitalUsd != "1000.50" {
		t.Errorf("bot never started: %+v", idle)
	}

	h.controller.BreakLedger(path.Base(started[0]))
	broken := portfolio().Groups[0]
	if broken.Totals.UnreadableBots != 1 || broken.Totals.CountedBots != 1 || broken.Totals.CapitalUsd != "250.25" || broken.Bots[0].Results != nil {
		t.Errorf("a damaged ledger is not reported: %+v", broken.Totals)
	}
}

func TestAnalysis(t *testing.T) {
	h := setup(t)
	operator := h.login(t, "operator")
	first := h.startedBot(t, botJSON, operator)
	h.startedBot(t, strings.Replace(botJSON, `"market":"BTC"`, `"market":"ETH"`, 1), operator)
	h.newBot(t, botJSON, operator)
	analysis := func(query string) contract.Analysis {
		t.Helper()
		return decode[contract.Analysis](t, h.send("GET", "/api/analysis?mode=paper"+query, "", operator), 200)
	}

	all := analysis("&period=all")
	if all.From != nil || all.CountedBots != 2 || all.Summary.ClosedTrades != 4 || all.Summary.NetUsd != "23.8" || len(all.ByMarket) != 2 || len(all.Days) != 2 {
		t.Fatalf("all trades: %+v", all)
	}
	// The realized result of the portfolio adds what the open trades have already paid.
	totals := decode[contract.Portfolio](t, h.send("GET", "/api/portfolio", "", operator), 200).Groups[0].Totals
	var realized performance.Sum
	for _, amount := range []string{all.Summary.NetUsd, "-0.1", "-0.1"} {
		if err := realized.Add(amount); err != nil {
			t.Fatal(err)
		}
	}
	if realized.String() != totals.RealizedPnlUsd {
		t.Errorf("analysis and portfolio disagree: %s, %s", realized.String(), totals.RealizedPnlUsd)
	}

	bot := "&botId=" + path.Base(first)
	if recent := analysis("&period=7d" + bot); recent.Summary.ClosedTrades != 0 || recent.CountedBots != 1 || recent.From == nil {
		t.Errorf("last week: %+v", recent)
	}
	// The default covers 30 days, and the older trade of the fake was closed 21 days ago.
	if month := analysis(bot); month.Period != contract.N30d || month.Summary.ClosedTrades != 2 {
		t.Errorf("default period: %+v", month)
	}

	h.controller.BreakLedger(path.Base(first))
	if broken := analysis("&period=all"); broken.UnreadableBots != 1 || broken.Summary.ClosedTrades != 2 {
		t.Errorf("a damaged ledger is not reported: %+v", broken)
	}
	assertProblem(t, h.send("GET", "/api/analysis", "", operator), 400, "invalid_request")
	assertProblem(t, h.send("GET", "/api/analysis?mode=paper&period=2d", "", operator), 400, "invalid_request")
}

func TestPortfolioIsPrivate(t *testing.T) {
	h := setup(t)
	operator := h.login(t, "operator")
	bot := h.startedBot(t, botJSON, operator)
	for _, other := range []*http.Cookie{h.login(t, "analyst"), h.admin(t)} {
		if got := decode[contract.Portfolio](t, h.send("GET", "/api/portfolio", "", other), 200); len(got.Groups) != 0 {
			t.Error("another account sees the portfolio")
		}
		if got := decode[contract.Analysis](t, h.send("GET", "/api/analysis?mode=paper&period=all", "", other), 200); got.CountedBots != 0 {
			t.Error("another account sees the analysis")
		}
		assertProblem(t, h.send("GET", "/api/analysis?mode=paper&botId="+path.Base(bot), "", other), 404, "bot_not_found")
	}
	assertProblem(t, h.call("GET", "/api/portfolio", ""), 401, "session_required")

	h.server.Close()
	assertProblem(t, h.send("GET", "/api/portfolio", "", operator), 503, "controller_unavailable")
	assertProblem(t, h.send("GET", "/api/analysis?mode=paper", "", operator), 503, "controller_unavailable")
}
