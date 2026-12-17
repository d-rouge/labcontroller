package auth

import (
	"github.com/d-rouge/labcontroller/internal/store"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type EnvironmentAccount struct {
	account store.Account
}

// NewEnvironmentAccount creates an in-memory account with a new identity on each startup.
func NewEnvironmentAccount(username string, password []byte) (*EnvironmentAccount, error) {
	account, err := prepareAccount(username, password)
	if err != nil {
		return nil, err
	}
	account.ID = bson.NewObjectID()
	return &EnvironmentAccount{account: account}, nil
}
