package web

import (
	"context"
	"net/http"

	"github.com/d-rouge/labcontroller/internal/contract"
	"github.com/d-rouge/labcontroller/internal/store"
)

const accountNotFound = "account_not_found"

func (s *api) ListAccounts(ctx context.Context, req contract.ListAccountsRequestObject) (contract.ListAccountsResponseObject, error) {
	after, fetch := pageRequest(req.Params.After, req.Params.Limit)
	rows, err := s.store.ListAccounts(ctx, after, fetch)
	if err != nil {
		return nil, s.storeError(ctx, err, "ListAccounts", "", accountNotFound)
	}
	items, next := page(rows, fetch, accountResponse, func(a store.Account) string { return a.ID })
	return contract.ListAccounts200JSONResponse{Items: items, Next: next}, nil
}

func (s *api) CreateAccount(ctx context.Context, req contract.CreateAccountRequestObject) (contract.CreateAccountResponseObject, error) {
	if req.Body == nil || req.Body.Password == nil {
		return nil, apiError{http.StatusBadRequest, "invalid_request"}
	}
	account, err := s.auth.CreateAccount(ctx, req.Body.Username, store.Role(req.Body.Role), *req.Body.Password)
	if err != nil {
		return nil, s.storeError(ctx, err, "CreateAccount", "", accountNotFound)
	}
	s.record(ctx, "CreateAccount", account.ID, "succeeded")
	return contract.CreateAccount201JSONResponse(accountResponse(account)), nil
}

func (s *api) UpdateAccount(ctx context.Context, req contract.UpdateAccountRequestObject) (contract.UpdateAccountResponseObject, error) {
	if req.Body == nil {
		return nil, apiError{http.StatusBadRequest, "invalid_request"}
	}
	action := "SuspendAccount"
	if req.Body.Active {
		action = "ReactivateAccount"
	}
	if !req.Body.Active && req.AccountId == currentSession(ctx).AccountID {
		s.record(ctx, action, req.AccountId, "cannot_suspend_self")
		return nil, apiError{http.StatusConflict, "cannot_suspend_self"}
	}
	account, err := s.store.SetAccountActive(ctx, req.AccountId, req.Body.Active)
	if err != nil {
		return nil, s.storeError(ctx, err, action, req.AccountId, accountNotFound)
	}
	s.record(ctx, action, account.ID, "succeeded")
	return contract.UpdateAccount200JSONResponse(accountResponse(account)), nil
}

func accountResponse(a store.Account) contract.Account {
	return contract.Account{Id: a.ID, Username: a.Username, Role: contract.Role(a.Role), Active: a.Active}
}
