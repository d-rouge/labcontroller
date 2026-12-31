package journal

import (
	"errors"
	"slices"
	"testing"
	"time"
)

func TestNormalize(t *testing.T) {
	day := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	given := []string{"Errore", "BTC", "errore"}
	content, err := Content{Day: day, Tags: given}.Normalize()
	if err != nil || !slices.Equal(content.Tags, []string{"errore", "btc"}) {
		t.Fatalf("tags: %v %v", content.Tags, err)
	}
	if given[0] != "Errore" {
		t.Fatal("changed the caller's tags")
	}
	for _, year := range []int{0, 26, 1999, 2100} {
		if _, err := (Content{Day: day.AddDate(year-day.Year(), 0, 0)}).Normalize(); !errors.Is(err, ErrInvalidDay) {
			t.Errorf("year %d: %v", year, err)
		}
	}
}
