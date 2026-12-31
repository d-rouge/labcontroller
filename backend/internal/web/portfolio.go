package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/d-rouge/labcontroller/internal/bots"
	"github.com/d-rouge/labcontroller/internal/contract"
	"github.com/d-rouge/labcontroller/internal/controller"
	"github.com/d-rouge/labcontroller/internal/performance"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

const (
	// The controller reads one file per request, and the client opens at most 16 connections.
	parallelReads = 8
	tradesPerPage = 200
	maxTrades     = 10000
)

var errTooLarge = apiError{http.StatusUnprocessableEntity, "analysis_too_large"}

// startedRun is a run together with the settings the bot was started with, which decide what its results mean.
type startedRun struct {
	contract.BotRun
	Settings struct {
		Mode   contract.BotMode `json:"mode"`
		Market string           `json:"market"`
	} `json:"settings"`
}

// ownedRun is a bot of the signed-in account. started is nil when it never ran.
type ownedRun struct {
	bot     bots.Bot
	mode    contract.BotMode
	market  string
	started *contract.BotRun
}

// ownedRuns joins the bots of the account with what the controller knows about them, oldest first.
func (s *api) ownedRuns(ctx context.Context, action string, client *controller.Client) ([]ownedRun, error) {
	owner := currentSession(ctx).AccountID
	var list struct {
		Items []startedRun `json:"items"`
	}
	if err := client.Get(ctx, controller.BotPath(owner), &list); err != nil {
		return nil, s.controllerError(ctx, err, action)
	}
	started := make(map[string]*startedRun, len(list.Items))
	for i := range list.Items {
		started[list.Items[i].BotId] = &list.Items[i]
	}
	var runs []ownedRun
	for after := ""; ; {
		const size = 100
		rows, err := s.store.ListBots(ctx, owner, after, size)
		if err != nil {
			return nil, s.storeError(ctx, err, action, "", botNotFound)
		}
		for _, bot := range rows {
			run := ownedRun{bot: bot, mode: contract.BotMode(bot.Settings.Mode), market: bot.Settings.Market}
			if known := started[bot.ID]; known != nil {
				state := withResponding(known.BotRun)
				run.started, run.mode, run.market = &state, known.Settings.Mode, known.Settings.Market
			}
			runs = append(runs, run)
		}
		if len(rows) < size {
			return runs, nil
		}
		after = rows[len(rows)-1].ID
	}
}

// forEach calls read for every index with bounded concurrency. The first error cancels the other calls and is returned.
func forEach(ctx context.Context, count int, read func(ctx context.Context, index int) error) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var group sync.WaitGroup
	slots := make(chan struct{}, parallelReads)
	for index := range count {
		slots <- struct{}{}
		group.Go(func() {
			defer func() { <-slots }()
			if ctx.Err() != nil {
				return
			}
			if err := read(ctx, index); err != nil {
				cancel(err)
			}
		})
	}
	group.Wait()
	return context.Cause(ctx)
}

// unreadable reports a bot whose saved results are damaged. Any other failure makes the whole answer unreliable.
func unreadable(err error) bool {
	var refusal controller.Refusal
	return errors.As(err, &refusal) && refusal.Code == "ledger_unreadable"
}

func (s *api) GetPortfolio(ctx context.Context, _ contract.GetPortfolioRequestObject) (contract.GetPortfolioResponseObject, error) {
	client, err := s.bots()
	if err != nil {
		return nil, err
	}
	runs, err := s.ownedRuns(ctx, "GetPortfolio", client)
	if err != nil {
		return nil, err
	}
	results := make([]*contract.BotResults, len(runs))
	err = forEach(ctx, len(runs), func(ctx context.Context, i int) error {
		if runs[i].started == nil {
			return nil
		}
		var read contract.BotResults
		err := client.Get(ctx, controller.BotPath(runs[i].bot.OwnerID, runs[i].bot.ID, "results"), &read)
		if err == nil {
			results[i] = &read
		} else if !unreadable(err) {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, s.controllerError(ctx, err, "GetPortfolio")
	}
	portfolio, err := newPortfolio(runs, results)
	if err != nil {
		return nil, s.controllerError(ctx, err, "GetPortfolio")
	}
	return contract.GetPortfolio200JSONResponse(portfolio), nil
}

// newPortfolio groups the bots by mode, in the order in which modes first appear.
func newPortfolio(runs []ownedRun, results []*contract.BotResults) (contract.Portfolio, error) {
	portfolio := contract.Portfolio{Groups: []contract.PortfolioGroup{}}
	groups := map[contract.BotMode]*totals{}
	var order []contract.BotMode
	for i, run := range runs {
		group := groups[run.mode]
		if group == nil {
			group = &totals{}
			groups[run.mode] = group
			order = append(order, run.mode)
		}
		if err := group.add(run, results[i]); err != nil {
			return portfolio, err
		}
	}
	for _, mode := range order {
		portfolio.Groups = append(portfolio.Groups, groups[mode].group(mode))
	}
	return portfolio, nil
}

type totals struct {
	bots                                                                      []contract.PortfolioBot
	counts                                                                    contract.PortfolioTotals
	capital, balance, equity, realized, unrealized, fees, funding, positioned performance.Sum
}

func (t *totals) add(run ownedRun, results *contract.BotResults) error {
	item := contract.PortfolioBot{
		Name: run.bot.Settings.Name, Market: run.market, CapitalUsd: run.bot.Settings.CapitalUSD, Results: results,
		Run: contract.BotRun{
			BotId: run.bot.ID, State: contract.BotRunStateNeverStarted, Desired: contract.BotRunDesiredStopped, Responding: true,
		},
	}
	switch {
	case run.started == nil:
		t.counts.NeverStartedBots++
	case results == nil:
		item.Run = *run.started
		t.counts.UnreadableBots++
	default:
		item.Run, item.CapitalUsd = *run.started, results.CapitalUsd
		t.counts.CountedBots++
		t.counts.ClosedTrades += results.ClosedTrades
		t.counts.WinningTrades += results.WinningTrades
		t.counts.FundingPending = t.counts.FundingPending || results.FundingPending
		amounts := map[*performance.Sum]string{
			&t.capital: results.CapitalUsd, &t.balance: results.BalanceUsd, &t.equity: results.EquityUsd,
			&t.realized: results.RealizedPnlUsd, &t.unrealized: results.UnrealizedPnlUsd,
			&t.fees: results.FeesUsd, &t.funding: results.FundingUsd,
		}
		if position := results.Position; position != nil {
			value, err := performance.Product(position.Quantity, position.MarkPrice)
			if err != nil {
				return err
			}
			t.counts.OpenPositions++
			item.PositionValueUsd = &value
			amounts[&t.positioned] = value
		}
		for sum, amount := range amounts {
			if err := sum.Add(amount); err != nil {
				return err
			}
		}
	}
	t.bots = append(t.bots, item)
	return nil
}

func (t *totals) group(mode contract.BotMode) contract.PortfolioGroup {
	sums := t.counts
	sums.CapitalUsd, sums.BalanceUsd, sums.EquityUsd = t.capital.String(), t.balance.String(), t.equity.String()
	sums.RealizedPnlUsd, sums.UnrealizedPnlUsd = t.realized.String(), t.unrealized.String()
	sums.FeesUsd, sums.FundingUsd, sums.PositionsValueUsd = t.fees.String(), t.funding.String(), t.positioned.String()
	return contract.PortfolioGroup{Mode: mode, Totals: sums, Bots: t.bots}
}

var periodDays = map[contract.AnalysisPeriod]int{contract.N7d: 7, contract.N30d: 30, contract.N90d: 90, contract.N365d: 365}

func (s *api) GetAnalysis(ctx context.Context, req contract.GetAnalysisRequestObject) (contract.GetAnalysisResponseObject, error) {
	if req.Params.BotId != nil {
		if _, err := s.store.Bot(ctx, currentSession(ctx).AccountID, *req.Params.BotId); err != nil {
			return nil, s.storeError(ctx, err, "GetAnalysis", *req.Params.BotId, botNotFound)
		}
	}
	client, err := s.bots()
	if err != nil {
		return nil, err
	}
	all, err := s.ownedRuns(ctx, "GetAnalysis", client)
	if err != nil {
		return nil, err
	}
	var runs []ownedRun
	for _, run := range all {
		if run.started != nil && run.mode == req.Params.Mode && (req.Params.BotId == nil || run.bot.ID == *req.Params.BotId) {
			runs = append(runs, run)
		}
	}

	today := performance.StartOfDay(time.Now())
	result := contract.Analysis{Mode: req.Params.Mode, Period: contract.N30d, To: openapi_types.Date{Time: today}}
	if req.Params.Period != nil {
		result.Period = *req.Params.Period
	}
	var from time.Time
	if days := periodDays[result.Period]; days > 0 {
		from = today.AddDate(0, 0, 1-days)
		result.From = &openapi_types.Date{Time: from}
	}
	var lock sync.Mutex
	var trades []performance.Trade
	err = forEach(ctx, len(runs), func(ctx context.Context, i int) error {
		closed, err := closedTrades(ctx, client, runs[i], from)
		lock.Lock()
		defer lock.Unlock()
		switch {
		case unreadable(err):
			result.UnreadableBots++
			return nil
		case err != nil:
			return err
		case len(trades)+len(closed) > maxTrades:
			return errTooLarge
		}
		result.CountedBots++
		trades = append(trades, closed...)
		return nil
	})
	if errors.Is(err, errTooLarge) {
		return nil, errTooLarge
	}
	var analysis performance.Analysis
	if err == nil {
		analysis, err = performance.Analyse(trades)
	}
	if err != nil {
		return nil, s.controllerError(ctx, err, "GetAnalysis")
	}
	describe(&result, analysis)
	return contract.GetAnalysis200JSONResponse(result), nil
}

// closedTrades reads the trades of a started bot that were closed at from or later.
func closedTrades(ctx context.Context, client *controller.Client, run ownedRun, from time.Time) ([]performance.Trade, error) {
	var closed []performance.Trade
	query := url.Values{"limit": {strconv.Itoa(tradesPerPage)}}
	for {
		var page contract.BotTradePage
		if err := client.Get(ctx, controller.BotPath(run.bot.OwnerID, run.bot.ID, "trades")+"?"+query.Encode(), &page); err != nil {
			return nil, err
		}
		for _, trade := range page.Items {
			if trade.ClosedAt == nil {
				continue
			}
			// Newest first, and a bot holds one position at a time: every older trade was closed earlier.
			if trade.ClosedAt.Before(from) {
				return closed, nil
			}
			reason := ""
			if trade.ExitReason != nil {
				reason = *trade.ExitReason
			}
			closed = append(closed, performance.Trade{
				BotID: run.bot.ID, BotName: run.bot.Settings.Name, Market: run.market, Direction: string(trade.Direction), ExitReason: reason,
				ClosedAt: *trade.ClosedAt, NetUSD: trade.PnlUsd, FeesUSD: trade.FeesUsd, FundingUSD: trade.FundingUsd,
			})
		}
		if page.Next == nil {
			return closed, nil
		}
		if len(closed) >= maxTrades {
			return nil, errTooLarge
		}
		query.Set("before", strconv.Itoa(*page.Next))
	}
}

func describe(result *contract.Analysis, analysis performance.Analysis) {
	result.Summary = contract.AnalysisSummary{
		ClosedTrades: analysis.Trades, WinningTrades: analysis.Wins, LosingTrades: analysis.Losses,
		NetUsd: analysis.Net, ProfitUsd: analysis.Profit, LossUsd: analysis.Loss, FeesUsd: analysis.Fees, FundingUsd: analysis.Funding,
		MaxDrawdownUsd: analysis.MaxDrawdown, AverageUsd: analysis.Average, AverageWinUsd: analysis.AverageWin, AverageLossUsd: analysis.AverageLoss,
		BestUsd: analysis.Best, WorstUsd: analysis.Worst, ProfitFactor: analysis.ProfitFactor,
	}
	result.Days = make([]contract.AnalysisDay, 0, len(analysis.Days))
	for _, day := range analysis.Days {
		result.Days = append(result.Days, contract.AnalysisDay{
			Day: openapi_types.Date{Time: day.Date}, ClosedTrades: day.Trades, NetUsd: day.Net, CumulativeUsd: day.Cumulative,
		})
	}
	result.ByBot, result.ByMarket = slicesOf(analysis.Bots), slicesOf(analysis.Markets)
	result.ByDirection, result.ByExitReason = slicesOf(analysis.Directions), slicesOf(analysis.ExitReasons)
}

func slicesOf(items []performance.Slice) contract.AnalysisSlices {
	list := make(contract.AnalysisSlices, 0, len(items))
	for _, item := range items {
		list = append(list, contract.AnalysisSlice{
			Key: item.Key, Label: item.Label, ClosedTrades: item.Trades, WinningTrades: item.Wins, NetUsd: item.Net,
		})
	}
	return list
}
