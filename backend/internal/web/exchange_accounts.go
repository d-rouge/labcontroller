package web

import (
	"context"
	"net/http"

	"github.com/d-rouge/labcontroller/internal/contract"
	"github.com/d-rouge/labcontroller/internal/controller"
)

// The bot controller keeps the exchange accounts and their keys. The panel passes them on for the owner in the session,
// and neither stores nor logs them.

func (s *api) ListExchangeAccounts(ctx context.Context, _ contract.ListExchangeAccountsRequestObject) (contract.ListExchangeAccountsResponseObject, error) {
	client, err := s.bots()
	if err != nil {
		return nil, err
	}
	list := contract.ExchangeAccountList{Items: []contract.ExchangeAccount{}}
	if err := client.Get(ctx, controller.AccountPath(currentSession(ctx).AccountID), &list); err != nil {
		return nil, s.controllerError(ctx, err, "ListExchangeAccounts")
	}
	return contract.ListExchangeAccounts200JSONResponse(list), nil
}

func (s *api) CreateExchangeAccount(ctx context.Context, req contract.CreateExchangeAccountRequestObject) (contract.CreateExchangeAccountResponseObject, error) {
	if req.Body == nil {
		return nil, apiError{http.StatusBadRequest, "invalid_request"}
	}
	var account contract.ExchangeAccount
	if err := s.changeAccounts(ctx, "CreateExchangeAccount", "", func(client *controller.Client, owner string) error {
		return client.Post(ctx, controller.AccountPath(owner), req.Body, &account)
	}); err != nil {
		return nil, err
	}
	return contract.CreateExchangeAccount201JSONResponse(account), nil
}

func (s *api) DeleteExchangeAccount(ctx context.Context, req contract.DeleteExchangeAccountRequestObject) (contract.DeleteExchangeAccountResponseObject, error) {
	if err := s.changeAccounts(ctx, "DeleteExchangeAccount", req.ExchangeAccountId, func(client *controller.Client, owner string) error {
		return client.Delete(ctx, controller.AccountPath(owner, req.ExchangeAccountId))
	}); err != nil {
		return nil, err
	}
	return contract.DeleteExchangeAccount204Response{}, nil
}

func (s *api) AddExchangeKey(ctx context.Context, req contract.AddExchangeKeyRequestObject) (contract.AddExchangeKeyResponseObject, error) {
	if req.Body == nil {
		return nil, apiError{http.StatusBadRequest, "invalid_request"}
	}
	var key contract.ExchangeKey
	if err := s.changeAccounts(ctx, "AddExchangeKey", req.ExchangeAccountId, func(client *controller.Client, owner string) error {
		return client.Post(ctx, controller.AccountPath(owner, req.ExchangeAccountId, "keys"), req.Body, &key)
	}); err != nil {
		return nil, err
	}
	return contract.AddExchangeKey201JSONResponse(key), nil
}

func (s *api) DeleteExchangeKey(ctx context.Context, req contract.DeleteExchangeKeyRequestObject) (contract.DeleteExchangeKeyResponseObject, error) {
	if err := s.changeAccounts(ctx, "DeleteExchangeKey", req.ExchangeKeyId, func(client *controller.Client, owner string) error {
		return client.Delete(ctx, controller.AccountPath(owner, req.ExchangeAccountId, "keys", req.ExchangeKeyId))
	}); err != nil {
		return nil, err
	}
	return contract.DeleteExchangeKey204Response{}, nil
}

// changeAccounts sends a change for the owner in the session and records its outcome.
func (s *api) changeAccounts(ctx context.Context, action, target string, change func(client *controller.Client, owner string) error) error {
	client, err := s.bots()
	if err != nil {
		return err
	}
	if err := change(client, currentSession(ctx).AccountID); err != nil {
		err = s.controllerError(ctx, err, action)
		s.record(ctx, action, target, err.Error())
		return err
	}
	s.record(ctx, action, target, "succeeded")
	return nil
}
