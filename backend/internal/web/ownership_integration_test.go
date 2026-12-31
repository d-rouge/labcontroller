//go:build integration

package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/d-rouge/labcontroller/internal/auth"
	"github.com/d-rouge/labcontroller/internal/contract"
	"github.com/d-rouge/labcontroller/internal/store"
)

const botJSON = `{"name":"Pullback BTC","mode":"paper","market":"BTC","capitalUsd":"1000.5","strategy":{` +
	`"kind":"emaAtrPullback","entryTimeframe":"5m","trendTimeframe":"15m","fastPeriod":20,"slowPeriod":50,` +
	`"signalPeriod":9,"atrPeriod":14,"stopAtrMultiple":1.2,"takeProfitR":1.5},` +
	`"risk":{"riskPerTrade":0.005,"maxDailyLoss":0.02,"maxDrawdown":0.05,"maxDailyTrades":4,"leverage":2}}`

func (h harness) send(method, target, body string, cookie *http.Cookie) *http.Response {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Origin", testOrigin)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	h.handler.ServeHTTP(rec, req)
	return rec.Result()
}

func decode[T any](t *testing.T, response *http.Response, status int) T {
	t.Helper()
	defer func() { _ = response.Body.Close() }()
	var value T
	if response.StatusCode != status || response.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("expected status %d, got %d", status, response.StatusCode)
	}
	if err := json.NewDecoder(response.Body).Decode(&value); err != nil {
		t.Fatal(err)
	}
	return value
}

func (h harness) admin(t *testing.T) *http.Cookie {
	t.Helper()
	if _, err := auth.CreateAccount(t.Context(), h.repo, "admin", store.RoleAdmin, []byte(fixturePassword)); err != nil {
		t.Fatal(err)
	}
	return h.login(t, "admin")
}

func TestBotsBelongToTheirOwner(t *testing.T) {
	h := setup(t)
	operator, analyst, admin := h.login(t, "operator"), h.login(t, "analyst"), h.admin(t)
	bot := decode[contract.Bot](t, h.send("POST", "/api/bots", botJSON, operator), 201)
	if bot.Revision != 1 || bot.Settings.CapitalUsd != "1000.50" || bot.Settings.Strategy.SlowPeriod != 50 ||
		bot.Settings.Strategy.TakeProfitR == nil || *bot.Settings.Strategy.TakeProfitR != 1.5 {
		t.Fatalf("created bot: %+v", bot)
	}
	if want := (contract.BotRisk{RiskPerTrade: 0.005, MaxDailyLoss: 0.02, MaxDrawdown: 0.05, MaxDailyTrades: 4, Leverage: 2}); bot.Settings.Risk != want {
		t.Fatalf("created risk: %+v", bot.Settings.Risk)
	}
	target := "/api/bots/" + bot.Id
	changed := strings.NewReplacer("Pullback BTC", "Renamed", `"leverage":2`, `"leverage":125`).Replace(botJSON)
	renamed := `{"revision":1,"settings":` + changed + `}`

	// Knowing the ID must not help another account, whatever its role.
	for name, other := range map[string]*http.Cookie{"user": analyst, "admin": admin} {
		assertProblem(t, h.send("GET", target, "", other), 404, "bot_not_found")
		assertProblem(t, h.send("PUT", target, renamed, other), 404, "bot_not_found")
		if list := decode[contract.BotPage](t, h.send("GET", "/api/bots", "", other), 200); len(list.Items) != 0 {
			t.Fatalf("%s listed another account's bots", name)
		}
		if list := decode[contract.BotPage](t, h.send("GET", "/api/bots?after="+bot.Id, "", other), 200); len(list.Items) != 0 {
			t.Fatalf("%s used another account's bot as a cursor", name)
		}
	}
	missing := "/api/bots/" + strings.Repeat("0", 32)
	assertProblem(t, h.send("GET", missing, "", analyst), 404, "bot_not_found")
	assertProblem(t, h.call("GET", target, ""), 401, "session_required")

	if got := decode[contract.Bot](t, h.send("GET", target, "", operator), 200); got.Revision != 1 || got.Settings.Name != "Pullback BTC" {
		t.Fatalf("bot changed by another account: %+v", got)
	}
	if got := decode[contract.Bot](t, h.send("PUT", target, renamed, operator), 200); got.Revision != 2 || got.Settings.Name != "Renamed" || got.Settings.Risk.Leverage != 125 {
		t.Fatalf("updated bot: %+v", got)
	}
	assertProblem(t, h.send("PUT", target, renamed, operator), 409, "revision_conflict")

	own := decode[contract.Bot](t, h.send("POST", "/api/bots", botJSON, analyst), 201)
	list := decode[contract.BotPage](t, h.send("GET", "/api/bots", "", analyst), 200)
	if len(list.Items) != 1 || list.Items[0].Id != own.Id || list.Next != nil {
		t.Fatalf("analyst's bots: %+v", list)
	}
}

func TestBotPagination(t *testing.T) {
	h := setup(t)
	operator := h.login(t, "operator")
	var created, listed []string
	for range 3 {
		created = append(created, decode[contract.Bot](t, h.send("POST", "/api/bots", botJSON, operator), 201).Id)
	}
	target := "/api/bots?limit=2"
	for pages := 0; pages < 3; pages++ {
		list := decode[contract.BotPage](t, h.send("GET", target, "", operator), 200)
		for _, bot := range list.Items {
			listed = append(listed, bot.Id)
		}
		if list.Next == nil {
			break
		}
		target = "/api/bots?limit=2&after=" + *list.Next
	}
	if strings.Join(listed, ",") != strings.Join(created, ",") {
		t.Fatalf("listed %v, created %v", listed, created)
	}
	assertProblem(t, h.send("GET", "/api/bots?limit=101", "", operator), 400, "invalid_request")
}

func TestBotValidation(t *testing.T) {
	h := setup(t)
	operator := h.login(t, "operator")
	for _, test := range []struct{ old, new, code string }{
		{`"mode":"paper"`, `"mode":"live"`, "invalid_request"},
		{`"mode":"paper"`, `"mode":"paper","ownerId":"x"`, "invalid_request"},
		{`"name":"Pullback BTC"`, `"name":" padded"`, "invalid_request"},
		{`"name":"Pullback BTC"`, `"name":"nul\u0000byte"`, "invalid_request"},
		{`"name":"Pullback BTC"`, `"name":"one","Name":"two"`, "invalid_request"},
		{`"1000.5"`, `"1e3"`, "invalid_request"},
		{`"1000.5"`, `"0.00"`, "invalid_capital"},
		{`"stopAtrMultiple":1.2`, `"stopAtrMultiple":0`, "invalid_request"},
		{`"trendTimeframe":"15m"`, `"trendTimeframe":"5m"`, "invalid_strategy"},
		{`"slowPeriod":50`, `"slowPeriod":20`, "invalid_strategy"},
		{`"riskPerTrade":0.005`, `"riskPerTrade":0.03`, "invalid_risk"},
		{`"maxDailyLoss":0.02`, `"maxDailyLoss":1.01`, "invalid_request"},
		{`"maxDrawdown":0.05`, `"maxDrawdown":0`, "invalid_request"},
		{`"leverage":2`, `"leverage":1.5`, "invalid_request"},
		{`"maxDailyTrades":4,`, ``, "invalid_request"},
	} {
		if !strings.Contains(botJSON, test.old) {
			t.Fatalf("fixture lacks %s", test.old)
		}
		assertProblem(t, h.send("POST", "/api/bots", strings.Replace(botJSON, test.old, test.new, 1), operator), 400, test.code)
	}
	assertProblem(t, h.send("POST", "/api/bots", "", operator), 400, "invalid_request")
	assertProblem(t, h.send("POST", "/api/bots", strings.Repeat(" ", maxJSONBodySize+1), operator), 413, "body_too_large")
	assertProblem(t, h.send("GET", "/api/bots/not-an-id", "", operator), 400, "invalid_request")
	assertProblem(t, h.call("POST", "/api/bots", "https://cross-origin.example", operator), 403, "untrusted_origin")
	if list := decode[contract.BotPage](t, h.send("GET", "/api/bots", "", operator), 200); len(list.Items) != 0 {
		t.Fatal("a rejected bot was saved")
	}
}

func TestAccountManagement(t *testing.T) {
	h := setup(t)
	admin, operator := h.admin(t), h.login(t, "operator")
	newAccount := `{"username":"Trader","password":"` + fixturePassword + `","role":"user"}`

	assertProblem(t, h.send("GET", "/api/accounts", "", operator), 403, "permission_denied")
	assertProblem(t, h.send("POST", "/api/accounts", newAccount, operator), 403, "permission_denied")
	created := decode[contract.Account](t, h.send("POST", "/api/accounts", newAccount, admin), 201)
	if created.Username != "trader" || created.Role != contract.Role(store.RoleUser) || !created.Active {
		t.Fatalf("created account: %+v", created)
	}
	assertProblem(t, h.send("POST", "/api/accounts", newAccount, admin), 409, "username_taken")
	assertProblem(t, h.send("POST", "/api/accounts", strings.Replace(newAccount, fixturePassword, "short", 1), admin), 400, "invalid_request")

	first := decode[contract.AccountPage](t, h.send("GET", "/api/accounts?limit=3", "", admin), 200)
	if len(first.Items) != 3 || first.Next == nil {
		t.Fatalf("first page: %+v", first)
	}
	rest := decode[contract.AccountPage](t, h.send("GET", "/api/accounts?after="+*first.Next, "", admin), 200)
	if len(rest.Items) != 1 || rest.Items[0].Id != created.Id || rest.Next != nil {
		t.Fatalf("second page: %+v", rest)
	}

	trader := h.login(t, "trader")
	bot := decode[contract.Bot](t, h.send("POST", "/api/bots", botJSON, trader), 201)
	target := "/api/accounts/" + created.Id
	assertProblem(t, h.send("PATCH", target, `{"active":false}`, operator), 403, "permission_denied")
	if suspended := decode[contract.Account](t, h.send("PATCH", target, `{"active":false}`, admin), 200); suspended.Active {
		t.Fatal("account still active")
	}
	assertProblem(t, h.call("GET", "/api/auth/session", "", trader), 401, "session_required")
	assertProblem(t, h.credentials(t, "trader", fixturePassword), 401, "invalid_credentials")
	decode[contract.Account](t, h.send("PATCH", target, `{"active":true}`, admin), 200)
	// Reactivation must not revive the revoked session, and the bots must still be there.
	assertProblem(t, h.call("GET", "/api/auth/session", "", trader), 401, "session_required")
	decode[contract.Bot](t, h.send("GET", "/api/bots/"+bot.Id, "", h.login(t, "trader")), 200)

	var adminID string
	if err := h.db.QueryRow(t.Context(), `SELECT id FROM lab_accounts WHERE username='admin'`).Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	assertProblem(t, h.send("PATCH", "/api/accounts/"+adminID, `{"active":false}`, admin), 409, "cannot_suspend_self")
	assertProblem(t, h.send("PATCH", "/api/accounts/"+strings.Repeat("0", 32), `{"active":false}`, admin), 404, "account_not_found")
}

func TestEnvironmentAccountOwnsNothing(t *testing.T) {
	h := setup(t)
	configured, err := auth.NewEnvironmentAccount("EnvOperator", []byte(fixturePassword))
	if err != nil {
		t.Fatal(err)
	}
	h.handler = newAuthHandler(t, h.repo, configured, nil)
	cookie := h.login(t, "envoperator")
	assertProblem(t, h.send("GET", "/api/bots", "", cookie), 403, "permission_denied")
	assertProblem(t, h.send("POST", "/api/bots", botJSON, cookie), 403, "permission_denied")
	assertProblem(t, h.send("GET", "/api/journal/entries", "", cookie), 403, "permission_denied")
	assertProblem(t, h.send("POST", "/api/journal/entries", noteJSON, cookie), 403, "permission_denied")
	assertProblem(t, h.send("GET", "/api/accounts", "", cookie), 403, "permission_denied")
}
