// Package bots holds the bot configurations that users own.
package bots

import (
	"errors"
	"time"
)

// ErrInvalidStrategy reports strategy settings that the execution engine would refuse.
var ErrInvalidStrategy = errors.New("invalid strategy settings")

// ErrInvalidRisk reports risk limits that the execution engine would refuse.
var ErrInvalidRisk = errors.New("invalid risk limits")

// ErrInvalidExchange reports an exchange account that is missing for a testnet bot or present for a paper one.
var ErrInvalidExchange = errors.New("invalid exchange account")

// Testnet is the mode of the bots that trade on the test network of an exchange.
const Testnet = "testnet"

// Bot is a saved configuration. Its ID also identifies the bot in the execution plane.
type Bot struct {
	ID, OwnerID          string
	Revision             int64
	Settings             Settings
	CreatedAt, UpdatedAt time.Time
}

// Settings are the fields the owner can change. CapitalUSD is an exact decimal string.
type Settings struct {
	Name, Mode, Market, CapitalUSD string
	// Exchange is nil for paper bots.
	Exchange *Exchange
	Strategy Strategy
	Risk     Risk
}

// Exchange names an account and a key that only the bot controller holds.
type Exchange struct{ AccountID, KeyID string }

// Validate checks the rule between the mode and the account. The API contract bounds each field.
func (s Settings) Validate() error {
	if (s.Mode == Testnet) != (s.Exchange != nil) {
		return ErrInvalidExchange
	}
	return nil
}

// Risk is stored as JSON, so its tags are a persistence format. Losses are fractions, such as 0.005 for 0.5%.
type Risk struct {
	RiskPerTrade   float64 `json:"riskPerTrade"`
	MaxDailyLoss   float64 `json:"maxDailyLoss"`
	MaxDrawdown    float64 `json:"maxDrawdown"`
	MaxDailyTrades int     `json:"maxDailyTrades"`
	Leverage       int     `json:"leverage"`
}

// Validate checks the rule between fields. The API contract bounds each field.
func (r Risk) Validate() error {
	if r.RiskPerTrade > r.MaxDailyLoss {
		return ErrInvalidRisk
	}
	return nil
}

// Strategy is stored as JSON, so its tags are a persistence format.
type Strategy struct {
	Kind            string   `json:"kind"`
	EntryTimeframe  string   `json:"entryTimeframe"`
	TrendTimeframe  string   `json:"trendTimeframe"`
	FastPeriod      int      `json:"fastPeriod"`
	SlowPeriod      int      `json:"slowPeriod"`
	SignalPeriod    int      `json:"signalPeriod"`
	ATRPeriod       int      `json:"atrPeriod"`
	StopATRMultiple float64  `json:"stopAtrMultiple"`
	TakeProfitR     *float64 `json:"takeProfitR,omitempty"`
}

var timeframeMinutes = map[string]int{
	"1m": 1, "5m": 5, "15m": 15, "30m": 30, "1h": 60, "4h": 240, "1d": 1440,
}

// Validate checks the rules between fields. The API contract bounds each field.
func (s Strategy) Validate() error {
	entry, trend := timeframeMinutes[s.EntryTimeframe], timeframeMinutes[s.TrendTimeframe]
	if entry == 0 || trend <= entry || trend%entry != 0 || s.SlowPeriod <= s.FastPeriod {
		return ErrInvalidStrategy
	}
	return nil
}
