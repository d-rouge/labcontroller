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
)

var (
	ErrInvalidLogin = errors.New("invalid login")
	ErrNoSession    = errors.New("invalid session")
	ErrBusy         = errors.New("password hashing capacity exceeded")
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
	AccountID string
	Subject   string
	Role      store.Role
	ExpiresAt time.Time
}

// Permission is an action on a kind of resource. Access to a specific bot or note also requires owning it.
type Permission int

const (
	ManageBots Permission = iota + 1
	ManageAccounts
	ManageJournal
	ViewPortfolio
	// UseAssistant does not extend what an account can read: each read needs its own permission.
	UseAssistant
)

// Can denies unknown roles and permissions.
func (s Session) Can(permission Permission) bool {
	switch permission {
	case ManageBots, ManageJournal, ViewPortfolio, UseAssistant:
		return s.Role == store.RoleUser || s.Role == store.RoleAdmin
	case ManageAccounts:
		return s.Role == store.RoleAdmin
	default:
		return false
	}
}

func (s *Service) Login(ctx context.Context, username, password, previousSession string) (string, string, error) {
	secret := []byte(password)
	defer clear(secret)
	if !usernamePattern.MatchString(username) || !validPasswordInput(secret) {
		return "", "", ErrInvalidLogin
	}
	if !s.acquireHash() {
		return "", "", ErrBusy
	}
	defer s.releaseHash()

	account, err := s.accountByUsername(ctx, strings.ToLower(username))
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return "", "", fmt.Errorf("find local account: %w", err)
	}
	hash := s.dummy
	known := err == nil && account.Active && account.ID != "" && validHash(account.Password)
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
	rotate := s.store.RotateActiveSession
	if s.environment != nil {
		rotate = s.store.RotateSession
	}
	err = rotate(ctx, digest(previousSession), store.Session{
		Digest: idDigest, AccountID: account.ID, Scope: scope,
		IdleExpiresAt: now.Add(s.idle), AbsoluteExpiresAt: now.Add(s.absolute),
	})
	if errors.Is(err, store.ErrNotFound) {
		return "", "", ErrInvalidLogin
	}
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
	account, err := s.accountByID(ctx, row.AccountID)
	if errors.Is(err, store.ErrNotFound) || (err == nil && !account.Active) {
		if err := s.store.DeleteSession(ctx, idDigest); err != nil {
			return Session{}, fmt.Errorf("remove revoked session: %w", err)
		}
		return Session{}, ErrNoSession
	}
	if err != nil {
		return Session{}, fmt.Errorf("verify session account: %w", err)
	}
	return Session{
		Scope: row.Scope, AccountID: account.ID, Subject: account.Username, Role: account.Role,
		ExpiresAt: row.IdleExpiresAt.UTC(),
	}, nil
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

func (s *Service) accountByID(ctx context.Context, id string) (store.Account, error) {
	if s.environment == nil {
		return s.store.AccountByID(ctx, id)
	}
	if s.environment.account.ID != id {
		return store.Account{}, store.ErrNotFound
	}
	return s.environment.account, nil
}

// CreateAccount shares the hashing limit with Login.
func (s *Service) CreateAccount(ctx context.Context, username string, role store.Role, password string) (store.Account, error) {
	secret := []byte(password)
	defer clear(secret)
	if !s.acquireHash() {
		return store.Account{}, ErrBusy
	}
	defer s.releaseHash()
	return CreateAccount(ctx, s.store, username, role, secret)
}

func (s *Service) acquireHash() bool {
	select {
	case s.hashSlots <- struct{}{}:
		return true
	default:
		return false
	}
}

func (s *Service) releaseHash() { <-s.hashSlots }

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
