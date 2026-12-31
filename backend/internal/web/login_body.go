package web

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"unicode/utf8"
)

const maxLoginBodySize = 4 << 10

func readLoginBody(w http.ResponseWriter, r *http.Request) int {
	return readJSONBody(w, r, maxLoginBodySize, unambiguousLoginJSON)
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
