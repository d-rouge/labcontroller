package web

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"unicode/utf8"
)

const maxLoginBodySize = 4 << 10

func readLoginBody(w http.ResponseWriter, r *http.Request) int {
	if r.ContentLength > maxLoginBodySize {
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
	limited := http.MaxBytesReader(w, r.Body, maxLoginBodySize)
	raw, err := io.ReadAll(limited)
	closeErr := limited.Close()
	var oversized *http.MaxBytesError
	if errors.As(err, &oversized) {
		return http.StatusRequestEntityTooLarge
	}
	if err != nil || closeErr != nil || !unambiguousLoginJSON(raw) {
		return http.StatusBadRequest
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	return 0
}

func unambiguousLoginJSON(raw []byte) bool {
	if !utf8.Valid(raw) {
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	start, err := dec.Token()
	if err != nil || start != json.Delim('{') {
		return false
	}
	seen := make(map[string]bool, 2)
	for dec.More() {
		token, err := dec.Token()
		key, keyOK := token.(string)
		if err != nil || !keyOK || (key != "username" && key != "password") || seen[key] {
			return false
		}
		value, err := dec.Token()
		if _, ok := value.(string); err != nil || !ok {
			return false
		}
		seen[key] = true
	}
	end, err := dec.Token()
	if err != nil || end != json.Delim('}') {
		return false
	}
	_, err = dec.Token()
	return errors.Is(err, io.EOF)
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
