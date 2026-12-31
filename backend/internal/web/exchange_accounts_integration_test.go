//go:build integration

package web

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/d-rouge/labcontroller/internal/contract"
	"github.com/d-rouge/labcontroller/internal/controller/controllertest"
)

const exchangeAccounts = "/api/exchange-accounts"

func (h harness) newExchangeAccount(t *testing.T, address string, owner *http.Cookie) contract.ExchangeAccount {
	t.Helper()
	body := `{"name":"Prova","venue":"hyperliquid","network":"testnet","address":"0x` + strings.Repeat(address, 40) + `"}`
	return decode[contract.ExchangeAccount](t, h.send("POST", exchangeAccounts, body, owner), 201)
}

func (h harness) newExchangeKey(t *testing.T, account, secret string, owner *http.Cookie) contract.ExchangeKey {
	t.Helper()
	target := exchangeAccounts + "/" + account + "/keys"
	return decode[contract.ExchangeKey](t, h.send("POST", target, `{"label":"Bot","secret":"`+secret+`"}`, owner), 201)
}

func testnetBot(market string, account contract.ExchangeAccount, key contract.ExchangeKey) string {
	return strings.NewReplacer(`"mode":"paper"`, `"mode":"testnet","exchange":{"accountId":"`+account.AccountId+`","keyId":"`+key.KeyId+`"}`,
		`"market":"BTC"`, `"market":"`+market+`"`).Replace(botJSON)
}

func TestTwoTestnetBotsShareAnAccount(t *testing.T) {
	h := setup(t)
	operator := h.login(t, "operator")
	account := h.newExchangeAccount(t, "a", operator)
	first := h.newExchangeKey(t, account.AccountId, strings.Repeat("1", 64), operator)
	second := h.newExchangeKey(t, account.AccountId, "0x"+strings.Repeat("2", 64), operator)

	btc := h.newBot(t, testnetBot("BTC", account, first), operator)
	assertProblem(t, h.send("GET", btc+"/audit", "", operator), 404, "bot_never_started")
	eth := h.newBot(t, testnetBot("ETH", account, second), operator)
	for _, bot := range []string{btc, eth} {
		// A bot that sends orders waits for the user to resume it.
		if run := decode[contract.BotRun](t, h.send("POST", bot+"/start", `{"revision":1}`, operator), 200); run.State != contract.BotRunStatePaused {
			t.Fatalf("first start: %+v", run)
		}
		if run := decode[contract.BotRun](t, h.send("POST", bot+"/resume", "", operator), 200); run.State != contract.BotRunStateRunning {
			t.Fatalf("resumed bot: %+v", run)
		}
	}
	if audit := decode[contract.BotAudit](t, h.send("GET", btc+"/audit", "", operator), 200); audit.Last == nil {
		t.Fatal("the daily check is missing")
	}
	sameKey := h.newBot(t, testnetBot("ETH", account, first), operator)
	assertProblem(t, h.send("POST", sameKey+"/start", `{"revision":1}`, operator), 409, "key_in_use")
	third := h.newExchangeKey(t, account.AccountId, strings.Repeat("3", 64), operator)
	sameMarket := h.newBot(t, testnetBot("BTC", account, third), operator)
	assertProblem(t, h.send("POST", sameMarket+"/start", `{"revision":1}`, operator), 409, "market_in_use")

	list := decode[contract.ExchangeAccountList](t, h.send("GET", exchangeAccounts, "", operator), 200)
	if !list.Enabled || len(list.Items) != 1 || len(list.Items[0].Keys) != 3 || list.Items[0].Keys[0].UsedByBot == nil {
		t.Fatalf("accounts: %+v", list)
	}
	assertProblem(t, h.send("DELETE", exchangeAccounts+"/"+account.AccountId+"/keys/"+first.KeyId, "", operator), 409, "key_in_use")
	assertProblem(t, h.send("DELETE", exchangeAccounts+"/"+account.AccountId, "", operator), 409, "account_in_use")
	if response := h.send("DELETE", exchangeAccounts+"/"+account.AccountId+"/keys/"+third.KeyId, "", operator); response.StatusCode != 204 {
		t.Fatalf("delete an unused key: %d", response.StatusCode)
	}
}

func TestExchangeAccountsBelongToTheirOwner(t *testing.T) {
	h := setup(t)
	operator, analyst, admin := h.login(t, "operator"), h.login(t, "analyst"), h.admin(t)
	account := h.newExchangeAccount(t, "a", operator)
	key := h.newExchangeKey(t, account.AccountId, strings.Repeat("1", 64), operator)
	target := exchangeAccounts + "/" + account.AccountId
	for _, other := range []*http.Cookie{analyst, admin} {
		if list := decode[contract.ExchangeAccountList](t, h.send("GET", exchangeAccounts, "", other), 200); len(list.Items) != 0 {
			t.Fatal("listed the exchange accounts of another account")
		}
		assertProblem(t, h.send("DELETE", target, "", other), 404, "account_not_found")
		assertProblem(t, h.send("DELETE", target+"/keys/"+key.KeyId, "", other), 404, "account_not_found")
		assertProblem(t, h.send("POST", target+"/keys", `{"label":"Bot","secret":"`+strings.Repeat("4", 64)+`"}`, other), 404, "account_not_found")
		bot := h.newBot(t, testnetBot("BTC", account, key), other)
		assertProblem(t, h.send("POST", bot+"/start", `{"revision":1}`, other), 404, "account_not_found")
	}
}

func TestExchangeKeysStayOutOfAnswersAndLogs(t *testing.T) {
	h := setup(t)
	operator := h.login(t, "operator")
	account := h.newExchangeAccount(t, "a", operator)
	target := exchangeAccounts + "/" + account.AccountId + "/keys"
	secret := strings.Repeat("5c", 32)
	add := func(value string) *http.Response {
		t.Helper()
		response := h.send("POST", target, `{"label":"Bot","secret":"`+value+`"}`, operator)
		content, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(content, []byte(value)) || strings.Contains(h.logs.String(), value) {
			t.Fatal("an answer or the log holds a private key")
		}
		response.Body = io.NopCloser(bytes.NewReader(content))
		return response
	}
	decode[contract.ExchangeKey](t, add(secret), 201)
	assertProblem(t, add(secret), 409, "key_exists")
	assertProblem(t, add(controllertest.UnapprovedKey), 400, "key_not_authorized")
	// The contract refuses a mistyped key before it leaves the panel, also without quoting it.
	assertProblem(t, add(secret+"5"), 400, "invalid_request")
	if !strings.Contains(h.logs.String(), "AddExchangeKey") {
		t.Fatal("the log does not record who adds a key")
	}
}

func TestOnlyTestAccountsReachTheController(t *testing.T) {
	h := setup(t)
	operator := h.login(t, "operator")
	account := h.newExchangeAccount(t, "a", operator)
	mainnet := `{"name":"Vero","venue":"hyperliquid","network":"mainnet","address":"0x` + strings.Repeat("b", 40) + `"}`
	assertProblem(t, h.send("POST", exchangeAccounts, mainnet, operator), 400, "invalid_request")
	assertProblem(t, h.send("POST", "/api/bots", strings.Replace(botJSON, `"paper"`, `"testnet"`, 1), operator), 400, "invalid_exchange")
	key := h.newExchangeKey(t, account.AccountId, strings.Repeat("6", 64), operator)
	paper := strings.Replace(testnetBot("BTC", account, key), `"testnet"`, `"paper"`, 1)
	assertProblem(t, h.send("POST", "/api/bots", paper, operator), 400, "invalid_exchange")

	h.controller.SetPaperOnly(true)
	if list := decode[contract.ExchangeAccountList](t, h.send("GET", exchangeAccounts, "", operator), 200); list.Enabled {
		t.Fatal("exchange bots count as available")
	}
}
