package web

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/d-rouge/labcontroller/internal/assistant"
	"github.com/d-rouge/labcontroller/internal/auth"
	"github.com/d-rouge/labcontroller/internal/contract"
	"github.com/d-rouge/labcontroller/internal/controller"
	"github.com/d-rouge/labcontroller/internal/store"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	nethttpmiddleware "github.com/oapi-codegen/nethttp-middleware"
	"golang.org/x/time/rate"
)

const (
	loginPath   = "/api/auth/login"
	logoutPath  = "/api/auth/logout"
	journalPath = "/api/journal/"
	maxBodySize = 1 << 20
)

type api struct {
	auth          *auth.Service
	store         *store.Store
	controller    *controller.Client
	assistant     *assistant.Assistant
	logger        *slog.Logger
	publicOrigin  string
	secureCookies bool
	sessionCookie string
	loginLimit    *rate.Limiter
	// operations holds the validated routes, behind the checks of boundary.
	operations http.Handler
}

type requestContextKey struct{}

type requestState struct {
	id, requestID string
	session       auth.Session
}

// NewAPI accepts a nil client: then every operation that needs the bot controller fails with controller_not_configured.
// Without an assistant, questions fail with assistant_not_configured.
func NewAPI(ctx context.Context, service *auth.Service, repository *store.Store, client *controller.Client, helper *assistant.Assistant, logger *slog.Logger, publicOrigin string) (http.Handler, error) {
	if service == nil || repository == nil || logger == nil || publicOrigin == "" {
		return nil, errors.New("invalid API dependencies")
	}
	s := &api{
		auth: service, store: repository, controller: client, assistant: helper, logger: logger, publicOrigin: publicOrigin,
		secureCookies: strings.HasPrefix(publicOrigin, "https://"),
		sessionCookie: "lc_session",
		loginLimit:    rate.NewLimiter(2, 20),
	}
	if s.secureCookies {
		s.sessionCookie = "__Host-" + s.sessionCookie
	}

	spec, err := contract.GetSpec()
	if err != nil {
		return nil, err
	}
	if err := spec.Validate(ctx); err != nil {
		return nil, err
	}
	badRequest := func(w http.ResponseWriter, _ *http.Request, _ error) {
		s.problem(w, http.StatusBadRequest, "invalid_request")
	}
	strict := contract.NewStrictHandlerWithOptions(s, []contract.StrictMiddlewareFunc{s.allowLongAnswers, s.authorize}, contract.StrictHTTPServerOptions{
		RequestErrorHandlerFunc: badRequest,
		ResponseErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, err error) {
			var rejected apiError
			if errors.As(err, &rejected) {
				s.problem(w, rejected.status, rejected.code)
				return
			}
			s.logger.Error("API response failed", "requestId", w.Header().Get("X-Request-ID"))
		},
	})
	mux := contract.HandlerWithOptions(strict, contract.StdHTTPServerOptions{ErrorHandlerFunc: badRequest})
	validate := nethttpmiddleware.OapiRequestValidatorWithOptions(spec, &nethttpmiddleware.Options{
		Options: openapi3filter.Options{
			AuthenticationFunc: func(ctx context.Context, input *openapi3filter.AuthenticationInput) error {
				state, ok := ctx.Value(requestContextKey{}).(requestState)
				if input.SecuritySchemeName != "sessionCookie" || !ok || state.session.Scope == "" {
					return auth.ErrNoSession
				}
				return nil
			},
		},
		ErrorHandlerWithOpts: func(_ context.Context, err error, w http.ResponseWriter, r *http.Request, opts nethttpmiddleware.ErrorHandlerOpts) {
			var securityErr *openapi3filter.SecurityRequirementsError
			switch {
			case errors.As(err, &securityErr):
				s.problem(w, http.StatusUnauthorized, "session_required")
			case errors.Is(err, routers.ErrMethodNotAllowed):
				if item := spec.Paths.Find(r.URL.Path); item != nil {
					w.Header().Set("Allow", allowedMethods(item.Operations()))
				}
				s.problem(w, http.StatusMethodNotAllowed, "method_not_allowed")
			case opts.MatchedRoute == nil:
				s.problem(w, http.StatusNotFound, "api_not_found")
			default:
				if r.URL.Path == loginPath && r.Method == http.MethodPost {
					s.audit(w.Header().Get("X-Request-ID"), "", "login", "invalid_request")
				}
				s.problem(w, http.StatusBadRequest, "invalid_request")
			}
		},
	})
	s.operations = validate(mux)
	return s.boundary(s.operations), nil
}

func (s *api) boundary(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID := w.Header().Get("X-Request-ID")
		w.Header().Set("Cache-Control", "no-store")
		defer func() {
			if recover() != nil {
				s.logger.Error("API panic", "requestId", requestID)
				s.problem(w, http.StatusInternalServerError, "internal_error")
			}
		}()

		// Browsers may escape the colon, which trade IDs contain. No other escape is accepted.
		if r.URL.Path != strings.ReplaceAll(r.URL.EscapedPath(), "%3A", ":") || path.Clean(r.URL.Path) != r.URL.Path {
			s.problem(w, http.StatusNotFound, "api_not_found")
			return
		}
		login := r.Method == http.MethodPost && r.URL.Path == loginPath
		if !safeMethod(r.Method) && !sameOrigin(r, s.publicOrigin) {
			if login {
				s.audit(requestID, "", "login", "untrusted_origin")
			}
			s.problem(w, http.StatusForbidden, "untrusted_origin")
			return
		}
		if login && !s.loginLimit.Allow() {
			w.Header().Set("Retry-After", "1")
			s.audit(requestID, "", "login", "rate_limited")
			s.problem(w, http.StatusTooManyRequests, "rate_limited")
			return
		}

		state := requestState{id: singleCookie(r, s.sessionCookie), requestID: requestID}
		if !login {
			session, err := s.auth.Session(r.Context(), state.id)
			if errors.Is(err, auth.ErrNoSession) {
				s.problem(w, http.StatusUnauthorized, "session_required")
				return
			}
			if err != nil {
				s.audit(requestID, "", "session", "service_unavailable")
				s.problem(w, http.StatusServiceUnavailable, "service_unavailable")
				return
			}
			state.session = session
		}
		if login {
			if status := readLoginBody(w, r); status != 0 {
				s.audit(requestID, "", "login", "invalid_request")
				s.rejectedBody(w, status)
				return
			}
		} else if status := readBody(w, r); status != 0 {
			s.rejectedBody(w, status)
			return
		}
		checked := r.WithContext(context.WithValue(r.Context(), requestContextKey{}, state))
		// The validator and the router must see the same path that was checked here.
		plain := *r.URL
		plain.RawPath = ""
		checked.URL = &plain
		next.ServeHTTP(w, checked)
	})
}

func (s *api) Login(ctx context.Context, req contract.LoginRequestObject) (contract.LoginResponseObject, error) {
	request, _ := ctx.Value(requestContextKey{}).(requestState)
	if req.Body == nil || req.Body.Password == nil {
		return contract.Login400ApplicationProblemPlusJSONResponse{
			ProblemApplicationProblemPlusJSONResponse: contract.ProblemApplicationProblemPlusJSONResponse(
				problem(request.requestID, http.StatusBadRequest, "invalid_request")),
		}, nil
	}
	id, actor, err := s.auth.Login(ctx, req.Body.Username, *req.Body.Password, request.id)
	switch {
	case errors.Is(err, auth.ErrInvalidLogin):
		s.audit(request.requestID, "", "login", "invalid_credentials")
		return contract.Login401ApplicationProblemPlusJSONResponse(
			problem(request.requestID, http.StatusUnauthorized, "invalid_credentials")), nil
	case errors.Is(err, auth.ErrBusy):
		s.audit(request.requestID, "", "login", "rate_limited")
		return contract.Login429ApplicationProblemPlusJSONResponse(
			problem(request.requestID, http.StatusTooManyRequests, "rate_limited")), nil
	case err != nil:
		s.audit(request.requestID, actor, "login", "service_unavailable")
		return contract.Login503ApplicationProblemPlusJSONResponse(
			problem(request.requestID, http.StatusServiceUnavailable, "service_unavailable")), nil
	default:
		s.audit(request.requestID, actor, "login", "succeeded")
		return contract.Login204Response{Headers: contract.Login204ResponseHeaders{
			SetCookie: s.cookie(s.sessionCookie, id, s.auth.CookieLifetime()),
		}}, nil
	}
}

func (s *api) GetSession(ctx context.Context, _ contract.GetSessionRequestObject) (contract.GetSessionResponseObject, error) {
	state, _ := ctx.Value(requestContextKey{}).(requestState)
	return contract.GetSession200JSONResponse{Scope: state.session.Scope, ExpiresAt: state.session.ExpiresAt}, nil
}

func (s *api) Logout(ctx context.Context, _ contract.LogoutRequestObject) (contract.LogoutResponseObject, error) {
	state, _ := ctx.Value(requestContextKey{}).(requestState)
	if err := s.auth.Revoke(ctx, state.id); err != nil {
		s.audit(requestID(ctx), state.session.Subject, "logout", "service_unavailable")
		body := problem(requestID(ctx), http.StatusServiceUnavailable, "service_unavailable")
		return contract.Logout503ApplicationProblemPlusJSONResponse(body), nil
	}
	s.audit(requestID(ctx), state.session.Subject, "logout", "revoked")
	return contract.Logout204Response{Headers: contract.Logout204ResponseHeaders{
		SetCookie: s.cookie(s.sessionCookie, "", -time.Second),
	}}, nil
}

func (s *api) cookie(name, value string, life time.Duration) *string {
	header := (&http.Cookie{
		Name: name, Value: value, MaxAge: int(life / time.Second),
		Path: "/", Secure: s.secureCookies, HttpOnly: true, SameSite: http.SameSiteLaxMode,
	}).String()
	return &header
}

func problem(requestID string, status int, code string) contract.Problem {
	return contract.Problem{
		Type: "about:blank", Title: http.StatusText(status),
		Status: status, Code: code, RequestId: requestID,
	}
}

func (s *api) problem(w http.ResponseWriter, status int, code string) {
	id := w.Header().Get("X-Request-ID")
	w.Header().Set("Content-Type", "application/problem+json")
	if status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", `Session realm="LabController"`)
	}
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(problem(id, status, code)); err != nil {
		s.logger.Warn("write API problem", "requestId", id, "code", code)
	}
}

func (s *api) audit(id, actor, action, result string) {
	s.logger.Info("authentication", "actor", actor, "target", "dashboard",
		"action", action, "result", result, "requestId", id)
}

func singleCookie(r *http.Request, name string) string {
	cookies := r.CookiesNamed(name)
	if len(cookies) == 1 {
		return cookies[0].Value
	}
	return ""
}

func safeMethod(method string) bool {
	return method == "GET" || method == "HEAD" || method == "OPTIONS" || method == "TRACE"
}

func sameOrigin(r *http.Request, origin string) bool {
	if origins := r.Header.Values("Origin"); len(origins) != 0 {
		return len(origins) == 1 && origins[0] == origin
	}
	referers := r.Header.Values("Referer")
	if len(referers) != 1 {
		return false
	}
	u, err := url.Parse(referers[0])
	return err == nil && u.User == nil && u.Scheme+"://"+u.Host == origin
}

// readBody accepts JSON on the mutations whose contract has a body. The validator reports a missing one.
func readBody(w http.ResponseWriter, r *http.Request) int {
	if safeMethod(r.Method) || r.URL.Path == logoutPath || r.ContentLength == 0 {
		return rejectBody(w, r)
	}
	limit := int64(maxJSONBodySize)
	if strings.HasPrefix(r.URL.Path, journalPath) {
		limit = maxJournalBodySize
	} else if r.URL.Path == assistantQuestionPath {
		limit = maxQuestionBodySize
	}
	return readJSONBody(w, r, limit, unambiguousJSON)
}

func rejectBody(w http.ResponseWriter, r *http.Request) int {
	if r.ContentLength > maxBodySize {
		return http.StatusRequestEntityTooLarge
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodySize)
	n, err := io.Copy(io.Discard, r.Body)
	var oversized *http.MaxBytesError
	if errors.As(err, &oversized) {
		return http.StatusRequestEntityTooLarge
	}
	if err != nil || n != 0 {
		return http.StatusBadRequest
	}
	return 0
}

func requestID(ctx context.Context) string {
	state, _ := ctx.Value(requestContextKey{}).(requestState)
	return state.requestID
}

func allowedMethods(operations map[string]*openapi3.Operation) string {
	methods := make([]string, 0, len(operations))
	for method := range operations {
		methods = append(methods, method)
	}
	sort.Strings(methods)
	return strings.Join(methods, ", ")
}
