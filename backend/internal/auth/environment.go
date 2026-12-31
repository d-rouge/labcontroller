package auth

import (
	"github.com/d-rouge/labcontroller/internal/store"
)

type EnvironmentAccount struct {
	account store.Account
}

// NewEnvironmentAccount creates an in-memory account with a new identity on each startup.
// It has no role: records it owned would be unreachable after a restart.
func NewEnvironmentAccount(username string, password []byte) (*EnvironmentAccount, error) {
	account, err := prepareAccount(username, password)
	if err != nil {
		return nil, err
	}
	account.Active = true
	account.ID, err = store.NewAccountID()
	if err != nil {
		return nil, err
	}
	return &EnvironmentAccount{account: account}, nil
}
