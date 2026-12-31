package assistant

import (
	"errors"
	"strconv"
	"testing"
	"time"
)

func TestReserveLimitsEachAccount(t *testing.T) {
	helper := NewLimits()
	now := time.Date(2026, 12, 31, 23, 59, 0, 0, time.UTC)
	helper.now = func() time.Time { return now }

	release, err := helper.Reserve("a", 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := helper.Reserve("a", 2); !errors.Is(err, ErrBusy) {
		t.Fatalf("second question at once: %v", err)
	}
	release()
	second, err := helper.Reserve("a", 2)
	if err != nil {
		t.Fatal(err)
	}
	second()
	if _, err := helper.Reserve("a", 2); !errors.Is(err, ErrDailyLimit) || helper.Remaining("a", 2) != 0 {
		t.Fatalf("third question: %v", err)
	}
	if helper.Remaining("a", 1) != 0 || helper.Remaining("a", 3) != 1 {
		t.Fatal("a new limit does not count the questions already asked")
	}
	if helper.Remaining("b", 2) != 2 {
		t.Fatal("an account uses the questions of another one")
	}
	now = now.Add(2 * time.Minute)
	if helper.Remaining("a", 2) != 2 {
		t.Fatal("a new day does not renew the questions")
	}

	for i := range parallelAnswers {
		if _, err := helper.Reserve(strconv.Itoa(i), 2); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := helper.Reserve("late", 2); !errors.Is(err, ErrOverloaded) || helper.Remaining("late", 2) != 2 {
		t.Fatalf("too many accounts at once: %v", err)
	}
}
