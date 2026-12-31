package bots

import "testing"

func TestStrategyValidate(t *testing.T) {
	for _, test := range []struct {
		name         string
		entry, trend string
		fast, slow   int
		valid        bool
	}{
		{"longer multiple", "5m", "15m", 20, 50, true},
		{"same timeframe", "5m", "5m", 20, 50, false},
		{"shorter trend", "1h", "15m", 20, 50, false},
		{"unknown timeframe", "2m", "1h", 20, 50, false},
		{"equal periods", "5m", "15m", 20, 20, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := Strategy{EntryTimeframe: test.entry, TrendTimeframe: test.trend, FastPeriod: test.fast, SlowPeriod: test.slow}
			if err := s.Validate(); (err == nil) != test.valid {
				t.Fatalf("Validate() = %v, want valid %v", err, test.valid)
			}
		})
	}
}
