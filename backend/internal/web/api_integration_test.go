//go:build integration

package web

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/d-rouge/labcontroller/internal/assistant"
	"github.com/d-rouge/labcontroller/internal/assistant/assistanttest"
	"github.com/d-rouge/labcontroller/internal/assistant/services"
	"github.com/d-rouge/labcontroller/internal/auth"
	"github.com/d-rouge/labcontroller/internal/contract"
	"github.com/d-rouge/labcontroller/internal/controller"
	"github.com/d-rouge/labcontroller/internal/controller/controllertest"
	"github.com/d-rouge/labcontroller/internal/store"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const testOrigin = "http://127.0.0.1:8080"
const fixturePassword = "integration-fixture-password"

type harness struct {
	handler    http.Handler
	db         *pgxpool.Pool
	repo       *store.Store
	controller *controllertest.Fake
	server     *httptest.Server
	helper     *assistanttest.Fake
	logs       *bytes.Buffer
}

func setup(t *testing.T) harness {
	t.Helper()
	uri := os.Getenv("TEST_POSTGRES_URI")
	if uri == "" {
		t.Fatal("TEST_POSTGRES_URI must point to a PostgreSQL test database")
	}
	ctx := t.Context()
	admin, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	if err = admin.Ping(ctx); err != nil {
		admin.Close()
		t.Fatal(err)
	}
	schema := "labtest_" + strings.ToLower(rand.Text())
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize()); err != nil {
		admin.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := admin.Exec(ctx, "DROP SCHEMA "+pgx.Identifier{schema}.Sanitize()+" CASCADE"); err != nil {
			t.Errorf("remove integration schema: %v", err)
		}
		admin.Close()
	})
	u, err := url.Parse(uri)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	repository, err := store.Connect(ctx, u.String(), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(repository.Close)
	db, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err := repository.CheckSchema(ctx); err == nil {
		t.Fatal("an empty database unexpectedly passed the authentication schema check")
	}
	for range 2 {
		if err := repository.Migrate(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if err := repository.CheckSchema(ctx); err != nil {
		t.Fatal(err)
	}

	for _, username := range []string{"operator", "analyst"} {
		if _, err := auth.CreateAccount(ctx, repository, username, store.RoleUser, []byte(fixturePassword)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := auth.CreateAccount(ctx, repository, "OPERATOR", store.RoleUser, []byte(fixturePassword)); !errors.Is(err, store.ErrAccountExists) {
		t.Fatalf("duplicate username: %v", err)
	}
	fake := controllertest.New()
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	client, err := controller.New(server.URL, controllertest.Token)
	if err != nil {
		t.Fatal(err)
	}
	helper := assistanttest.New()
	service := httptest.NewServer(helper)
	t.Cleanup(service.Close)
	logs := &bytes.Buffer{}
	return harness{
		handler: newHandler(t, repository, nil, client, newAssistant(t, service.URL), logs), logs: logs, db: db, repo: repository,
		controller: fake, server: server, helper: helper,
	}
}

func newAssistant(t *testing.T, address string) AssistantOptions {
	t.Helper()
	vault, err := assistant.NewVault(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	return AssistantOptions{Vault: vault, Limits: assistant.NewLimits(), Services: services.NewConnector(address)}
}

func newAuthHandler(t *testing.T, repository *store.Store, environment *auth.EnvironmentAccount, client *controller.Client) http.Handler {
	t.Helper()
	return newHandler(t, repository, environment, client, AssistantOptions{Limits: assistant.NewLimits(), Services: services.NewConnector("http://127.0.0.1:1")}, io.Discard)
}

func newHandler(t *testing.T, repository *store.Store, environment *auth.EnvironmentAccount, client *controller.Client, helper AssistantOptions, logs io.Writer) http.Handler {
	t.Helper()
	ctx := t.Context()
	service, err := auth.NewService(repository, time.Minute, time.Hour, environment)
	if err != nil {
		t.Fatal(err)
	}
	api, err := NewAPI(ctx, service, repository, client, helper, slog.New(slog.NewTextHandler(logs, nil)), testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := Site(api, "")
	if err != nil {
		t.Fatal(err)
	}
	return handler
}

func TestEnvironmentLogin(t *testing.T) {
	h := setup(t)
	databaseCookie := h.login(t, "operator")
	repository := h.repo
	configured, err := auth.NewEnvironmentAccount("EnvOperator", []byte(fixturePassword))
	if err != nil {
		t.Fatal(err)
	}
	h.handler = newAuthHandler(t, repository, configured, nil)
	assertProblem(t, h.credentials(t, "operator", fixturePassword), 401, "invalid_credentials")
	assertProblem(t, h.credentials(t, "envoperator", "incorrect"), 401, "invalid_credentials")
	assertProblem(t, h.call("GET", "/api/auth/session", "", databaseCookie), 401, "session_required")

	cookie := h.login(t, "ENVOPERATOR")
	h.session(t, cookie)
	var count int
	if err := h.db.QueryRow(t.Context(), `SELECT count(*) FROM lab_accounts WHERE username=$1`, "envoperator").Scan(&count); err != nil || count != 0 {
		t.Fatalf("environment account was persisted: count=%d, error=%v", count, err)
	}

	restarted, err := auth.NewEnvironmentAccount("EnvOperator", []byte(fixturePassword))
	if err != nil {
		t.Fatal(err)
	}
	h.handler = newAuthHandler(t, repository, restarted, nil)
	assertProblem(t, h.call("GET", "/api/auth/session", "", cookie), 401, "session_required")
	h.session(t, h.login(t, "envoperator"))
}

func (h harness) call(method, target, origin string, cookies ...*http.Cookie) *http.Response {
	req := httptest.NewRequest(method, target, nil)
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.handler.ServeHTTP(rec, req)
	return rec.Result()
}

func (h harness) postLogin(origin, mediaType, body string, cookies ...*http.Cookie) *http.Response {
	req := httptest.NewRequest(http.MethodPost, loginPath, strings.NewReader(body))
	req.ContentLength = -1
	req.Header.Set("Origin", origin)
	req.Header.Set("Content-Type", mediaType)
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	h.handler.ServeHTTP(rec, req)
	return rec.Result()
}

func (h harness) credentials(t *testing.T, username, password string, cookies ...*http.Cookie) *http.Response {
	t.Helper()
	payload, err := json.Marshal(contract.LoginCredentials{Username: username, Password: &password})
	if err != nil {
		t.Fatal(err)
	}
	return h.postLogin(testOrigin, "application/json", string(payload), cookies...)
}

func (h harness) login(t *testing.T, username string, cookies ...*http.Cookie) *http.Cookie {
	t.Helper()
	response := h.credentials(t, username, fixturePassword, cookies...)
	defer func() { _ = response.Body.Close() }()
	issued := response.Cookies()
	if response.StatusCode != 204 || len(issued) != 1 {
		t.Fatalf("expected login to set a session cookie, got %d", response.StatusCode)
	}
	if cookie := issued[0]; !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" ||
		response.Header.Get("Cache-Control") != "no-store" {
		t.Fatal("unsafe login response settings")
	}
	return issued[0]
}

func (h harness) session(t *testing.T, cookie *http.Cookie) contract.Session {
	t.Helper()
	response := h.call("GET", "/api/auth/session", "", cookie)
	defer func() { _ = response.Body.Close() }()
	var session contract.Session
	if response.StatusCode != 200 || json.NewDecoder(response.Body).Decode(&session) != nil ||
		session.Scope == "" || time.Until(session.ExpiresAt) <= 0 || response.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("invalid session response %d", response.StatusCode)
	}
	return session
}

func assertProblem(t *testing.T, response *http.Response, status int, code string) {
	t.Helper()
	defer func() { _ = response.Body.Close() }()
	var body contract.Problem
	if response.StatusCode != status || response.Header.Get("Content-Type") != "application/problem+json" ||
		json.NewDecoder(response.Body).Decode(&body) != nil || body.Code != code || body.Status != status ||
		body.RequestId == "" || body.RequestId != response.Header.Get("X-Request-ID") ||
		response.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("expected %d / %s, got %d / %+v", status, code, response.StatusCode, body)
	}
}

func TestDefaultDenyAndValidation(t *testing.T) {
	h := setup(t)
	assertProblem(t, h.call("GET", "/api/auth/session", ""), 401, "session_required")
	assertProblem(t, h.call("POST", "/api/auth/logout", testOrigin), 401, "session_required")
	assertProblem(t, h.call("GET", "/api/unknown", ""), 401, "session_required")
	assertProblem(t, h.call("GET", "/api/auth/login/callback", ""), 401, "session_required")
	assertProblem(t, h.call("GET", loginPath, ""), 401, "session_required")
	assertProblem(t, h.postLogin("null", "application/json", "{}"), 403, "untrusted_origin")
	assertProblem(t, h.postLogin(testOrigin, "text/plain", "{}"), 415, "unsupported_media_type")
	assertProblem(t, h.postLogin(testOrigin, "application/json", strings.Repeat("x", maxLoginBodySize+1)), 413, "body_too_large")
	for _, body := range []string{
		`{}`,
		`{"username":"a","password":"one"}`,
		`{"username":"operator","password":""}`,
		`{"username":"operator","password":42}`,
		`{"username":"operator","password":"one"} {}`,
		`{"username":"operator","password":"one","password":"two"}`,
		`{"username":"operator","password":"one","Password":"two"}`,
		`{"username":"operator","password":"one","role":"admin"}`,
	} {
		assertProblem(t, h.postLogin(testOrigin, "application/json", body), 400, "invalid_request")
	}
	cookie := h.login(t, "OPERATOR")
	assertProblem(t, h.call("GET", "/api/unknown", "", cookie), 404, "api_not_found")
	assertProblem(t, h.call("GET", "/api/auth/logout", "", cookie), 405, "method_not_allowed")
	assertProblem(t, h.call("POST", "/api/auth/logout", "https://cross-origin.example", cookie), 403, "untrusted_origin")
	h.session(t, cookie)
}

func TestInvalidCredentials(t *testing.T) {
	h := setup(t)
	incorrect, correct := "incorrect", fixturePassword
	for _, credentials := range []contract.LoginCredentials{
		{Username: "operator", Password: &incorrect},
		{Username: "outsider", Password: &correct},
	} {
		response := h.credentials(t, credentials.Username, *credentials.Password)
		if len(response.Cookies()) != 0 {
			t.Fatal("invalid credentials issued a session cookie")
		}
		assertProblem(t, response, 401, "invalid_credentials")
	}
}

func TestConcurrentLogoutRevokesSession(t *testing.T) {
	h := setup(t)
	cookie := h.login(t, "operator")
	var group sync.WaitGroup
	results := make(chan int, 2)
	for range 2 {
		group.Go(func() {
			response := h.call("POST", "/api/auth/logout", testOrigin, cookie)
			defer func() { _ = response.Body.Close() }()
			results <- response.StatusCode
		})
	}
	group.Wait()
	close(results)
	count := 0
	for status := range results {
		switch status {
		case http.StatusNoContent:
			count++
		case http.StatusUnauthorized:
		default:
			t.Fatalf("unexpected concurrent logout status %d", status)
		}
	}
	if count == 0 {
		t.Fatal("neither logout revoked the session")
	}
	assertProblem(t, h.call("GET", "/api/auth/session", "", cookie), 401, "session_required")
}

func TestSessionRotationRevocationAndExpiry(t *testing.T) {
	h := setup(t)
	operator := h.login(t, "operator")
	operatorScope := h.session(t, operator).Scope
	analyst := h.login(t, "analyst", operator)
	if analyst.Value == operator.Value || h.session(t, analyst).Scope == operatorScope {
		t.Fatal("session survived identity change")
	}
	assertProblem(t, h.call("GET", "/api/auth/session", "", operator), 401, "session_required")
	if _, err := h.db.Exec(t.Context(), `DELETE FROM lab_accounts WHERE username=$1`, "analyst"); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.CreateAccount(t.Context(), h.repo, "analyst", store.RoleUser, []byte(fixturePassword)); err != nil {
		t.Fatal(err)
	}
	// Re-enrollment before the next request must not revive the old session.
	assertProblem(t, h.call("GET", "/api/auth/session", "", analyst), 401, "session_required")

	cookie := h.login(t, "operator")
	sessions := h.db
	now := time.Now().UTC().Truncate(time.Millisecond)
	deadline := now.Add(30 * time.Second)
	if _, err := sessions.Exec(t.Context(), `UPDATE lab_sessions SET absolute_expires_at=$1`, deadline); err != nil {
		t.Fatal(err)
	}
	if expiry := h.session(t, cookie).ExpiresAt; !expiry.Equal(deadline) {
		t.Fatalf("idle refresh exceeded absolute expiry: %v, want %v", expiry, deadline)
	}
	if _, err := sessions.Exec(t.Context(), `UPDATE lab_sessions SET absolute_expires_at=$1`, now.Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	assertProblem(t, h.call("GET", "/api/auth/session", "", cookie), 401, "session_required")

	cookie = h.login(t, "operator")
	if _, err := sessions.Exec(t.Context(), `UPDATE lab_sessions SET idle_expires_at=$1`, now.Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	assertProblem(t, h.call("GET", "/api/auth/session", "", cookie), 401, "session_required")

	cookie = h.login(t, "operator")
	logout := h.call("POST", "/api/auth/logout", testOrigin, cookie)
	defer func() { _ = logout.Body.Close() }()
	if logout.StatusCode != 204 || len(logout.Cookies()) != 1 || logout.Cookies()[0].MaxAge != -1 {
		t.Fatalf("invalid logout response %d", logout.StatusCode)
	}
	assertProblem(t, h.call("GET", "/api/auth/session", "", cookie), 401, "session_required")
}

func TestPublicLoginRateLimit(t *testing.T) {
	h := setup(t)
	for range 40 {
		response := h.postLogin(testOrigin, "application/json", "{}")
		if response.StatusCode == 429 {
			assertProblem(t, response, 429, "rate_limited")
			return
		}
		_ = response.Body.Close()
		if response.StatusCode != http.StatusBadRequest {
			t.Fatalf("unexpected login status %d", response.StatusCode)
		}
	}
	t.Fatal("login attempts were never rate limited")
}
