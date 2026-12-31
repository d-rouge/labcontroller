package web

import (
	"testing"

	"github.com/d-rouge/labcontroller/internal/bots"
	"github.com/d-rouge/labcontroller/internal/contract"
)

func TestPortfolioNeverMixesModes(t *testing.T) {
	run := func(id string, mode contract.BotMode) ownedRun {
		return ownedRun{bot: bots.Bot{ID: id, Settings: bots.Settings{Name: id, CapitalUSD: "999"}}, mode: mode, market: "BTC",
			started: &contract.BotRun{BotId: id, State: contract.BotRunStateStopped}}
	}
	results := func(capital, equity string) *contract.BotResults {
		return &contract.BotResults{CapitalUsd: capital, BalanceUsd: capital, EquityUsd: equity, RealizedPnlUsd: "0",
			UnrealizedPnlUsd: "0", FeesUsd: "0.1", FundingUsd: "0"}
	}
	got, err := newPortfolio(
		[]ownedRun{run("a", contract.BotModePaper), run("b", "other"), run("c", contract.BotModePaper)},
		[]*contract.BotResults{results("100", "100.1"), results("5000", "4000"), results("200", "200.2")},
	)
	if err != nil || len(got.Groups) != 2 {
		t.Fatalf("groups: %+v, %v", got.Groups, err)
	}
	paper, other := got.Groups[0], got.Groups[1]
	if paper.Mode != contract.BotModePaper || paper.Totals.CapitalUsd != "300" || paper.Totals.EquityUsd != "300.3" || paper.Totals.FeesUsd != "0.2" {
		t.Errorf("paper totals: %+v", paper.Totals)
	}
	if other.Mode != "other" || other.Totals.CapitalUsd != "5000" || len(other.Bots) != 1 {
		t.Errorf("other totals: %+v", other.Totals)
	}
	broken := results("100", "1e5")
	if _, err := newPortfolio([]ownedRun{run("a", contract.BotModePaper)}, []*contract.BotResults{broken}); err == nil {
		t.Error("summed an invalid amount")
	}
}
