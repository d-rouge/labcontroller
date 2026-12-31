package web

import (
	"context"
	"net/http"
	"strings"

	"github.com/d-rouge/labcontroller/internal/bots"
	"github.com/d-rouge/labcontroller/internal/contract"
)

const botNotFound = "bot_not_found"

func (s *api) ListBots(ctx context.Context, req contract.ListBotsRequestObject) (contract.ListBotsResponseObject, error) {
	after, fetch := pageRequest(req.Params.After, req.Params.Limit)
	rows, err := s.store.ListBots(ctx, currentSession(ctx).AccountID, after, fetch)
	if err != nil {
		return nil, s.storeError(ctx, err, "ListBots", "", botNotFound)
	}
	items, next := page(rows, fetch, botResponse, func(b bots.Bot) string { return b.ID })
	return contract.ListBots200JSONResponse{Items: items, Next: next}, nil
}

func (s *api) CreateBot(ctx context.Context, req contract.CreateBotRequestObject) (contract.CreateBotResponseObject, error) {
	if req.Body == nil {
		return nil, apiError{http.StatusBadRequest, "invalid_request"}
	}
	settings, err := botSettings(*req.Body)
	if err != nil {
		return nil, err
	}
	bot, err := s.store.CreateBot(ctx, currentSession(ctx).AccountID, settings)
	if err != nil {
		return nil, s.storeError(ctx, err, "CreateBot", "", botNotFound)
	}
	s.record(ctx, "CreateBot", bot.ID, "succeeded")
	return contract.CreateBot201JSONResponse(botResponse(bot)), nil
}

func (s *api) GetBot(ctx context.Context, req contract.GetBotRequestObject) (contract.GetBotResponseObject, error) {
	bot, err := s.store.Bot(ctx, currentSession(ctx).AccountID, req.BotId)
	if err != nil {
		return nil, s.storeError(ctx, err, "GetBot", req.BotId, botNotFound)
	}
	return contract.GetBot200JSONResponse(botResponse(bot)), nil
}

func (s *api) UpdateBot(ctx context.Context, req contract.UpdateBotRequestObject) (contract.UpdateBotResponseObject, error) {
	if req.Body == nil {
		return nil, apiError{http.StatusBadRequest, "invalid_request"}
	}
	settings, err := botSettings(req.Body.Settings)
	if err != nil {
		return nil, err
	}
	bot, err := s.store.UpdateBot(ctx, currentSession(ctx).AccountID, req.BotId, int64(req.Body.Revision), settings)
	if err != nil {
		return nil, s.storeError(ctx, err, "UpdateBot", req.BotId, botNotFound)
	}
	s.record(ctx, "UpdateBot", bot.ID, "succeeded")
	return contract.UpdateBot200JSONResponse(botResponse(bot)), nil
}

func botSettings(in contract.BotSettings) (bots.Settings, error) {
	if err := checkCapital(in.CapitalUsd); err != nil {
		return bots.Settings{}, err
	}
	strategy, err := emaAtrStrategy(in.Strategy)
	if err != nil {
		return bots.Settings{}, err
	}
	risk, err := botRisk(in.Risk)
	if err != nil {
		return bots.Settings{}, err
	}
	settings := bots.Settings{
		Name: in.Name, Mode: string(in.Mode), Market: in.Market, CapitalUSD: in.CapitalUsd, Strategy: strategy, Risk: risk,
	}
	if in.Exchange != nil {
		settings.Exchange = &bots.Exchange{AccountID: in.Exchange.AccountId, KeyID: in.Exchange.KeyId}
	}
	if err := settings.Validate(); err != nil {
		return bots.Settings{}, apiError{http.StatusBadRequest, "invalid_exchange"}
	}
	return settings, nil
}

func checkCapital(amount string) error {
	// The contract fixes the decimal format, so an amount without a nonzero digit is zero.
	if !strings.ContainsAny(amount, "123456789") {
		return apiError{http.StatusBadRequest, "invalid_capital"}
	}
	return nil
}

func emaAtrStrategy(in contract.EmaAtrStrategy) (bots.Strategy, error) {
	strategy := bots.Strategy{
		Kind:           string(in.Kind),
		EntryTimeframe: string(in.EntryTimeframe), TrendTimeframe: string(in.TrendTimeframe),
		FastPeriod: in.FastPeriod, SlowPeriod: in.SlowPeriod,
		SignalPeriod: in.SignalPeriod, ATRPeriod: in.AtrPeriod,
		StopATRMultiple: in.StopAtrMultiple, TakeProfitR: in.TakeProfitR,
	}
	if err := strategy.Validate(); err != nil {
		return bots.Strategy{}, apiError{http.StatusBadRequest, "invalid_strategy"}
	}
	return strategy, nil
}

func botRisk(in contract.BotRisk) (bots.Risk, error) {
	risk := bots.Risk{
		RiskPerTrade: in.RiskPerTrade, MaxDailyLoss: in.MaxDailyLoss, MaxDrawdown: in.MaxDrawdown,
		MaxDailyTrades: in.MaxDailyTrades, Leverage: in.Leverage,
	}
	if err := risk.Validate(); err != nil {
		return bots.Risk{}, apiError{http.StatusBadRequest, "invalid_risk"}
	}
	return risk, nil
}

func botResponse(b bots.Bot) contract.Bot {
	strategy, risk := b.Settings.Strategy, b.Settings.Risk
	var exchange *contract.BotExchange
	if b.Settings.Exchange != nil {
		exchange = &contract.BotExchange{AccountId: b.Settings.Exchange.AccountID, KeyId: b.Settings.Exchange.KeyID}
	}
	return contract.Bot{
		Id: b.ID, Revision: int(b.Revision), CreatedAt: b.CreatedAt.UTC(), UpdatedAt: b.UpdatedAt.UTC(),
		Settings: contract.BotSettings{
			Name: b.Settings.Name, Mode: contract.BotMode(b.Settings.Mode), Market: b.Settings.Market,
			CapitalUsd: b.Settings.CapitalUSD, Exchange: exchange,
			Strategy: contract.EmaAtrStrategy{
				Kind:           contract.EmaAtrStrategyKind(strategy.Kind),
				EntryTimeframe: contract.Timeframe(strategy.EntryTimeframe), TrendTimeframe: contract.Timeframe(strategy.TrendTimeframe),
				FastPeriod: strategy.FastPeriod, SlowPeriod: strategy.SlowPeriod,
				SignalPeriod: strategy.SignalPeriod, AtrPeriod: strategy.ATRPeriod,
				StopAtrMultiple: strategy.StopATRMultiple, TakeProfitR: strategy.TakeProfitR,
			},
			Risk: contract.BotRisk{
				RiskPerTrade: risk.RiskPerTrade, MaxDailyLoss: risk.MaxDailyLoss, MaxDrawdown: risk.MaxDrawdown,
				MaxDailyTrades: risk.MaxDailyTrades, Leverage: risk.Leverage,
			},
		},
	}
}
