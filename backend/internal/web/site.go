package web

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/d-rouge/labcontroller/internal/assistant"
)

// browserSections are the areas of the SPA whose paths, at any depth, load the application.
var browserSections = []string{"/dashboard", "/bots", "/portfolio", "/analysis", "/backtests", "/journal", "/exchange-accounts", "/assistant"}

func browserRoute(target string) bool {
	if path.Clean(target) != target {
		return false
	}
	return target == "/" || target == "/login" || slices.ContainsFunc(browserSections, func(section string) bool {
		return target == section || strings.HasPrefix(target, section+"/")
	})
}

func Site(api http.Handler, spaDir string) (http.Handler, error) {
	var assets http.Handler
	var index []byte
	if spaDir != "" {
		var err error
		index, err = os.ReadFile(path.Join(spaDir, "index.html"))
		if err != nil {
			return nil, fmt.Errorf("read built SPA entry point: %w", err)
		}
		assets = http.FileServerFS(os.DirFS(spaDir))
	}
	policy := "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; font-src 'self'; " +
		"connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Request-ID", newRequestID())
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
			limit := 12 * time.Second
			if r.URL.Path == assistantQuestionPath {
				limit = assistant.AnswerTimeout + answerMargin
			}
			ctx, cancel := context.WithTimeout(r.Context(), limit)
			defer cancel()
			api.ServeHTTP(w, r.WithContext(ctx))
			return
		}
		if index == nil || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Security-Policy", policy)
		switch {
		case strings.HasPrefix(r.URL.Path, "/assets/") && path.Clean(r.URL.Path) == r.URL.Path &&
			!strings.Contains(strings.TrimPrefix(r.URL.Path, "/assets/"), "/"):
			assets.ServeHTTP(w, r)
		case browserRoute(r.URL.Path):
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			// ServeContent handles HEAD and checks writes through the net/http writer.
			http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(index))
		default:
			http.NotFound(w, r)
		}
	}), nil
}

func newRequestID() string {
	var bytes [16]byte
	_, _ = rand.Read(bytes[:])
	return hex.EncodeToString(bytes[:])
}
