// Package controllertest imitates the bot controller of ferrobot (docs/CONTROLLER.md there) for tests, without processes.
package controllertest

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"
)

// Token is what the fake expects from the panel.
const Token = "fixture-controller-token-of-32-characters"

// Fake runs bots in memory. Every started bot has one open and two closed trades.
type Fake struct {
	mu       sync.Mutex
	bots     map[string]*bot
	accounts []*account
	// paperOnly refuses exchange accounts and bots, like a controller without their secrets.
	paperOnly bool
	// backtests holds the oldest first.
	backtests []*backtest
	// silent makes running bots look stuck.
	silent bool
	// unreadable names the bots whose saved results are damaged.
	unreadable map[string]bool
}

type settings struct {
	Mode       string `json:"mode"`
	Market     string `json:"market"`
	CapitalUSD string `json:"capitalUsd"`
	Exchange   *struct {
		AccountID string `json:"accountId"`
		KeyID     string `json:"keyId"`
	} `json:"exchange,omitempty"`
	Risk struct {
		Leverage int `json:"leverage"`
	} `json:"risk"`
}

type bot struct {
	id, owner, state, desired string
	revision                  int64
	settings                  settings
}

type object = map[string]any

var maxLeverage = map[string]map[string]int{"paper": {"BTC": 50, "ETH": 25}, "testnet": {"BTC": 40, "ETH": 20}}

func New() *Fake { return &Fake{bots: map[string]*bot{}, unreadable: map[string]bool{}} }

// BreakLedger makes the results and trades of a bot unreadable.
func (f *Fake) BreakLedger(botID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.unreadable[botID] = true
}

// SetSilent ages the last sign of activity of every active bot.
func (f *Fake) SetSilent(silent bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.silent = silent
}

func (f *Fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer "+Token {
		refuse(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/markets", func(w http.ResponseWriter, r *http.Request) {
		items, venue := []object{}, maxLeverage[r.URL.Query().Get("mode")]
		for _, market := range []string{"BTC", "ETH"} {
			items = append(items, object{"market": market, "maxLeverage": venue[market]})
		}
		answer(w, object{"readAt": time.Now().UTC(), "items": items})
	})
	mux.HandleFunc("GET /v1/owners/{owner}/bots", func(w http.ResponseWriter, r *http.Request) {
		items := []object{}
		for _, b := range f.bots {
			if b.owner == r.PathValue("owner") {
				items = append(items, f.view(b))
			}
		}
		answer(w, object{"items": items})
	})
	mux.HandleFunc("POST /v1/owners/{owner}/bots/{bot}/start", f.start)
	f.serveAccounts(mux)
	f.serveBacktests(mux)
	owned := func(pattern string, handle func(http.ResponseWriter, *http.Request, *bot)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			b := f.bots[r.PathValue("bot")]
			if b == nil || b.owner != r.PathValue("owner") {
				refuse(w, http.StatusNotFound, "not_found")
				return
			}
			handle(w, r, b)
		})
	}
	owned("GET /v1/owners/{owner}/bots/{bot}", func(w http.ResponseWriter, _ *http.Request, b *bot) { answer(w, f.view(b)) })
	owned("GET /v1/owners/{owner}/bots/{bot}/audit", func(w http.ResponseWriter, _ *http.Request, b *bot) {
		if b.settings.Mode != "testnet" {
			answer(w, object{"last": nil})
			return
		}
		day := time.Now().UTC().AddDate(0, 0, -1).Format(time.DateOnly)
		answer(w, object{"last": object{"day": day, "verdict": "conforme", "summary": "fixture"}})
	})
	for command, state := range map[string]string{"pause": "paused", "resume": "running", "stop": "stopped"} {
		owned("POST /v1/owners/{owner}/bots/{bot}/"+command, func(w http.ResponseWriter, _ *http.Request, b *bot) {
			if b.state == "stopped" && command != "stop" {
				refuse(w, http.StatusConflict, "bot_stopped")
				return
			}
			b.state, b.desired = state, state
			answer(w, f.view(b))
		})
	}
	ledger := func(pattern string, handle func(http.ResponseWriter, *http.Request, *bot)) {
		owned(pattern, func(w http.ResponseWriter, r *http.Request, b *bot) {
			if f.unreadable[b.id] {
				refuse(w, http.StatusInternalServerError, "ledger_unreadable")
				return
			}
			handle(w, r, b)
		})
	}
	ledger("GET /v1/owners/{owner}/bots/{bot}/results", func(w http.ResponseWriter, _ *http.Request, b *bot) { answer(w, results(b)) })
	ledger("GET /v1/owners/{owner}/bots/{bot}/trades", func(w http.ResponseWriter, r *http.Request, b *bot) { trades(w, r, b) })
	ledger("GET /v1/owners/{owner}/bots/{bot}/trades/{trade}", func(w http.ResponseWriter, r *http.Request, b *bot) {
		all := history(b)
		index := slices.IndexFunc(all, func(trade object) bool { return trade["tradeId"] == r.PathValue("trade") })
		if index < 0 {
			refuse(w, http.StatusNotFound, "trade_not_found")
			return
		}
		answer(w, all[index])
	})
	mux.ServeHTTP(w, r)
}

func (f *Fake) start(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Revision int64    `json:"revision"`
		Settings settings `json:"settings"`
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil || maxLeverage[body.Settings.Mode][body.Settings.Market] == 0 {
		refuse(w, http.StatusBadRequest, "invalid_settings")
		return
	}
	id, owner := r.PathValue("bot"), r.PathValue("owner")
	if known := f.bots[id]; known != nil {
		if known.owner != owner {
			refuse(w, http.StatusNotFound, "not_found")
			return
		}
		if known.settings.Mode != body.Settings.Mode || known.settings.Market != body.Settings.Market || known.settings.CapitalUSD != body.Settings.CapitalUSD {
			refuse(w, http.StatusConflict, "ledger_conflict")
			return
		}
	}
	if body.Settings.Risk.Leverage > maxLeverage[body.Settings.Mode][body.Settings.Market] {
		refuse(w, http.StatusBadRequest, "leverage_above_venue_max")
		return
	}
	b := &bot{id: id, owner: owner, state: "running", desired: "running", revision: body.Revision, settings: body.Settings}
	if body.Settings.Mode == "testnet" {
		if status, code := f.checkExchange(b); code != "" {
			refuse(w, status, code)
			return
		}
		if f.bots[id] == nil {
			b.state, b.desired = "paused", "paused"
		}
	}
	f.bots[id] = b
	answer(w, f.view(b))
}

func (f *Fake) view(b *bot) object {
	view := object{
		"botId": b.id, "revision": b.revision, "settings": b.settings, "desired": b.desired, "state": b.state,
		"entriesAllowed": nil, "entriesBlockedBy": nil, "startedAt": nil, "lastSeenAt": nil, "restarts": 0, "lastError": nil,
	}
	if b.state != "stopped" {
		seen := time.Now().UTC()
		if f.silent {
			seen = seen.Add(-time.Minute)
		}
		view["entriesAllowed"], view["startedAt"], view["lastSeenAt"] = b.state == "running", seen, seen
		if b.state == "paused" {
			view["entriesBlockedBy"] = "operator_paused"
		}
	}
	return view
}

func results(b *bot) object {
	return object{
		"asOf": time.Now().UTC(), "capitalUsd": b.settings.CapitalUSD, "balanceUsd": "1011.8", "equityUsd": "1014.3",
		"realizedPnlUsd": "11.8", "unrealizedPnlUsd": "2.5", "feesUsd": "0.7", "fundingUsd": "-0.05",
		"closedTrades": 2, "winningTrades": 1, "fundingPending": false,
		"position": object{
			"tradeId": "BTC:3000:long", "direction": "long", "quantity": "0.01", "entryPrice": "60000", "stopPrice": "59000",
			"targetPrice": "61500", "openedAt": openedAt(3), "markPrice": "60250",
			"markedAt": time.Now().UTC(), "unrealizedPnlUsd": "2.5",
		},
	}
}

// openedAt spaces the trades by ten days, the last one opened yesterday.
func openedAt(number int) time.Time {
	return time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, 10*(number-3)-1)
}

func history(b *bot) []object {
	trade := func(number int, id, direction, pnl string, exit any, reason any) object {
		opened := openedAt(number)
		executions := []object{{
			"id": id + ":open", "kind": "open", "reason": "SIGNAL", "at": opened, "price": "60000", "quantity": "0.01", "feeUsd": "0.1",
		}}
		var closed any
		if exit != nil {
			closed = opened.Add(time.Minute)
			executions = append(executions, object{
				"id": id + ":close", "kind": "close", "reason": reason, "at": closed, "price": exit, "quantity": "0.01", "feeUsd": "0.1",
			})
		}
		return object{
			"tradeId": id, "number": number, "direction": direction, "quantity": "0.01", "entryPrice": "60000", "stopPrice": "59000",
			"targetPrice": nil, "openedAt": opened, "closedAt": closed, "exitPrice": exit, "exitReason": reason,
			"feesUsd": "0.2", "fundingUsd": "0", "pnlUsd": pnl, "executions": executions,
		}
	}
	market := b.settings.Market
	return []object{
		trade(3, market+":3000:long", "long", "-0.1", nil, nil),
		trade(2, market+":2000:short", "short", "-3.2", "60300", "STOP"),
		trade(1, market+":1000:long", "long", "15.1", "61530", "TARGET"),
	}
}

func trades(w http.ResponseWriter, r *http.Request, b *bot) { pageOf(w, r, history(b)) }

// pageOf answers with some of the trades in all, newest first.
func pageOf(w http.ResponseWriter, r *http.Request, all []object) {
	limit, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil {
		refuse(w, http.StatusBadRequest, "invalid_page")
		return
	}
	if before, err := strconv.Atoi(r.URL.Query().Get("before")); err == nil {
		all = all[min(len(all), max(0, len(all)-before+1)):]
	}
	page := object{"items": all, "next": nil}
	if len(all) > limit {
		page["items"], page["next"] = all[:limit], all[limit-1]["number"]
	}
	answer(w, page)
}

func answer(w http.ResponseWriter, body object) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}

func refuse(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(object{"code": code, "message": "fixture"})
}
