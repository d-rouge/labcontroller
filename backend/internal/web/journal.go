package web

import (
	"context"
	"errors"
	"net/http"

	"github.com/d-rouge/labcontroller/internal/contract"
	"github.com/d-rouge/labcontroller/internal/journal"
	"github.com/d-rouge/labcontroller/internal/store"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

const entryNotFound = "journal_entry_not_found"

func (s *api) ListJournalEntries(ctx context.Context, req contract.ListJournalEntriesRequestObject) (contract.ListJournalEntriesResponseObject, error) {
	after, fetch := pageRequest(req.Params.After, req.Params.Limit)
	rows, err := s.store.ListJournalEntries(ctx, currentSession(ctx).AccountID, journalFilter(req.Params), after, fetch)
	if err != nil {
		return nil, s.storeError(ctx, err, "ListJournalEntries", "", entryNotFound)
	}
	items, next := page(rows, fetch, journalSummary, func(e journal.Summary) string { return e.ID })
	return contract.ListJournalEntries200JSONResponse{Items: items, Next: next}, nil
}

func (s *api) CreateJournalEntry(ctx context.Context, req contract.CreateJournalEntryRequestObject) (contract.CreateJournalEntryResponseObject, error) {
	if req.Body == nil {
		return nil, apiError{http.StatusBadRequest, "invalid_request"}
	}
	content, err := journalContent(*req.Body)
	if err != nil {
		return nil, err
	}
	entry, err := s.store.CreateJournalEntry(ctx, currentSession(ctx).AccountID, content)
	if err != nil {
		return nil, s.journalError(ctx, err, "CreateJournalEntry", "")
	}
	s.record(ctx, "CreateJournalEntry", entry.ID, "succeeded")
	return contract.CreateJournalEntry201JSONResponse(journalEntry(entry)), nil
}

func (s *api) GetJournalEntry(ctx context.Context, req contract.GetJournalEntryRequestObject) (contract.GetJournalEntryResponseObject, error) {
	entry, err := s.store.JournalEntry(ctx, currentSession(ctx).AccountID, req.EntryId)
	if err != nil {
		return nil, s.storeError(ctx, err, "GetJournalEntry", req.EntryId, entryNotFound)
	}
	return contract.GetJournalEntry200JSONResponse(journalEntry(entry)), nil
}

func (s *api) UpdateJournalEntry(ctx context.Context, req contract.UpdateJournalEntryRequestObject) (contract.UpdateJournalEntryResponseObject, error) {
	if req.Body == nil {
		return nil, apiError{http.StatusBadRequest, "invalid_request"}
	}
	content, err := journalContent(req.Body.Content)
	if err != nil {
		return nil, err
	}
	entry, err := s.store.UpdateJournalEntry(ctx, currentSession(ctx).AccountID, req.EntryId, int64(req.Body.Revision), content)
	if err != nil {
		return nil, s.journalError(ctx, err, "UpdateJournalEntry", req.EntryId)
	}
	s.record(ctx, "UpdateJournalEntry", entry.ID, "succeeded")
	return contract.UpdateJournalEntry200JSONResponse(journalEntry(entry)), nil
}

func (s *api) DeleteJournalEntry(ctx context.Context, req contract.DeleteJournalEntryRequestObject) (contract.DeleteJournalEntryResponseObject, error) {
	if err := s.store.DeleteJournalEntry(ctx, currentSession(ctx).AccountID, req.EntryId); err != nil {
		return nil, s.storeError(ctx, err, "DeleteJournalEntry", req.EntryId, entryNotFound)
	}
	s.record(ctx, "DeleteJournalEntry", req.EntryId, "succeeded")
	return contract.DeleteJournalEntry204Response{}, nil
}

func (s *api) journalError(ctx context.Context, err error, action, target string) error {
	if errors.Is(err, store.ErrBotNotOwned) {
		s.record(ctx, action, target, "invalid_bot")
		return apiError{http.StatusBadRequest, "invalid_bot"}
	}
	return s.storeError(ctx, err, action, target, entryNotFound)
}

func journalFilter(in contract.ListJournalEntriesParams) journal.Filter {
	var filter journal.Filter
	if in.Text != nil {
		filter.Text = *in.Text
	}
	if in.Tag != nil {
		filter.Tag = journal.NormalizeTag(*in.Tag)
	}
	if in.BotId != nil {
		filter.BotID = *in.BotId
	}
	if in.TradeId != nil {
		filter.TradeID = *in.TradeId
	}
	if in.From != nil {
		filter.From = &in.From.Time
	}
	if in.To != nil {
		filter.To = &in.To.Time
	}
	return filter
}

func journalContent(in contract.JournalContent) (journal.Content, error) {
	content := journal.Content{Day: in.Day.Time, Title: in.Title, Text: in.Text, Tags: in.Tags}
	if in.BotId != nil {
		content.BotID = *in.BotId
	}
	if in.TradeId != nil {
		content.TradeID = *in.TradeId
	}
	content, err := content.Normalize()
	if errors.Is(err, journal.ErrTradeWithoutBot) {
		return journal.Content{}, apiError{http.StatusBadRequest, "invalid_trade"}
	}
	if err != nil {
		return journal.Content{}, apiError{http.StatusBadRequest, "invalid_day"}
	}
	return content, nil
}

func journalEntry(e journal.Entry) contract.JournalEntry {
	return contract.JournalEntry{
		Id: e.ID, Revision: int(e.Revision), Day: openapi_types.Date{Time: e.Content.Day},
		Title: e.Content.Title, Text: e.Content.Text, Tags: e.Content.Tags, Bot: journalBot(e.Content.BotID, e.BotName),
		TradeId:   optional(e.Content.TradeID),
		CreatedAt: e.CreatedAt.UTC(), UpdatedAt: e.UpdatedAt.UTC(),
	}
}

func journalSummary(e journal.Summary) contract.JournalSummary {
	return contract.JournalSummary{
		Id: e.ID, Day: openapi_types.Date{Time: e.Day}, Title: e.Title, Excerpt: e.Excerpt, Tags: e.Tags,
		Bot: journalBot(e.BotID, e.BotName), TradeId: optional(e.TradeID),
	}
}

func journalBot(id, name string) *contract.JournalBot {
	if id == "" {
		return nil
	}
	return &contract.JournalBot{Id: id, Name: name}
}

func optional(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
