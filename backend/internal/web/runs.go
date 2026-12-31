package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/d-rouge/labcontroller/internal/bots"
	"github.com/d-rouge/labcontroller/internal/contract"
	"github.com/d-rouge/labcontroller/internal/controller"
)

// The controller refreshes the last sign of activity every 5 seconds and restarts a bot after 30 without any.
const silenceLimit = 20 * time.Second

// refusals translates the codes of the controller. Any other code means that the panel cannot use it as configured.
var refusals = map[string]apiError{
	"not_found":                {http.StatusNotFound, "bot_never_started"},
	"trade_not_found":          {http.StatusNotFound, "trade_not_found"},
	"invalid_settings":         {http.StatusBadRequest, "bot_settings_refused"},
	"leverage_above_venue_max": {http.StatusBadRequest, "leverage_above_venue_max"},
	"stale_revision":           {http.StatusConflict, "stale_revision"},
	"bot_active":               {http.StatusConflict, "bot_active"},
	"bot_stopping":             {http.StatusConflict, "bot_stopping"},
	"bot_stopped":              {http.StatusConflict, "bot_stopped"},
	"ledger_conflict":          {http.StatusConflict, "ledger_conflict"},
	"connection_limit":         {http.StatusConflict, "connection_limit"},
	"invalid_request":          {http.StatusBadRequest, "invalid_request"},
	"invalid_name":             {http.StatusBadRequest, "invalid_request"},
	"invalid_address":          {http.StatusBadRequest, "invalid_address"},
	"invalid_key":              {http.StatusBadRequest, "invalid_key"},
	"account_key_refused":      {http.StatusBadRequest, "account_key_refused"},
	"key_not_authorized":       {http.StatusBadRequest, "key_not_authorized"},
	"mainnet_disabled":         {http.StatusForbidden, "mainnet_disabled"},
	"account_not_found":        {http.StatusNotFound, "account_not_found"},
	"key_not_found":            {http.StatusNotFound, "key_not_found"},
	"exchange_disabled":        {http.StatusConflict, "exchange_disabled"},
	"account_exists":           {http.StatusConflict, "account_exists"},
	"key_exists":               {http.StatusConflict, "key_exists"},
	"account_in_use":           {http.StatusConflict, "account_in_use"},
	"key_in_use":               {http.StatusConflict, "key_in_use"},
	"market_in_use":            {http.StatusConflict, "market_in_use"},
	"limit_reached":            {http.StatusConflict, "limit_reached"},
	"ledger_unreadable":        {http.StatusBadGateway, "ledger_unreadable"},
	"venue_unavailable":        {http.StatusBadGateway, "venue_unavailable"},
}

// controllerError translates a failed call. Without a usable answer the state of the bot is unknown.
func (s *api) controllerError(ctx context.Context, err error, action string) error {
	var refusal controller.Refusal
	if errors.As(err, &refusal) {
		if failure, known := refusals[refusal.Code]; known {
			return failure
		}
	}
	// The cause holds the address and the status or code, never the token or a response body.
	s.logger.Error("bot controller call failed", "action", action, "cause", err.Error(), "requestId", requestID(ctx))
	return apiError{http.StatusServiceUnavailable, "controller_unavailable"}
}

func (s *api) bots() (*controller.Client, error) {
	if s.controller == nil {
		return nil, apiError{http.StatusServiceUnavailable, "controller_not_configured"}
	}
	return s.controller, nil
}

// ownedBot reads the bot for the owner in the session before anything about it is asked of the controller.
func (s *api) ownedBot(ctx context.Context, action, botID string) (bots.Bot, *controller.Client, error) {
	bot, err := s.store.Bot(ctx, currentSession(ctx).AccountID, botID)
	if err != nil {
		return bots.Bot{}, nil, s.storeError(ctx, err, action, botID, botNotFound)
	}
	client, err := s.bots()
	return bot, client, err
}

// readBot fills out with the part of the controller's data about an owned bot that segments name.
func (s *api) readBot(ctx context.Context, action, botID string, query url.Values, out any, segments ...string) error {
	bot, client, err := s.ownedBot(ctx, action, botID)
	if err != nil {
		return err
	}
	target := controller.BotPath(bot.OwnerID, append([]string{bot.ID}, segments...)...)
	if len(query) != 0 {
		target += "?" + query.Encode()
	}
	if err := client.Get(ctx, target, out); err != nil {
		return s.controllerError(ctx, err, action)
	}
	return nil
}

// command sends a command for an owned bot and records its outcome. body is nil for commands without one.
func (s *api) command(ctx context.Context, action, name string, bot bots.Bot, client *controller.Client, body any) (contract.BotRun, error) {
	var run contract.BotRun
	if err := client.Post(ctx, controller.BotPath(bot.OwnerID, bot.ID, name), body, &run); err != nil {
		err = s.controllerError(ctx, err, action)
		// A bot that was never started has nothing to stop, pause or resume.
		if err == refusals["not_found"] {
			err = refusals["bot_stopped"]
		}
		s.record(ctx, action, bot.ID, err.Error())
		return run, err
	}
	s.record(ctx, action, bot.ID, "succeeded")
	return withResponding(run), nil
}

func withResponding(run contract.BotRun) contract.BotRun {
	active := run.State == contract.BotRunStateRunning || run.State == contract.BotRunStatePaused
	run.Responding = !active || (run.LastSeenAt != nil && time.Since(*run.LastSeenAt) < silenceLimit)
	return run
}

func (s *api) ListBotRuns(ctx context.Context, _ contract.ListBotRunsRequestObject) (contract.ListBotRunsResponseObject, error) {
	client, err := s.bots()
	if err != nil {
		return nil, err
	}
	list := contract.BotRunList{Items: []contract.BotRun{}}
	if err := client.Get(ctx, controller.BotPath(currentSession(ctx).AccountID), &list); err != nil {
		return nil, s.controllerError(ctx, err, "ListBotRuns")
	}
	for i, run := range list.Items {
		list.Items[i] = withResponding(run)
	}
	return contract.ListBotRuns200JSONResponse(list), nil
}

func (s *api) GetBotRun(ctx context.Context, req contract.GetBotRunRequestObject) (contract.GetBotRunResponseObject, error) {
	var run contract.BotRun
	err := s.readBot(ctx, "GetBotRun", req.BotId, nil, &run)
	if err == refusals["not_found"] {
		return contract.GetBotRun200JSONResponse{
			BotId: req.BotId, State: contract.BotRunStateNeverStarted, Desired: contract.BotRunDesiredStopped, Responding: true,
		}, nil
	}
	if err != nil {
		return nil, err
	}
	return contract.GetBotRun200JSONResponse(withResponding(run)), nil
}

func (s *api) StartBot(ctx context.Context, req contract.StartBotRequestObject) (contract.StartBotResponseObject, error) {
	if req.Body == nil {
		return nil, apiError{http.StatusBadRequest, "invalid_request"}
	}
	bot, client, err := s.ownedBot(ctx, "StartBot", req.BotId)
	if err != nil {
		return nil, err
	}
	if bot.Revision != int64(req.Body.Revision) {
		s.record(ctx, "StartBot", bot.ID, "revision_conflict")
		return nil, apiError{http.StatusConflict, "revision_conflict"}
	}
	run, err := s.command(ctx, "StartBot", "start", bot, client, struct {
		Revision int64                `json:"revision"`
		Settings contract.BotSettings `json:"settings"`
	}{bot.Revision, botResponse(bot).Settings})
	if err != nil {
		return nil, err
	}
	return contract.StartBot200JSONResponse(run), nil
}

func (s *api) PauseBot(ctx context.Context, req contract.PauseBotRequestObject) (contract.PauseBotResponseObject, error) {
	run, err := s.simpleCommand(ctx, "PauseBot", "pause", req.BotId)
	if err != nil {
		return nil, err
	}
	return contract.PauseBot200JSONResponse(run), nil
}

func (s *api) ResumeBot(ctx context.Context, req contract.ResumeBotRequestObject) (contract.ResumeBotResponseObject, error) {
	run, err := s.simpleCommand(ctx, "ResumeBot", "resume", req.BotId)
	if err != nil {
		return nil, err
	}
	return contract.ResumeBot200JSONResponse(run), nil
}

func (s *api) StopBot(ctx context.Context, req contract.StopBotRequestObject) (contract.StopBotResponseObject, error) {
	run, err := s.simpleCommand(ctx, "StopBot", "stop", req.BotId)
	if err != nil {
		return nil, err
	}
	return contract.StopBot200JSONResponse(run), nil
}

func (s *api) simpleCommand(ctx context.Context, action, name, botID string) (contract.BotRun, error) {
	bot, client, err := s.ownedBot(ctx, action, botID)
	if err != nil {
		return contract.BotRun{}, err
	}
	return s.command(ctx, action, name, bot, client, nil)
}

func (s *api) GetBotResults(ctx context.Context, req contract.GetBotResultsRequestObject) (contract.GetBotResultsResponseObject, error) {
	var results contract.BotResults
	if err := s.readBot(ctx, "GetBotResults", req.BotId, nil, &results, "results"); err != nil {
		return nil, err
	}
	return contract.GetBotResults200JSONResponse(results), nil
}

func (s *api) GetBotAudit(ctx context.Context, req contract.GetBotAuditRequestObject) (contract.GetBotAuditResponseObject, error) {
	var audit contract.BotAudit
	if err := s.readBot(ctx, "GetBotAudit", req.BotId, nil, &audit, "audit"); err != nil {
		return nil, err
	}
	return contract.GetBotAudit200JSONResponse(audit), nil
}

func (s *api) ListBotTrades(ctx context.Context, req contract.ListBotTradesRequestObject) (contract.ListBotTradesResponseObject, error) {
	size := defaultPageSize
	if req.Params.Limit != nil {
		size = *req.Params.Limit
	}
	query := url.Values{"limit": {strconv.Itoa(size)}}
	if req.Params.Before != nil {
		query.Set("before", strconv.Itoa(*req.Params.Before))
	}
	trades := contract.BotTradePage{Items: []contract.BotTrade{}}
	if err := s.readBot(ctx, "ListBotTrades", req.BotId, query, &trades, "trades"); err != nil {
		return nil, err
	}
	return contract.ListBotTrades200JSONResponse(trades), nil
}

func (s *api) GetBotTrade(ctx context.Context, req contract.GetBotTradeRequestObject) (contract.GetBotTradeResponseObject, error) {
	var trade contract.BotTrade
	if err := s.readBot(ctx, "GetBotTrade", req.BotId, nil, &trade, "trades", req.TradeId); err != nil {
		return nil, err
	}
	return contract.GetBotTrade200JSONResponse(trade), nil
}

func (s *api) ListMarkets(ctx context.Context, req contract.ListMarketsRequestObject) (contract.ListMarketsResponseObject, error) {
	client, err := s.bots()
	if err != nil {
		return nil, err
	}
	mode := contract.BotModePaper
	if req.Params.Mode != nil {
		mode = *req.Params.Mode
	}
	markets := contract.MarketList{Items: []contract.Market{}}
	if err := client.Get(ctx, "/markets?"+url.Values{"mode": {string(mode)}}.Encode(), &markets); err != nil {
		return nil, s.controllerError(ctx, err, "ListMarkets")
	}
	return contract.ListMarkets200JSONResponse(markets), nil
}
