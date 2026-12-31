package performance

import (
	"testing"
	"time"
)

func TestSumIsExact(t *testing.T) {
	var sum Sum
	for _, amount := range []string{"0.1", "0.2", "-0.000000000000000000000000000001", "123456789012345678901234567890"} {
		if err := sum.Add(amount); err != nil {
			t.Fatal(err)
		}
	}
	if got := sum.String(); got != "123456789012345678901234567890.299999999999999999999999999999" {
		t.Fatalf("sum = %s", got)
	}
	for _, amount := range []string{"", "1e9", "1/3", "NaN", "0x10", "1.", " 1"} {
		if sum.Add(amount) == nil {
			t.Errorf("accepted %q", amount)
		}
	}
}

func TestAnalyse(t *testing.T) {
	at := func(day, hour int) time.Time { return time.Date(2026, 12, day, hour, 0, 0, 0, time.UTC) }
	trade := func(bot, market, net string, closed time.Time) Trade {
		return Trade{BotID: bot, BotName: "Bot " + bot, Market: market, Direction: "long", ExitReason: "STOP",
			ClosedAt: closed, NetUSD: net, FeesUSD: "0.1", FundingUSD: "-0.01"}
	}
	// Given out of order, as they arrive from different bots.
	got, err := Analyse([]Trade{
		trade("b", "ETH", "-4", at(3, 1)),
		trade("a", "BTC", "10.5", at(1, 23)),
		trade("a", "BTC", "-3", at(2, 0)),
		trade("b", "ETH", "-3.25", at(2, 5)),
		trade("a", "BTC", "0", at(5, 0)),
		trade("a", "BTC", "2", at(5, 1)),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Trades != 6 || got.Wins != 2 || got.Losses != 3 {
		t.Fatalf("counts: %+v", got)
	}
	for name, pair := range map[string][2]string{
		"net": {got.Net, "2.25"}, "profit": {got.Profit, "12.5"}, "loss": {got.Loss, "-10.25"},
		"fees": {got.Fees, "0.6"}, "funding": {got.Funding, "-0.06"}, "drawdown": {got.MaxDrawdown, "10.25"},
		"average": {*got.Average, "0.38"}, "average win": {*got.AverageWin, "6.25"}, "average loss": {*got.AverageLoss, "-3.42"},
		"best": {*got.Best, "10.5"}, "worst": {*got.Worst, "-4"},
		"second day": {got.Days[1].Net, "-6.25"}, "last cumulative": {got.Days[3].Cumulative, "2.25"},
		"best bot": {got.Bots[0].Net, "9.5"}, "worst market": {got.Markets[1].Net, "-7.25"},
	} {
		if pair[0] != pair[1] {
			t.Errorf("%s = %s, want %s", name, pair[0], pair[1])
		}
	}
	if len(got.Days) != 4 || got.Days[1].Trades != 2 || got.Bots[0].Label != "Bot a" || got.Bots[0].Wins != 2 {
		t.Errorf("days %+v, bots %+v", got.Days, got.Bots)
	}
	if *got.ProfitFactor < 1.21 || *got.ProfitFactor > 1.22 {
		t.Errorf("profit factor = %v", *got.ProfitFactor)
	}
}

func TestAnalyseLeavesOutWhatCannotBeComputed(t *testing.T) {
	empty, err := Analyse(nil)
	if err != nil || empty.Net != "0" || empty.Average != nil || empty.Best != nil || empty.ProfitFactor != nil {
		t.Fatalf("no trades: %+v, %v", empty, err)
	}
	// The first trade loses, so the fall starts from zero.
	losing, err := Analyse([]Trade{{NetUSD: "-5", FeesUSD: "0", FundingUSD: "0"}})
	if err != nil || losing.MaxDrawdown != "5" || losing.AverageWin != nil || *losing.Best != "-5" {
		t.Fatalf("one losing trade: %+v, %v", losing, err)
	}
}
