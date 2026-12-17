package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
