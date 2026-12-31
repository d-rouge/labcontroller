package web

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"unicode/utf8"
)

const (
	maxJSONBodySize = 16 << 10
	// A note can hold 10,000 characters of up to four bytes.
	maxJournalBodySize = 64 << 10
	maxJSONDepth       = 8
)

// readJSONBody bounds and checks the body, then restores it for the contract validator.
// It returns the HTTP status of the rejection, or zero.
func readJSONBody(w http.ResponseWriter, r *http.Request, limit int64, valid func([]byte) bool) int {
	if r.ContentLength > limit {
		return http.StatusRequestEntityTooLarge
	}
	contentType := r.Header.Values("Content-Type")
	if len(contentType) != 1 || r.Header.Get("Content-Encoding") != "" {
		return http.StatusUnsupportedMediaType
	}
	kind, _, err := mime.ParseMediaType(contentType[0])
	if err != nil || kind != "application/json" {
		return http.StatusUnsupportedMediaType
	}
	limited := http.MaxBytesReader(w, r.Body, limit)
	raw, err := io.ReadAll(limited)
	closeErr := limited.Close()
	var oversized *http.MaxBytesError
	if errors.As(err, &oversized) {
		return http.StatusRequestEntityTooLarge
	}
	if err != nil || closeErr != nil || !valid(raw) {
		return http.StatusBadRequest
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	return 0
}

// unambiguousJSON accepts one JSON value whose objects have no duplicate keys, also ignoring case.
func unambiguousJSON(raw []byte) bool {
	if !utf8.Valid(raw) {
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if !unambiguousValue(dec, 0) {
		return false
	}
	_, err := dec.Token()
	return errors.Is(err, io.EOF)
}

func unambiguousValue(dec *json.Decoder, depth int) bool {
	token, err := dec.Token()
	if err != nil {
		return false
	}
	start, container := token.(json.Delim)
	if !container {
		return true
	}
	if depth == maxJSONDepth || (start != '{' && start != '[') {
		return false
	}
	seen := make(map[string]bool)
	for dec.More() {
		if start == '{' {
			token, err := dec.Token()
			key, ok := token.(string)
			key = strings.ToLower(key)
			if err != nil || !ok || seen[key] {
				return false
			}
			seen[key] = true
		}
		if !unambiguousValue(dec, depth+1) {
			return false
		}
	}
	_, err = dec.Token()
	return err == nil
}

func (s *api) rejectedBody(w http.ResponseWriter, status int) {
	code := "invalid_request"
	switch status {
	case http.StatusUnsupportedMediaType:
		code = "unsupported_media_type"
	case http.StatusRequestEntityTooLarge:
		code = "body_too_large"
	}
	s.problem(w, status, code)
}
