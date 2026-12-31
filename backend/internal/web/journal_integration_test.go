//go:build integration

package web

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/d-rouge/labcontroller/internal/contract"
)

const noteJSON = `{"day":"2026-12-30","title":"Ingresso anticipato","text":"Riga uno\nRiga due","tags":["Disciplina"]}`

func note(t *testing.T, day, title, text string, tags []string, botID string) string {
	t.Helper()
	fields := map[string]any{"day": day, "title": title, "text": text, "tags": tags}
	if botID != "" {
		fields["botId"] = botID
	}
	raw, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func titles(list contract.JournalPage) string {
	names := make([]string, 0, len(list.Items))
	for _, item := range list.Items {
		names = append(names, item.Title)
	}
	return strings.Join(names, ",")
}

func TestJournalBelongsToItsOwner(t *testing.T) {
	h := setup(t)
	operator, analyst, admin := h.login(t, "operator"), h.login(t, "analyst"), h.admin(t)
	entry := decode[contract.JournalEntry](t, h.send("POST", "/api/journal/entries", noteJSON, operator), 201)
	if entry.Revision != 1 || entry.Day.String() != "2026-12-30" || entry.Text != "Riga uno\nRiga due" ||
		len(entry.Tags) != 1 || entry.Tags[0] != "disciplina" || entry.Bot != nil {
		t.Fatalf("created note: %+v", entry)
	}
	target := "/api/journal/entries/" + entry.Id
	update := `{"revision":1,"content":` + strings.Replace(noteJSON, "Ingresso anticipato", "Corretta", 1) + `}`

	// Knowing the ID must not help another account, whatever its role.
	for name, other := range map[string]*http.Cookie{"user": analyst, "admin": admin} {
		assertProblem(t, h.send("GET", target, "", other), 404, "journal_entry_not_found")
		assertProblem(t, h.send("PUT", target, update, other), 404, "journal_entry_not_found")
		assertProblem(t, h.send("DELETE", target, "", other), 404, "journal_entry_not_found")
		for _, query := range []string{"", "?after=" + entry.Id, "?text=ingresso", "?tag=disciplina"} {
			if list := decode[contract.JournalPage](t, h.send("GET", "/api/journal/entries"+query, "", other), 200); len(list.Items) != 0 {
				t.Fatalf("%s listed another account's notes with %q", name, query)
			}
		}
	}
	assertProblem(t, h.call("GET", target, ""), 401, "session_required")
	assertProblem(t, h.call("DELETE", target, "https://cross-origin.example", operator), 403, "untrusted_origin")

	updated := decode[contract.JournalEntry](t, h.send("PUT", target, update, operator), 200)
	if updated.Revision != 2 || updated.Title != "Corretta" {
		t.Fatalf("updated note: %+v", updated)
	}
	assertProblem(t, h.send("PUT", target, update, operator), 409, "revision_conflict")
	if response := h.send("DELETE", target, "", operator); response.StatusCode != 204 {
		t.Fatalf("delete: %d", response.StatusCode)
	}
	assertProblem(t, h.send("DELETE", target, "", operator), 404, "journal_entry_not_found")
	assertProblem(t, h.send("PUT", target, update, operator), 404, "journal_entry_not_found")
}

func TestJournalNotesReferToOwnBots(t *testing.T) {
	h := setup(t)
	operator, analyst := h.login(t, "operator"), h.login(t, "analyst")
	own := decode[contract.Bot](t, h.send("POST", "/api/bots", botJSON, operator), 201)
	foreign := decode[contract.Bot](t, h.send("POST", "/api/bots", botJSON, analyst), 201)

	entry := decode[contract.JournalEntry](t, h.send("POST", "/api/journal/entries", note(t, "2026-12-30", "Bot", "", []string{}, own.Id), operator), 201)
	if entry.Bot == nil || entry.Bot.Id != own.Id || entry.Bot.Name != own.Settings.Name {
		t.Fatalf("linked bot: %+v", entry.Bot)
	}
	// A foreign bot and a missing one must look the same.
	for _, id := range []string{foreign.Id, strings.Repeat("0", 32)} {
		body := note(t, "2026-12-30", "Bot", "", []string{}, id)
		assertProblem(t, h.send("POST", "/api/journal/entries", body, operator), 400, "invalid_bot")
		assertProblem(t, h.send("PUT", "/api/journal/entries/"+entry.Id, `{"revision":1,"content":`+body+`}`, operator), 400, "invalid_bot")
	}
	if _, err := h.db.Exec(t.Context(), `DELETE FROM lab_bots WHERE id=$1`, own.Id); err != nil {
		t.Fatal(err)
	}
	if kept := decode[contract.JournalEntry](t, h.send("GET", "/api/journal/entries/"+entry.Id, "", operator), 200); kept.Bot != nil {
		t.Fatalf("note still refers to a removed bot: %+v", kept.Bot)
	}
}

func TestJournalNotesReferToTrades(t *testing.T) {
	h := setup(t)
	operator := h.login(t, "operator")
	first := decode[contract.Bot](t, h.send("POST", "/api/bots", botJSON, operator), 201)
	second := decode[contract.Bot](t, h.send("POST", "/api/bots", botJSON, operator), 201)
	const trade = "BTC-PERP:1800002700000:LONG"
	about := func(title, botID, tradeID string) string {
		return strings.Replace(note(t, "2026-12-30", title, "", []string{}, botID), "{", `{"tradeId":"`+tradeID+`",`, 1)
	}
	entry := decode[contract.JournalEntry](t, h.send("POST", "/api/journal/entries", about("Primo bot", first.Id, trade), operator), 201)
	if entry.TradeId == nil || *entry.TradeId != trade {
		t.Fatalf("linked trade: %v", entry.TradeId)
	}
	// Another bot can use the same trade ID.
	decode[contract.JournalEntry](t, h.send("POST", "/api/journal/entries", about("Secondo bot", second.Id, trade), operator), 201)
	decode[contract.JournalEntry](t, h.send("POST", "/api/journal/entries", note(t, "2026-12-30", "Senza operazione", "", []string{}, first.Id), operator), 201)
	query := "/api/journal/entries?botId=" + first.Id + "&tradeId=" + url.QueryEscape(trade)
	list := decode[contract.JournalPage](t, h.send("GET", query, "", operator), 200)
	if titles(list) != "Primo bot" || list.Items[0].TradeId == nil || *list.Items[0].TradeId != trade {
		t.Fatalf("notes about the trade: %+v", list)
	}
	assertProblem(t, h.send("POST", "/api/journal/entries", about("Senza bot", "", trade), operator), 400, "invalid_trade")
	assertProblem(t, h.send("POST", "/api/journal/entries", about("Spazio", first.Id, "a b"), operator), 400, "invalid_request")

	target := "/api/journal/entries/" + entry.Id
	if _, err := h.db.Exec(t.Context(), `DELETE FROM lab_bots WHERE id=$1`, first.Id); err != nil {
		t.Fatal(err)
	}
	if kept := decode[contract.JournalEntry](t, h.send("GET", target, "", operator), 200); kept.Bot != nil || kept.TradeId != nil {
		t.Fatalf("note still refers to a removed bot: %+v", kept)
	}
}

func TestJournalFilters(t *testing.T) {
	h := setup(t)
	operator := h.login(t, "operator")
	bot := decode[contract.Bot](t, h.send("POST", "/api/bots", botJSON, operator), 201)
	for _, body := range []string{
		note(t, "2026-12-01", "Vecchia", "Rischio al 100% del piano", []string{"piano"}, ""),
		note(t, "2026-12-20", "Prima", "", []string{"piano", "btc"}, bot.Id),
		note(t, "2026-12-20", "Seconda", strings.Repeat("è", 300), []string{}, bot.Id),
		note(t, "2026-12-31", "Ultima", "", []string{"btc"}, ""),
	} {
		decode[contract.JournalEntry](t, h.send("POST", "/api/journal/entries", body, operator), 201)
	}
	for _, test := range []struct{ name, query, want string }{
		{"all, newest day first", "", "Ultima,Seconda,Prima,Vecchia"},
		{"title ignoring case", "text=" + url.QueryEscape("ULTIMA"), "Ultima"},
		{"text with a wildcard character", "text=" + url.QueryEscape("100%"), "Vecchia"},
		{"wildcards are literal", "text=" + url.QueryEscape("10_%"), ""},
		{"tag ignoring case", "tag=BTC", "Ultima,Prima"},
		{"bot", "botId=" + bot.Id, "Seconda,Prima"},
		{"inclusive range", "from=2026-12-20&to=2026-12-31", "Ultima,Seconda,Prima"},
		{"combined", "tag=btc&to=2026-12-30&botId=" + bot.Id, "Prima"},
	} {
		list := decode[contract.JournalPage](t, h.send("GET", "/api/journal/entries?"+test.query, "", operator), 200)
		if got := titles(list); got != test.want || list.Next != nil {
			t.Errorf("%s: got %q, want %q", test.name, got, test.want)
		}
	}
	first := decode[contract.JournalPage](t, h.send("GET", "/api/journal/entries?limit=2", "", operator), 200)
	if titles(first) != "Ultima,Seconda" || first.Next == nil || first.Items[1].Excerpt != strings.Repeat("è", 280) {
		t.Fatalf("first page: %+v", first)
	}
	rest := decode[contract.JournalPage](t, h.send("GET", "/api/journal/entries?limit=2&after="+*first.Next, "", operator), 200)
	if titles(rest) != "Prima,Vecchia" || rest.Next != nil {
		t.Fatalf("second page: %+v", rest)
	}
	for _, query := range []string{"from=31-12-2026", "from=2026-02-30", "botId=x", "text=", "tag=a,b", "limit=101"} {
		assertProblem(t, h.send("GET", "/api/journal/entries?"+query, "", operator), 400, "invalid_request")
	}
}

func TestJournalValidation(t *testing.T) {
	h := setup(t)
	operator := h.login(t, "operator")
	for _, test := range []struct{ old, new, code string }{
		{`"2026-12-30"`, `"2026-02-30"`, "invalid_request"},
		{`"2026-12-30"`, `"0026-12-30"`, "invalid_day"},
		{`"Ingresso anticipato"`, `""`, "invalid_request"},
		{`"Ingresso anticipato"`, `"due\nrighe"`, "invalid_request"},
		{`"Ingresso anticipato"`, `"` + strings.Repeat("a", 121) + `"`, "invalid_request"},
		{`Riga due`, `nul\u0000`, "invalid_request"},
		{`Riga due`, strings.Repeat("a", 10000), "invalid_request"},
		{`["Disciplina"]`, `["a","b","c","d","e","f","g","h","i","j","k"]`, "invalid_request"},
		{`["Disciplina"]`, `["due,parti"]`, "invalid_request"},
		{`["Disciplina"]`, `["x"],"ownerId":"x"`, "invalid_request"},
		{`["Disciplina"]`, `["x"],"botId":""`, "invalid_request"},
	} {
		if !strings.Contains(noteJSON, test.old) {
			t.Fatalf("fixture lacks %s", test.old)
		}
		assertProblem(t, h.send("POST", "/api/journal/entries", strings.Replace(noteJSON, test.old, test.new, 1), operator), 400, test.code)
	}
	assertProblem(t, h.send("POST", "/api/journal/entries", strings.Repeat(" ", maxJournalBodySize+1), operator), 413, "body_too_large")
	if list := decode[contract.JournalPage](t, h.send("GET", "/api/journal/entries", "", operator), 200); len(list.Items) != 0 {
		t.Fatal("a rejected note was saved")
	}
	// The longest text must fit in the request limit, even when every character takes four bytes.
	longest := note(t, "2026-12-30", "Lunga", strings.Repeat("\U0001F4C8", 5000), []string{}, "")
	decode[contract.JournalEntry](t, h.send("POST", "/api/journal/entries", longest, operator), 201)
}
