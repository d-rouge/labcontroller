package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/d-rouge/labcontroller/internal/store"
	"golang.org/x/crypto/argon2"
)

const (
	passwordVersion = 1
	saltSize        = 16
	passwordKeySize = 32
	maxPasswordSize = 128
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{2,63}$`)

func CreateAccount(ctx context.Context, repository *store.Store, username string, role store.Role, password []byte) (store.Account, error) {
	if role != store.RoleAdmin && role != store.RoleUser {
		return store.Account{}, errors.New("role must be admin or user")
	}
	account, err := prepareAccount(username, password)
	if err != nil {
		return store.Account{}, err
	}
	return repository.CreateAccount(ctx, account.Username, role, account.Password)
}

func prepareAccount(username string, password []byte) (store.Account, error) {
	if !usernamePattern.MatchString(username) {
		return store.Account{}, errors.New("username must contain 3 to 64 ASCII letters, digits, dots, underscores or hyphens and begin with a letter or digit")
	}
	if !validPasswordInput(password) || utf8.RuneCount(password) < 15 {
		return store.Account{}, errors.New("password must contain 15 to 128 characters")
	}
	return store.Account{Username: strings.ToLower(username), Password: hashPassword(password)}, nil
}

func validPasswordInput(password []byte) bool {
	return len(password) != 0 && len(password) <= maxPasswordSize*utf8.UTFMax &&
		utf8.Valid(password) && utf8.RuneCount(password) <= maxPasswordSize
}

func hashPassword(password []byte) store.PasswordHash {
	salt := make([]byte, saltSize)
	_, _ = rand.Read(salt)
	return store.PasswordHash{Version: passwordVersion, Salt: salt, Key: passwordKey(password, salt)}
}

func validHash(hash store.PasswordHash) bool {
	return hash.Version == passwordVersion && len(hash.Salt) == saltSize && len(hash.Key) == passwordKeySize
}

func passwordKey(password, salt []byte) []byte {
	// Version 1 uses Argon2id with 19 MiB, two passes and one lane.
	return argon2.IDKey(password, salt, 2, 19*1024, 1, passwordKeySize)
}

func matchesPassword(password []byte, hash store.PasswordHash) bool {
	return subtle.ConstantTimeCompare(passwordKey(password, hash.Salt), hash.Key) == 1
}
