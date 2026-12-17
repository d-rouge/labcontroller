package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/d-rouge/labcontroller/internal/store"
	"go.mongodb.org/mongo-driver/v2/bson"
)

var (
	ErrInvalidLogin = errors.New("invalid login")
	ErrNoSession    = errors.New("invalid session")
	ErrLoginBusy    = errors.New("login capacity exceeded")
)

type Service struct {
	store          *store.Store
	environment    *EnvironmentAccount
	idle, absolute time.Duration
	dummy          store.PasswordHash
	hashSlots      chan struct{}
}

func NewService(repository *store.Store, idle, absolute time.Duration, environment *EnvironmentAccount) (*Service, error) {
	if repository == nil || idle < time.Second || idle > absolute || absolute > 24*time.Hour ||
		idle%time.Second != 0 || absolute%time.Second != 0 {
		return nil, errors.New("invalid session service configuration")
	}
	return &Service{
		store: repository, idle: idle, absolute: absolute, environment: environment,
		dummy: hashPassword([]byte(rand.Text())), hashSlots: make(chan struct{}, 2),
	}, nil
}

type Session struct {
	Scope     string
	Subject   string
	ExpiresAt time.Time
}

func (s *Service) Login(ctx context.Context, username, password, previousSession string) (string, string, error) {
	secret := []byte(password)
	defer clear(secret)
	if !usernamePattern.MatchString(username) || !validPasswordInput(secret) {
		return "", "", ErrInvalidLogin
	}
	select {
	case s.hashSlots <- struct{}{}:
		defer func() { <-s.hashSlots }()
	default:
		return "", "", ErrLoginBusy
	}

	account, err := s.accountByUsername(ctx, strings.ToLower(username))
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return "", "", fmt.Errorf("find local account: %w", err)
	}
	hash := s.dummy
	known := err == nil && !account.ID.IsZero() && validHash(account.Password)
	if known {
		hash = account.Password
	}
	matches := matchesPassword(secret, hash)
	if err := ctx.Err(); err != nil {
		return "", "", err
	}
	if !matches || !known {
		return "", "", ErrInvalidLogin
	}

	id, idDigest := randomID()
	scope, _ := randomID()
	now := time.Now().UTC()
	err = s.store.RotateSession(ctx, digest(previousSession), store.Session{
		Digest: idDigest, AccountID: account.ID, Scope: scope,
		IdleExpiresAt: now.Add(s.idle), AbsoluteExpiresAt: now.Add(s.absolute),
	})
	if err != nil {
		return "", account.Username, fmt.Errorf("establish session: %w", err)
	}
	return id, account.Username, nil
}

func (s *Service) Session(ctx context.Context, id string) (Session, error) {
	idDigest := digest(id)
	if idDigest == nil {
		return Session{}, ErrNoSession
	}
	row, err := s.store.TouchSession(ctx, idDigest, s.idle)
	if errors.Is(err, store.ErrNotFound) {
		return Session{}, ErrNoSession
	}
	if err != nil {
		return Session{}, fmt.Errorf("check session: %w", err)
	}
	username, err := s.accountUsername(ctx, row.AccountID)
	if errors.Is(err, store.ErrNotFound) || (err == nil && username == "") {
		if err := s.store.DeleteSession(ctx, idDigest); err != nil {
			return Session{}, fmt.Errorf("remove revoked session: %w", err)
		}
		return Session{}, ErrNoSession
	}
	if err != nil {
		return Session{}, fmt.Errorf("verify session account: %w", err)
	}
	return Session{Scope: row.Scope, Subject: username, ExpiresAt: row.IdleExpiresAt.UTC()}, nil
}

func (s *Service) accountByUsername(ctx context.Context, username string) (store.Account, error) {
	if s.environment == nil {
		return s.store.AccountByUsername(ctx, username)
	}
	if s.environment.account.Username != username {
		return store.Account{}, store.ErrNotFound
	}
	return s.environment.account, nil
}

func (s *Service) accountUsername(ctx context.Context, id bson.ObjectID) (string, error) {
	if s.environment == nil {
		return s.store.AccountUsername(ctx, id)
	}
	if s.environment.account.ID != id {
		return "", store.ErrNotFound
	}
	return s.environment.account.Username, nil
}

func (s *Service) Revoke(ctx context.Context, id string) error {
	idDigest := digest(id)
	if idDigest == nil {
		return ErrNoSession
	}
	if err := s.store.DeleteSession(ctx, idDigest); err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	return nil
}

func (s *Service) CookieLifetime() time.Duration {
	return s.absolute
}

func randomID() (string, []byte) {
	var bytes [32]byte
	// crypto/rand.Read fills the buffer or terminates the process.
	_, _ = rand.Read(bytes[:])
	id := base64.RawURLEncoding.EncodeToString(bytes[:])
	return id, digest(id)
}

func digest(value string) []byte {
	if len(value) != 43 {
		return nil
	}
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(value)
	if err != nil || len(decoded) != 32 {
		return nil
	}
	sum := sha256.Sum256(decoded)
	return sum[:]
}
