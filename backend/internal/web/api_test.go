package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSameOrigin(t *testing.T) {
	const origin = "https://panel.example"
	for _, test := range []struct {
		name    string
		origins []string
		referer string
		want    bool
	}{
		{name: "origin", origins: []string{origin}, want: true},
		{name: "origin is authoritative", origins: []string{origin}, referer: "https://other.example/", want: true},
		{name: "parsed referer", referer: origin + "/login", want: true},
		{name: "missing"},
		{name: "null", origins: []string{"null"}, referer: origin + "/"},
		{name: "duplicates", origins: []string{origin, origin}},
		{name: "different port", origins: []string{origin + ":443"}},
		{name: "userinfo", referer: "https://other.example@panel.example/"},
		{name: "prefix collision", referer: "https://panel.example.other.example/login"},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, origin+"/api/auth/logout", nil)
			for _, value := range test.origins {
				r.Header.Add("Origin", value)
			}
			if test.referer != "" {
				r.Header.Set("Referer", test.referer)
			}
			if got := sameOrigin(r, origin); got != test.want {
				t.Fatalf("sameOrigin() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestProductionCookie(t *testing.T) {
	s := api{secureCookies: true}
	header := http.Header{"Set-Cookie": {*s.cookie("__Host-lc_session", "fixture", time.Minute)}}
	cookies := (&http.Response{Header: header}).Cookies()
	if len(cookies) != 1 {
		t.Fatal("expected one session cookie")
	}
	c := cookies[0]
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Domain != "" || c.Path != "/" || c.MaxAge != 60 {
		t.Fatal("unsafe session cookie settings")
	}
}

func FuzzLoginJSON(f *testing.F) {
	for _, raw := range []string{
		`{"username":"operator","password":"example"}`,
		`{"username":"operator","username":"other"}`,
		`{"username":"operator","Password":"example"}`,
		`{"passw\u006frd":"one","password":"two"}`,
		`{"password":null}`, `{"password":{"nested":true}}`, `{} {}`, "\xff",
	} {
		f.Add(raw)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		if !unambiguousLoginJSON([]byte(raw)) {
			return
		}
		var fields map[string]string
		if err := json.Unmarshal([]byte(raw), &fields); err != nil || len(fields) > 2 {
			t.Fatalf("accepted malformed login body: %v", err)
		}
		if unambiguousLoginJSON([]byte(raw + " {}")) {
			t.Fatal("accepted a trailing JSON value")
		}
	})
}

func TestUnambiguousJSON(t *testing.T) {
	for raw, want := range map[string]bool{
		`{"a":{"b":[1,{"c":null}]},"d":"x"}`: true,
		`{"a":1,"a":2}`:                      false,
		`{"a":{"b":1,"B":2}}`:                false,
		`[{"a":1},{"a":1}]`:                  true,
		`{"a":1} {}`:                         false,
		`{"a":`:                              false,
		``:                                   false,
		"\"\xff\"":                           false,
		strings.Repeat("[", 9) + strings.Repeat("]", 9): false,
	} {
		if got := unambiguousJSON([]byte(raw)); got != want {
			t.Errorf("unambiguousJSON(%q) = %v, want %v", raw, got, want)
		}
	}
}

func FuzzRequestJSON(f *testing.F) {
	for _, raw := range []string{`{"a":{"b":[1]}}`, `{"a":1,"A":2}`, `[[[[[[[[[1]]]]]]]]]`, `{} {}`, "\xff"} {
		f.Add(raw)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		if !unambiguousJSON([]byte(raw)) {
			return
		}
		if !json.Valid([]byte(raw)) {
			t.Fatal("accepted malformed JSON")
		}
		if unambiguousJSON([]byte(raw + " {}")) {
			t.Fatal("accepted a trailing JSON value")
		}
	})
}

func TestBrowserRoute(t *testing.T) {
	for target, want := range map[string]bool{
		"/": true, "/login": true, "/dashboard": true, "/bots": true, "/bots/new": true, "/bots/an-id": true, "/portfolio": true, "/analysis": true,
		"/botsy": false, "/login/other": false, "/bots/": false, "/bots/../etc": false, "/robots.txt": false,
	} {
		if got := browserRoute(target); got != want {
			t.Errorf("browserRoute(%q) = %v, want %v", target, got, want)
		}
	}
}
