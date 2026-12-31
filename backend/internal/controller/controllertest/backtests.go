package controllertest

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"time"
)

// StuckBacktest is the name of a backtest that runs until it is cancelled.
const StuckBacktest = "Senza fine"

const maxActiveBacktests = 20

// backtest moves one step forward each time it is read alone. One on ETH fails, because its history is missing.
type backtest struct {
	id, owner string
	settings  json.RawMessage
	name      string
	fails     bool
	created   time.Time
	step      int
	cancelled bool
}

func (b *backtest) state() string {
	switch {
	case b.cancelled:
		return "cancelled"
	case b.step == 0:
		return "queued"
	case b.step == 1:
		return "preparing"
	case b.fails:
		return "failed"
	case b.step == 2 || b.name == StuckBacktest:
		return "running"
	default:
		return "completed"
	}
}

func (b *backtest) finished() bool {
	return slices.Contains([]string{"completed", "failed", "cancelled"}, b.state())
}

func (b *backtest) view() object {
	state := b.state()
	view := object{
		"backtestId": b.id, "settings": b.settings, "state": state, "progress": nil, "createdAt": b.created,
		"startedAt": nil, "finishedAt": nil, "error": nil, "summary": nil,
	}
	if state != "queued" {
		view["startedAt"] = b.created
	}
	if b.finished() {
		view["finishedAt"] = b.created.Add(time.Minute)
	}
	switch state {
	case "preparing", "running":
		view["progress"] = 0.4
	case "failed":
		view["error"] = object{"code": "no_history", "message": "fixture"}
	case "completed":
		view["summary"] = object{
			"capitalUsd": "1000", "finalEquityUsd": "1011.9", "netPnlUsd": "11.9", "netReturn": 0.0119, "marketReturn": -0.02,
			"maxDrawdown": 0.0032, "exposure": 0.25, "closedTrades": 2, "winningTrades": 1, "winRate": 0.5, "profitFactor": 4.71875,
			"expectancyR": 0.6, "feesUsd": "0.4", "fundingUsd": "0", "openAtEnd": false,
		}
	}
	return view
}

func (f *Fake) serveBacktests(mux *http.ServeMux) {
	const root = "/v1/owners/{owner}/backtests"
	mux.HandleFunc("GET "+root, f.listBacktests)
	mux.HandleFunc("PUT "+root+"/{backtest}", f.addBacktest)
	owned := func(pattern string, handle func(http.ResponseWriter, *http.Request, *backtest)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			for _, b := range f.backtests {
				if b.id == r.PathValue("backtest") && b.owner == r.PathValue("owner") {
					handle(w, r, b)
					return
				}
			}
			refuse(w, http.StatusNotFound, "not_found")
		})
	}
	owned("GET "+root+"/{backtest}", func(w http.ResponseWriter, _ *http.Request, b *backtest) {
		b.step++
		answer(w, b.view())
	})
	owned("POST "+root+"/{backtest}/cancel", func(w http.ResponseWriter, _ *http.Request, b *backtest) {
		if b.finished() {
			refuse(w, http.StatusConflict, "backtest_finished")
			return
		}
		b.cancelled = true
		answer(w, b.view())
	})
	completed := func(pattern string, handle func(http.ResponseWriter, *http.Request)) {
		owned(pattern, func(w http.ResponseWriter, r *http.Request, b *backtest) {
			if b.state() != "completed" {
				refuse(w, http.StatusConflict, "backtest_not_completed")
				return
			}
			handle(w, r)
		})
	}
	completed("GET "+root+"/{backtest}/report", func(w http.ResponseWriter, _ *http.Request) { answer(w, report()) })
	completed("GET "+root+"/{backtest}/trades", func(w http.ResponseWriter, r *http.Request) {
		// The open trade of a bot is not part of a completed backtest.
		pageOf(w, r, history(&bot{settings: settings{Market: "BTC"}})[1:])
	})
}

func (f *Fake) listBacktests(w http.ResponseWriter, r *http.Request) {
	limit, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil {
		refuse(w, http.StatusBadRequest, "invalid_page")
		return
	}
	before := r.URL.Query().Get("before")
	items, skipping := []object{}, before != ""
	var next any
	for _, b := range slices.Backward(f.backtests) {
		if b.owner != r.PathValue("owner") {
			continue
		}
		if skipping {
			skipping = b.id != before
			continue
		}
		if len(items) == limit {
			next = items[limit-1]["backtestId"]
			break
		}
		items = append(items, b.view())
	}
	answer(w, object{"items": items, "next": next})
}

func (f *Fake) addBacktest(w http.ResponseWriter, r *http.Request) {
	var body struct {
		settings
		Name string `json:"name"`
	}
	var raw json.RawMessage
	if json.NewDecoder(r.Body).Decode(&raw) != nil || json.Unmarshal(raw, &body) != nil || maxLeverage["paper"][body.Market] == 0 {
		refuse(w, http.StatusBadRequest, "invalid_settings")
		return
	}
	if body.Risk.Leverage > maxLeverage["paper"][body.Market] {
		refuse(w, http.StatusBadRequest, "leverage_above_venue_max")
		return
	}
	owner := r.PathValue("owner")
	active := 0
	for _, b := range f.backtests {
		if b.owner == owner && !b.finished() {
			active++
		}
	}
	if active >= maxActiveBacktests {
		refuse(w, http.StatusConflict, "queue_full")
		return
	}
	b := &backtest{
		id: r.PathValue("backtest"), owner: owner, settings: raw, name: body.Name, fails: body.Market == "ETH", created: time.Now().UTC(),
	}
	f.backtests = append(f.backtests, b)
	answer(w, b.view())
}

func report() object {
	start := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -4)
	curve := []object{}
	for day, equity := range []string{"1000", "1015.1", "1012", "1011.9"} {
		drawdown := 0.0
		if day > 1 {
			drawdown = 0.0032
		}
		curve = append(curve, object{"at": start.AddDate(0, 0, day), "equityUsd": equity, "drawdown": drawdown})
	}
	report := object{
		"curve": curve, "decisions": 864, "engineVersion": "fixture",
		"assumptions": object{"source": "lighter", "feeBps": 0, "slippageBps": 2, "spreadBps": 2, "fundingComplete": true},
	}
	hashes := object{}
	for index, name := range []string{"datasetHash", "experimentHash", "resultHash"} {
		hashes[name] = fmt.Sprintf("%064x", index+1)
	}
	maps.Copy(report, hashes)
	return report
}
