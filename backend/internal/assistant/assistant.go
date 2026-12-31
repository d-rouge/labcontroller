// Package assistant answers questions of a user through an external AI service. It holds what does not depend on the
// service: what the assistant is told, how much it may be used, and the interface that each service implements.
package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"
)

// AnswerTimeout bounds a whole answer, with every call to the service and every read of data in between.
const AnswerTimeout = 110 * time.Second

const (
	// MaxDailyQuestions keeps a mistyped limit from removing the limit.
	MaxDailyQuestions = 1000
	parallelAnswers   = 4
)

// Reasons to refuse a question before anything is sent.
var (
	ErrBusy       = errors.New("another question of the account is running")
	ErrOverloaded = errors.New("too many questions are running")
	ErrDailyLimit = errors.New("daily questions used up")
)

// Outcomes of a provider that give no answer. Any other error means that the service cannot be used now.
var (
	ErrRefused    = errors.New("the AI service declined to answer")
	ErrIncomplete = errors.New("the AI service gave no complete answer")
)

// Exchange is an earlier question of the conversation with its answer.
type Exchange struct{ Question, Answer string }

// Tool lets the model read data. Run receives JSON written by the model, which it must validate.
// Its error is shown to the model, so it must hold nothing private to the server.
type Tool struct {
	Name, Description string
	Parameters        map[string]Parameter
	Run               func(ctx context.Context, input json.RawMessage) (string, error)
}

// Parameter is a text parameter. Values lists the accepted ones, or is empty when any text is.
type Parameter struct {
	Description string
	Values      []string
	Required    bool
}

// Request is everything that a service receives.
type Request struct {
	Instructions string
	History      []Exchange
	Question     string
	Tools        []Tool
}

// Usage counts tokens, which is what services charge for. CacheRead and CacheWrite are not part of Input.
type Usage struct{ Input, CacheRead, CacheWrite, Output int64 }

// Provider is an AI service. Answer calls the tools one at a time, for as long as the model asks for them.
// It returns the usage also when it fails.
type Provider interface {
	Name() string
	Model() string
	Answer(ctx context.Context, request Request) (string, Usage, error)
}

// Assistant limits the use of a provider. The counts live in memory, so a restart clears them.
type Assistant struct {
	Provider
	daily int
	now   func() time.Time

	mu      sync.Mutex
	day     time.Time
	asked   map[string]int
	running map[string]bool
}

func New(provider Provider, dailyQuestions int) (*Assistant, error) {
	if provider == nil || dailyQuestions < 1 || dailyQuestions > MaxDailyQuestions {
		return nil, fmt.Errorf("the daily questions of the assistant must be between 1 and %d", MaxDailyQuestions)
	}
	return &Assistant{Provider: provider, daily: dailyQuestions, now: time.Now, asked: map[string]int{}, running: map[string]bool{}}, nil
}

// DailyQuestions is how many questions each account can ask per day in UTC.
func (a *Assistant) DailyQuestions() int { return a.daily }

// Remaining is how many questions the account can still ask today.
func (a *Assistant) Remaining(account string) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.startDay()
	return a.daily - a.asked[account]
}

// startDay forgets the counts of the previous day. The caller holds the lock.
func (a *Assistant) startDay() {
	if today := a.now().UTC().Truncate(24 * time.Hour); !today.Equal(a.day) {
		a.day = today
		clear(a.asked)
	}
}

// Reserve counts a question of the account, which stays counted even if it then fails: the service may charge for it anyway.
// The caller must call release when the answer is complete.
func (a *Assistant) Reserve(account string) (release func(), err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.startDay()
	switch {
	case a.running[account]:
		return nil, ErrBusy
	case a.asked[account] >= a.daily:
		return nil, ErrDailyLimit
	case len(a.running) >= parallelAnswers:
		return nil, ErrOverloaded
	}
	a.asked[account]++
	a.running[account] = true
	return func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		delete(a.running, account)
	}, nil
}
