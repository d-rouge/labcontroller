package controllertest

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"
)

// UnapprovedKey is a private key of a wallet that no account approved. The fake accepts any other.
var UnapprovedKey = strings.Repeat("0", 63) + "1"

type account struct {
	owner string
	view  object
	keys  []*key
}

// key keeps only the public address of the wallet. The secret is dropped like in the real controller's answers.
type key struct{ id, label, address string }

// SetPaperOnly makes the fake refuse everything about exchanges.
func (f *Fake) SetPaperOnly(paperOnly bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.paperOnly = paperOnly
}

func (f *Fake) serveAccounts(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/owners/{owner}/accounts", func(w http.ResponseWriter, r *http.Request) {
		items := []object{}
		for _, a := range f.accounts {
			if a.owner == r.PathValue("owner") && !f.paperOnly {
				items = append(items, f.accountView(a))
			}
		}
		answer(w, object{"enabled": !f.paperOnly, "items": items})
	})
	mux.HandleFunc("POST /v1/owners/{owner}/accounts", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name    string `json:"name"`
			Venue   string `json:"venue"`
			Network string `json:"network"`
			Address string `json:"address"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			refuse(w, http.StatusBadRequest, "invalid_request")
			return
		}
		if f.paperOnly {
			refuse(w, http.StatusConflict, "exchange_disabled")
			return
		}
		address, owner := strings.ToLower(body.Address), r.PathValue("owner")
		if slices.ContainsFunc(f.accounts, func(a *account) bool { return a.owner == owner && a.view["address"] == address }) {
			refuse(w, http.StatusConflict, "account_exists")
			return
		}
		a := &account{owner: owner, view: object{
			"accountId": newID(), "name": body.Name, "venue": body.Venue, "network": body.Network, "address": address, "createdAt": time.Now().UTC(),
		}}
		f.accounts = append(f.accounts, a)
		answer(w, f.accountView(a))
	})
	owned := func(pattern string, handle func(http.ResponseWriter, *http.Request, *account)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if a := f.account(r.PathValue("owner"), r.PathValue("account")); a != nil {
				handle(w, r, a)
				return
			}
			refuse(w, http.StatusNotFound, "account_not_found")
		})
	}
	owned("DELETE /v1/owners/{owner}/accounts/{account}", func(w http.ResponseWriter, _ *http.Request, a *account) {
		for _, b := range f.bots {
			if b.settings.Exchange != nil && b.settings.Exchange.AccountID == a.view["accountId"] {
				refuse(w, http.StatusConflict, "account_in_use")
				return
			}
		}
		f.accounts = slices.DeleteFunc(f.accounts, func(other *account) bool { return other == a })
		answer(w, object{})
	})
	owned("POST /v1/owners/{owner}/accounts/{account}/keys", func(w http.ResponseWriter, r *http.Request, a *account) {
		var body struct {
			Label  string `json:"label"`
			Secret string `json:"secret"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			refuse(w, http.StatusBadRequest, "invalid_request")
			return
		}
		secret := strings.ToLower(strings.TrimPrefix(body.Secret, "0x"))
		if secret == UnapprovedKey {
			refuse(w, http.StatusBadRequest, "key_not_authorized")
			return
		}
		digest := sha256.Sum256([]byte(secret))
		k := &key{id: newID(), label: body.Label, address: "0x" + hex.EncodeToString(digest[:20])}
		for _, other := range f.accounts {
			if slices.ContainsFunc(other.keys, func(known *key) bool { return known.address == k.address }) {
				refuse(w, http.StatusConflict, "key_exists")
				return
			}
		}
		a.keys = append(a.keys, k)
		answer(w, f.keyView(k))
	})
	owned("DELETE /v1/owners/{owner}/accounts/{account}/keys/{key}", func(w http.ResponseWriter, r *http.Request, a *account) {
		index := slices.IndexFunc(a.keys, func(k *key) bool { return k.id == r.PathValue("key") })
		if index < 0 {
			refuse(w, http.StatusNotFound, "key_not_found")
			return
		}
		if f.user(a.keys[index].id) != nil {
			refuse(w, http.StatusConflict, "key_in_use")
			return
		}
		a.keys = slices.Delete(a.keys, index, index+1)
		answer(w, object{})
	})
}

func (f *Fake) account(owner, id string) *account {
	for _, a := range f.accounts {
		if a.owner == owner && a.view["accountId"] == id {
			return a
		}
	}
	return nil
}

// user is the active bot that signs with a key.
func (f *Fake) user(keyID string) *bot {
	for _, b := range f.bots {
		if b.settings.Exchange != nil && b.settings.Exchange.KeyID == keyID && b.state != "stopped" {
			return b
		}
	}
	return nil
}

func (f *Fake) checkExchange(b *bot) (int, string) {
	exchange := b.settings.Exchange
	if f.paperOnly {
		return http.StatusConflict, "exchange_disabled"
	}
	if exchange == nil {
		return http.StatusBadRequest, "invalid_settings"
	}
	a := f.account(b.owner, exchange.AccountID)
	if a == nil {
		return http.StatusNotFound, "account_not_found"
	}
	if !slices.ContainsFunc(a.keys, func(k *key) bool { return k.id == exchange.KeyID }) {
		return http.StatusNotFound, "key_not_found"
	}
	if other := f.user(exchange.KeyID); other != nil && other.id != b.id {
		return http.StatusConflict, "key_in_use"
	}
	for _, other := range f.bots {
		if other.id != b.id && other.state != "stopped" && other.settings.Exchange != nil &&
			other.settings.Exchange.AccountID == exchange.AccountID && other.settings.Market == b.settings.Market {
			return http.StatusConflict, "market_in_use"
		}
	}
	return 0, ""
}

func (f *Fake) accountView(a *account) object {
	keys := []object{}
	for _, k := range a.keys {
		keys = append(keys, f.keyView(k))
	}
	view := object{"keys": keys}
	for name, value := range a.view {
		view[name] = value
	}
	return view
}

func (f *Fake) keyView(k *key) object {
	view := object{"keyId": k.id, "label": k.label, "agentAddress": k.address, "createdAt": time.Now().UTC(), "usedByBot": nil}
	if b := f.user(k.id); b != nil {
		view["usedByBot"] = b.id
	}
	return view
}

func newID() string {
	id := make([]byte, 16)
	_, _ = rand.Read(id) // never fails
	return hex.EncodeToString(id)
}
