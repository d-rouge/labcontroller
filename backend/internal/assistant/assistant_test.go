package assistant

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"
)

type silent struct{}

func (silent) Name() string  { return "silent" }
func (silent) Model() string { return "none" }
func (silent) Answer(context.Context, Request) (string, Usage, error) {
	return "", Usage{}, ErrIncomplete
}

func TestReserveLimitsEachAccount(t *testing.T) {
	helper, err := New(silent{}, 2)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 31, 23, 59, 0, 0, time.UTC)
	helper.now = func() time.Time { return now }

	release, err := helper.Reserve("a")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := helper.Reserve("a"); !errors.Is(err, ErrBusy) {
		t.Fatalf("second question at once: %v", err)
	}
	release()
	second, err := helper.Reserve("a")
	if err != nil {
		t.Fatal(err)
	}
	second()
	if _, err := helper.Reserve("a"); !errors.Is(err, ErrDailyLimit) || helper.Remaining("a") != 0 {
		t.Fatalf("third question: %v", err)
	}
	if helper.Remaining("b") != 2 {
		t.Fatal("an account uses the questions of another one")
	}
	now = now.Add(2 * time.Minute)
	if helper.Remaining("a") != 2 {
		t.Fatal("a new day does not renew the questions")
	}

	for i := range parallelAnswers {
		if _, err := helper.Reserve(strconv.Itoa(i)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := helper.Reserve("late"); !errors.Is(err, ErrOverloaded) || helper.Remaining("late") != 2 {
		t.Fatalf("too many accounts at once: %v", err)
	}
}
