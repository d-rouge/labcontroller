package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/d-rouge/labcontroller/internal/contract"
	"github.com/d-rouge/labcontroller/internal/controller"
)

// backtestRefusals translates the codes that mean something else for a backtest than for a bot.
var backtestRefusals = map[string]apiError{
	"not_found":              {http.StatusNotFound, "backtest_not_found"},
	"invalid_settings":       {http.StatusBadRequest, "backtest_settings_refused"},
	"queue_full":             {http.StatusConflict, "backtest_queue_full"},
	"backtest_finished":      {http.StatusConflict, "backtest_finished"},
	"backtest_not_completed": {http.StatusConflict, "backtest_not_completed"},
}

func (s *api) backtestError(ctx context.Context, err error, action string) error {
	var refusal controller.Refusal
	if errors.As(err, &refusal) {
		if failure, known := backtestRefusals[refusal.Code]; known {
			return failure
		}
	}
	return s.controllerError(ctx, err, action)
}

// readBacktests fills out with what the controller holds under the backtests of the owner in the session.
// The controller keeps the owner of each backtest and hides those of others.
func (s *api) readBacktests(ctx context.Context, action string, query url.Values, out any, segments ...string) error {
	client, err := s.bots()
	if err != nil {
		return err
	}
	target := controller.BacktestPath(currentSession(ctx).AccountID, segments...)
	if len(query) != 0 {
		target += "?" + query.Encode()
	}
	if err := client.Get(ctx, target, out); err != nil {
		return s.backtestError(ctx, err, action)
	}
	return nil
}

func (s *api) ListBacktests(ctx context.Context, req contract.ListBacktestsRequestObject) (contract.ListBacktestsResponseObject, error) {
	query := limitQuery(req.Params.Limit)
	if req.Params.Before != nil {
		query.Set("before", *req.Params.Before)
	}
	list := contract.BacktestPage{Items: []contract.Backtest{}}
	if err := s.readBacktests(ctx, "ListBacktests", query, &list); err != nil {
		return nil, err
	}
	return contract.ListBacktests200JSONResponse(list), nil
}

func (s *api) CreateBacktest(ctx context.Context, req contract.CreateBacktestRequestObject) (contract.CreateBacktestResponseObject, error) {
	if req.Body == nil {
		return nil, apiError{http.StatusBadRequest, "invalid_request"}
	}
	if err := checkBacktest(*req.Body); err != nil {
		return nil, err
	}
	client, err := s.bots()
	if err != nil {
		return nil, err
	}
	id := newRequestID()
	var backtest contract.Backtest
	if err := client.Put(ctx, controller.BacktestPath(currentSession(ctx).AccountID, id), req.Body, &backtest); err != nil {
		err = s.backtestError(ctx, err, "CreateBacktest")
		s.record(ctx, "CreateBacktest", id, err.Error())
		return nil, err
	}
	s.record(ctx, "CreateBacktest", id, "succeeded")
	return contract.CreateBacktest201JSONResponse(backtest), nil
}

// checkBacktest applies the rules of a bot, so that settings that pass here can also become one.
func checkBacktest(in contract.BacktestSettings) error {
	if err := checkCapital(in.CapitalUsd); err != nil {
		return err
	}
	kind, err := in.Strategy.Discriminator()
	if err != nil {
		return apiError{http.StatusBadRequest, "invalid_request"}
	}
	if kind == string(contract.EmaAtrPullback) {
		strategy, err := in.Strategy.AsEmaAtrStrategy()
		if err != nil {
			return apiError{http.StatusBadRequest, "invalid_request"}
		}
		if _, err := emaAtrStrategy(strategy); err != nil {
			return err
		}
	}
	if _, err := botRisk(in.Risk); err != nil {
		return err
	}
	if in.To.Before(in.From.Time) {
		return apiError{http.StatusBadRequest, "invalid_period"}
	}
	return nil
}

func (s *api) GetBacktest(ctx context.Context, req contract.GetBacktestRequestObject) (contract.GetBacktestResponseObject, error) {
	var backtest contract.Backtest
	if err := s.readBacktests(ctx, "GetBacktest", nil, &backtest, req.BacktestId); err != nil {
		return nil, err
	}
	return contract.GetBacktest200JSONResponse(backtest), nil
}

func (s *api) CancelBacktest(ctx context.Context, req contract.CancelBacktestRequestObject) (contract.CancelBacktestResponseObject, error) {
	client, err := s.bots()
	if err != nil {
		return nil, err
	}
	var backtest contract.Backtest
	target := controller.BacktestPath(currentSession(ctx).AccountID, req.BacktestId, "cancel")
	if err := client.Post(ctx, target, nil, &backtest); err != nil {
		err = s.backtestError(ctx, err, "CancelBacktest")
		s.record(ctx, "CancelBacktest", req.BacktestId, err.Error())
		return nil, err
	}
	s.record(ctx, "CancelBacktest", req.BacktestId, "succeeded")
	return contract.CancelBacktest200JSONResponse(backtest), nil
}

func (s *api) GetBacktestReport(ctx context.Context, req contract.GetBacktestReportRequestObject) (contract.GetBacktestReportResponseObject, error) {
	var report contract.BacktestReport
	if err := s.readBacktests(ctx, "GetBacktestReport", nil, &report, req.BacktestId, "report"); err != nil {
		return nil, err
	}
	return contract.GetBacktestReport200JSONResponse(report), nil
}

func (s *api) ListBacktestTrades(ctx context.Context, req contract.ListBacktestTradesRequestObject) (contract.ListBacktestTradesResponseObject, error) {
	query := limitQuery(req.Params.Limit)
	if req.Params.Before != nil {
		query.Set("before", strconv.Itoa(*req.Params.Before))
	}
	trades := contract.BotTradePage{Items: []contract.BotTrade{}}
	if err := s.readBacktests(ctx, "ListBacktestTrades", query, &trades, req.BacktestId, "trades"); err != nil {
		return nil, err
	}
	return contract.ListBacktestTrades200JSONResponse(trades), nil
}

func limitQuery(limit *int) url.Values {
	size := defaultPageSize
	if limit != nil {
		size = *limit
	}
	return url.Values{"limit": {strconv.Itoa(size)}}
}
