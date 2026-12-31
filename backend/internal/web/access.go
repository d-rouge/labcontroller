package web

import (
	"context"
	"errors"
	"net/http"

	"github.com/d-rouge/labcontroller/internal/auth"
	"github.com/d-rouge/labcontroller/internal/contract"
	"github.com/d-rouge/labcontroller/internal/store"
	"github.com/jackc/pgx/v5/pgconn"
)

// apiError is a rejection that the strict handler turns into a problem response.
type apiError struct {
	status int
	code   string
}

func (e apiError) Error() string { return e.code }

// sessionOnly lists the operations that need no permission beyond the checks in boundary.
var sessionOnly = map[string]bool{"Login": true, "GetSession": true, "Logout": true}

var permissions = map[string]auth.Permission{
	"ListBots":           auth.ManageBots,
	"CreateBot":          auth.ManageBots,
	"GetBot":             auth.ManageBots,
	"UpdateBot":          auth.ManageBots,
	"ListBotRuns":        auth.ManageBots,
	"GetBotRun":          auth.ManageBots,
	"StartBot":           auth.ManageBots,
	"PauseBot":           auth.ManageBots,
	"ResumeBot":          auth.ManageBots,
	"StopBot":            auth.ManageBots,
	"GetBotResults":      auth.ManageBots,
	"ListBotTrades":      auth.ManageBots,
	"GetBotTrade":        auth.ManageBots,
	"ListMarkets":        auth.ManageBots,
	"GetBotAudit":        auth.ManageBots,
	"ListBacktests":      auth.ManageBots,
	"CreateBacktest":     auth.ManageBots,
	"GetBacktest":        auth.ManageBots,
	"CancelBacktest":     auth.ManageBots,
	"GetBacktestReport":  auth.ManageBots,
	"ListBacktestTrades": auth.ManageBots,
	"GetPortfolio":       auth.ViewPortfolio,
	"GetAnalysis":        auth.ViewPortfolio,
	"ListJournalEntries": auth.ManageJournal,
	"CreateJournalEntry": auth.ManageJournal,
	"GetJournalEntry":    auth.ManageJournal,
	"UpdateJournalEntry": auth.ManageJournal,
	"DeleteJournalEntry": auth.ManageJournal,
	"GetAssistant":       auth.UseAssistant,
	"AskAssistant":       auth.UseAssistant,
	"ListAccounts":       auth.ManageAccounts,
	"CreateAccount":      auth.ManageAccounts,
	"UpdateAccount":      auth.ManageAccounts,

	"ListExchangeAccounts":  auth.ManageBots,
	"CreateExchangeAccount": auth.ManageBots,
	"DeleteExchangeAccount": auth.ManageBots,
	"AddExchangeKey":        auth.ManageBots,
	"DeleteExchangeKey":     auth.ManageBots,

	"GetAssistantSettings":    auth.UseAssistant,
	"SaveAssistantSettings":   auth.UseAssistant,
	"DeleteAssistantSettings": auth.UseAssistant,
}

// authorize denies operations that are missing from both maps.
func (s *api) authorize(next contract.StrictHandlerFunc, operation string) contract.StrictHandlerFunc {
	return func(ctx context.Context, w http.ResponseWriter, r *http.Request, request any) (any, error) {
		if !sessionOnly[operation] && !currentSession(ctx).Can(permissions[operation]) {
			s.record(ctx, operation, "", "permission_denied")
			return nil, apiError{http.StatusForbidden, "permission_denied"}
		}
		return next(ctx, w, r, request)
	}
}

func currentSession(ctx context.Context) auth.Session {
	state, _ := ctx.Value(requestContextKey{}).(requestState)
	return state.session
}

// record logs a privileged action. The target is a resource ID, never request content.
func (s *api) record(ctx context.Context, action, target, result string) {
	session := currentSession(ctx)
	s.logger.Info("privileged action", "actor", session.Subject, "actorId", session.AccountID,
		"action", action, "target", target, "result", result, "requestId", requestID(ctx))
}

// storeError translates a storage error. notFound is the code for a missing resource.
func (s *api) storeError(ctx context.Context, err error, action, target, notFound string) error {
	failure := apiError{http.StatusServiceUnavailable, "service_unavailable"}
	switch {
	case errors.Is(err, store.ErrNotFound):
		failure = apiError{http.StatusNotFound, notFound}
	case errors.Is(err, store.ErrRevisionConflict):
		failure = apiError{http.StatusConflict, "revision_conflict"}
	case errors.Is(err, store.ErrAccountExists):
		failure = apiError{http.StatusConflict, "username_taken"}
	case errors.Is(err, auth.ErrBusy):
		failure = apiError{http.StatusTooManyRequests, "rate_limited"}
	default:
		s.logger.Error("storage operation failed", "action", action, "cause", storageCause(err), "requestId", requestID(ctx))
	}
	s.record(ctx, action, target, failure.code)
	return failure
}

// storageCause omits the PostgreSQL message, which can quote stored or submitted values.
func storageCause(err error) string {
	var pgerr *pgconn.PgError
	if errors.As(err, &pgerr) {
		return "SQLSTATE " + pgerr.Code
	}
	return err.Error()
}

const defaultPageSize = 50

// pageRequest returns the cursor and one more item than the page holds, to detect the next page.
func pageRequest(after *string, limit *int) (string, int) {
	size, cursor := defaultPageSize, ""
	if limit != nil {
		size = *limit
	}
	if after != nil {
		cursor = *after
	}
	return cursor, size + 1
}

// page converts the rows that fit and returns the ID of the last one when more follow.
func page[Row, Item any](rows []Row, fetched int, convert func(Row) Item, id func(Row) string) ([]Item, *string) {
	var next *string
	if len(rows) == fetched {
		rows = rows[:fetched-1]
		last := id(rows[len(rows)-1])
		next = &last
	}
	items := make([]Item, 0, len(rows))
	for _, row := range rows {
		items = append(items, convert(row))
	}
	return items, next
}
