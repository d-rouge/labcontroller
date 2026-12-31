package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"time"

	"github.com/d-rouge/labcontroller/internal/assistant"
	"github.com/d-rouge/labcontroller/internal/contract"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

const (
	assistantQuestionPath = "/api/assistant/questions"
	// A conversation holds up to 62,000 characters.
	maxQuestionBodySize = 256 << 10
	// The time to check the request and to send the answer.
	answerMargin = 10 * time.Second

	// Everything that is read is sent to the AI service, which charges for it.
	maxReadSize  = 64 << 10
	maxReadTotal = 200 << 10
	maxReads     = 16
)

func (s *api) GetAssistant(ctx context.Context, _ contract.GetAssistantRequestObject) (contract.GetAssistantResponseObject, error) {
	status := contract.GetAssistant200JSONResponse{}
	chosen, err := s.chosenService(ctx)
	if err != nil {
		return nil, s.storeError(ctx, err, "GetAssistant", "", "service_unavailable")
	}
	if chosen == nil {
		return status, nil
	}
	service := contract.AssistantService(chosen.ID)
	remaining := s.assistant.Limits.Remaining(currentSession(ctx).AccountID, chosen.daily)
	status.Enabled, status.Service, status.Provider, status.Model = true, &service, &chosen.Name, &chosen.model
	status.DailyQuestions, status.RemainingQuestions = &chosen.daily, &remaining
	return status, nil
}

// allowLongAnswers extends the write deadline of the server for the one operation that waits for an external service.
// It runs after the access checks.
func (s *api) allowLongAnswers(next contract.StrictHandlerFunc, operation string) contract.StrictHandlerFunc {
	if operation != "AskAssistant" {
		return next
	}
	return func(ctx context.Context, w http.ResponseWriter, r *http.Request, request any) (any, error) {
		deadline := time.Now().Add(assistant.AnswerTimeout + answerMargin)
		if err := http.NewResponseController(w).SetWriteDeadline(deadline); err != nil && !errors.Is(err, http.ErrNotSupported) {
			s.logger.Error("extend the deadline of a question", "cause", err.Error(), "requestId", requestID(ctx))
			return nil, apiError{http.StatusServiceUnavailable, "service_unavailable"}
		}
		return next(ctx, w, r, request)
	}
}

func (s *api) AskAssistant(ctx context.Context, req contract.AskAssistantRequestObject) (contract.AskAssistantResponseObject, error) {
	if req.Body == nil {
		return nil, apiError{http.StatusBadRequest, "invalid_request"}
	}
	chosen, err := s.chosenService(ctx)
	if err != nil {
		return nil, s.storeError(ctx, err, "AskAssistant", "", "service_unavailable")
	}
	if chosen == nil {
		return nil, apiError{http.StatusServiceUnavailable, "assistant_not_configured"}
	}
	// The user agreed to send the data to the company that the page named.
	if chosen.ID != string(req.Body.Service) || chosen.model != req.Body.Model {
		return nil, apiError{http.StatusConflict, "assistant_service_changed"}
	}
	provider, err := s.assistant.Services.Open(chosen.ID, chosen.key, chosen.model)
	if err != nil {
		s.logger.Error("open the AI service", "cause", err.Error(), "requestId", requestID(ctx))
		return nil, apiError{http.StatusServiceUnavailable, "assistant_unavailable"}
	}
	account := currentSession(ctx).AccountID
	release, err := s.assistant.Limits.Reserve(account, chosen.daily)
	if err != nil {
		failure := apiError{http.StatusTooManyRequests, "rate_limited"}
		switch {
		case errors.Is(err, assistant.ErrBusy):
			failure = apiError{http.StatusConflict, "assistant_busy"}
		case errors.Is(err, assistant.ErrDailyLimit):
			failure.code = "assistant_daily_limit"
		}
		s.record(ctx, "AskAssistant", "", failure.code)
		return nil, failure
	}
	defer release()

	ctx, cancel := context.WithTimeout(ctx, assistant.AnswerTimeout)
	defer cancel()
	reader := &assistantReader{api: s, numbers: map[string]int{}, sources: []contract.AssistantSource{}}
	history := make([]assistant.Exchange, 0, len(req.Body.History))
	for _, exchange := range req.Body.History {
		// The numbers of an earlier answer refer to sources that this question does not have.
		answer := sourceMark.ReplaceAllString(exchange.Answer, "")
		history = append(history, assistant.Exchange{Question: exchange.Question, Answer: answer})
	}
	started := time.Now()
	answer, usage, err := provider.Answer(ctx, assistant.Request{
		Instructions: assistant.Instructions(req.Body.IncludeJournal), History: history,
		Question: assistant.Dated(req.Body.Question, started), Tools: reader.tools(req.Body.IncludeJournal),
	})
	outcome := "succeeded"
	if err != nil {
		failure := answerError(err)
		outcome, err = failure.code, failure
	}
	s.record(ctx, "AskAssistant", "", outcome)
	s.logger.Info("assistant usage", "actorId", account, "service", chosen.ID, "model", chosen.model, "result", outcome,
		"inputTokens", usage.Input, "cacheReadTokens", usage.CacheRead, "cacheWriteTokens", usage.CacheWrite, "outputTokens", usage.Output,
		"reads", reader.reads, "milliseconds", time.Since(started).Milliseconds(), "requestId", requestID(ctx))
	if err != nil {
		return nil, err
	}
	return contract.AskAssistant200JSONResponse{
		Answer: knownMarks(answer, len(reader.sources)), Sources: reader.sources, RemainingQuestions: s.assistant.Limits.Remaining(account, chosen.daily),
	}, nil
}

func answerError(err error) apiError {
	switch {
	case errors.Is(err, assistant.ErrRefused):
		return apiError{http.StatusBadGateway, "assistant_refused"}
	case errors.Is(err, assistant.ErrIncomplete):
		return apiError{http.StatusBadGateway, "assistant_incomplete"}
	case errors.Is(err, assistant.ErrKeyRejected):
		return apiError{http.StatusServiceUnavailable, "assistant_key_rejected"}
	case errors.Is(err, context.DeadlineExceeded):
		return apiError{http.StatusGatewayTimeout, "assistant_timeout"}
	default:
		return apiError{http.StatusServiceUnavailable, "assistant_unavailable"}
	}
}

var sourceMark = regexp.MustCompile(` ?\[([0-9]{1,3})\]`)

// knownMarks removes the references to sources that were never read.
func knownMarks(answer string, sources int) string {
	return sourceMark.ReplaceAllStringFunc(answer, func(mark string) string {
		number, err := strconv.Atoi(sourceMark.FindStringSubmatch(mark)[1])
		if err != nil || number < 1 || number > sources {
			return ""
		}
		return mark
	})
}

// assistantReader reads for one question and keeps the list of what was read. The model calls one tool at a time.
type assistantReader struct {
	api         *api
	sources     []contract.AssistantSource
	numbers     map[string]int
	reads, size int
}

// toolError is what the model learns about a failed read.
type toolError string

func (e toolError) Error() string { return string(e) }

const (
	invalidInput = toolError("invalid_input: use only the described parameters, with values taken from other results")
	readLimit    = toolError("read_limit: no more data can be read for this question, answer with what you have and say what is missing")
	readTooLarge = toolError("result_too_large: ask for a shorter period, one bot or a filter")
)

type readInput = map[string]string

func (r *assistantReader) tools(journal bool) []assistant.Tool {
	botID := assistant.Parameter{Description: "ID of one bot, as returned by portfolio or bots."}
	oneBot := botID
	oneBot.Required = true
	day := func(which string) assistant.Parameter {
		return assistant.Parameter{Description: which + " day to include, as YYYY-MM-DD."}
	}
	tools := []assistant.Tool{
		r.tool("portfolio", "Current state of all the user's bots by mode: totals, and for each bot its state, capital, result and open position.",
			nil, contract.AssistantSourceKindPortfolio, func(readInput) string { return "/api/portfolio" }),
		r.tool("analysis", "Exact statistics of the trades closed in a period: totals, averages, drawdown, result by day, bot, market, direction and exit reason.",
			map[string]assistant.Parameter{
				"mode":   {Description: "Mode of the bots, as returned by portfolio.", Values: names(contract.BotModePaper, contract.BotModeTestnet), Required: true},
				"period": {Description: "Days up to today, or all.", Values: names(contract.N7d, contract.N30d, contract.N90d, contract.N365d, contract.All), Required: true},
				"botId":  botID,
			}, contract.AssistantSourceKindAnalysis, func(readInput) string { return "/api/analysis" }),
		r.tool("bots", "Saved configuration of the user's bots: market, strategy and risk limits.",
			map[string]assistant.Parameter{"after": {Description: "The next value of the previous page."}},
			contract.AssistantSourceKindBots, func(readInput) string { return "/api/bots" }),
		r.tool("trades", "Single trades of one bot with their executions, newest first, 50 at a time. For totals use analysis.",
			map[string]assistant.Parameter{"botId": oneBot, "before": {Description: "The next value of the previous page."}},
			contract.AssistantSourceKindTrades, func(in readInput) string { return "/api/bots/" + in["botId"] + "/trades" }),
		r.tool("backtests", "The user's backtests, newest first, 50 at a time: settings, state and summary of the simulated result.",
			map[string]assistant.Parameter{"before": {Description: "The next value of the previous page."}},
			contract.AssistantSourceKindBacktests, func(readInput) string { return "/api/backtests" }),
		r.tool("backtest_trades", "Simulated trades of one completed backtest, newest first, 50 at a time. For totals use the summary in backtests.",
			map[string]assistant.Parameter{
				"backtestId": {Description: "ID of one backtest, as returned by backtests.", Required: true},
				"before":     {Description: "The next value of the previous page."},
			}, contract.AssistantSourceKindBacktestTrades, func(in readInput) string { return "/api/backtests/" + in["backtestId"] + "/trades" }),
	}
	if !journal {
		return tools
	}
	return append(tools,
		r.tool("journal", "The user's journal notes with the start of their text, newest day first, 50 at a time. All filters must match.",
			map[string]assistant.Parameter{
				"text": {Description: "Words to find, exactly as written."}, "tag": {Description: "One tag."}, "botId": botID,
				"from": day("First"), "to": day("Last"), "after": {Description: "The next value of the previous page."},
			}, contract.AssistantSourceKindJournal, func(readInput) string { return "/api/journal/entries" }),
		r.tool("journal_note", "One journal note with its whole text.",
			map[string]assistant.Parameter{"entryId": {Description: "ID of the note, as returned by journal.", Required: true}},
			contract.AssistantSourceKindJournalEntry, func(in readInput) string { return "/api/journal/entries/" + in["entryId"] }),
	)
}

func names[T ~string](values ...T) []string {
	list := make([]string, 0, len(values))
	for _, value := range values {
		list = append(list, string(value))
	}
	return list
}

var resourceID = regexp.MustCompile(`^[0-9a-f]{32}$`)

// tool reads the path that locate returns. The parameters that are not part of the path go in the query, where the contract checks them.
func (r *assistantReader) tool(name, description string, parameters map[string]assistant.Parameter,
	kind contract.AssistantSourceKind, locate func(readInput) string) assistant.Tool {
	run := func(ctx context.Context, raw json.RawMessage) (string, error) {
		input := readInput{}
		if err := json.Unmarshal(raw, &input); err != nil {
			return "", invalidInput
		}
		// An empty value means that the parameter is not used.
		maps.DeleteFunc(input, func(_, value string) bool { return value == "" })
		for key, value := range input {
			// IDs can become part of the path, so nothing else may pass for one.
			if _, known := parameters[key]; !known || ((key == "botId" || key == "entryId" || key == "backtestId") && !resourceID.MatchString(value)) {
				return "", invalidInput
			}
		}
		for key, parameter := range parameters {
			if parameter.Required && input[key] == "" {
				return "", invalidInput
			}
		}
		query := url.Values{}
		for key, value := range input {
			if key != "entryId" && key != "backtestId" && (key != "botId" || kind != contract.AssistantSourceKindTrades) {
				query.Set(key, value)
			}
		}
		target := locate(input)
		if len(query) != 0 {
			target += "?" + query.Encode()
		}
		return r.read(ctx, target, source(kind, input))
	}
	return assistant.Tool{Name: name, Description: description, Parameters: parameters, Run: run}
}

func source(kind contract.AssistantSourceKind, input readInput) contract.AssistantSource {
	origin := contract.AssistantSource{
		Kind: kind, BotId: optional(input["botId"]), EntryId: optional(input["entryId"]), BacktestId: optional(input["backtestId"]), Text: optional(input["text"]), Tag: optional(input["tag"]),
		From: calendarDay(input["from"]), To: calendarDay(input["to"]),
	}
	if mode := contract.BotMode(input["mode"]); mode != "" {
		origin.Mode = &mode
	}
	if period := contract.AnalysisPeriod(input["period"]); period != "" {
		origin.Period = &period
	}
	return origin
}

// calendarDay ignores what is not a day, because the contract then rejects the read.
func calendarDay(value string) *openapi_types.Date {
	day, err := time.Parse(time.DateOnly, value)
	if err != nil {
		return nil
	}
	return &openapi_types.Date{Time: day}
}

// read sends a GET to the API itself as the signed-in user. So the assistant passes the same checks as the browser,
// and can neither change anything nor reach what belongs to someone else.
func (r *assistantReader) read(ctx context.Context, target string, origin contract.AssistantSource) (string, error) {
	if r.reads++; r.reads > maxReads || r.size >= maxReadTotal {
		return "", readLimit
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", invalidInput
	}
	answer := &memoryResponse{header: http.Header{"X-Request-Id": {requestID(ctx)}}, status: http.StatusOK}
	origin.ReadAt = time.Now().UTC()
	r.api.operations.ServeHTTP(answer, request)
	if answer.full {
		return "", readTooLarge
	}
	if answer.status != http.StatusOK {
		var problem contract.Problem
		if json.Unmarshal(answer.body.Bytes(), &problem) != nil {
			problem.Code = "service_unavailable"
		}
		return "", toolError("read_failed: " + problem.Code)
	}
	if err := r.nameSource(ctx, &origin, answer.body.Bytes()); err != nil {
		return "", err
	}
	number, known := r.numbers[target]
	if known {
		origin.Number = number
		r.sources[number-1] = origin
	} else {
		origin.Number = len(r.sources) + 1
		r.numbers[target] = origin.Number
		r.sources = append(r.sources, origin)
	}
	content, err := json.Marshal(struct {
		Source int             `json:"source"`
		ReadAt time.Time       `json:"readAt"`
		Data   json.RawMessage `json:"data"`
	}{origin.Number, origin.ReadAt, answer.body.Bytes()})
	if err != nil {
		return "", toolError("read_failed: service_unavailable")
	}
	r.size += len(content)
	return string(content), nil
}

// nameSource adds the names that the user knows, because IDs say nothing to them.
func (r *assistantReader) nameSource(ctx context.Context, origin *contract.AssistantSource, body []byte) error {
	if origin.EntryId != nil {
		var entry contract.JournalEntry
		if err := json.Unmarshal(body, &entry); err != nil {
			return toolError("read_failed: service_unavailable")
		}
		origin.EntryTitle = &entry.Title
	}
	if origin.BacktestId != nil {
		var backtest contract.Backtest
		answer := &memoryResponse{header: http.Header{"X-Request-Id": {requestID(ctx)}}, status: http.StatusOK}
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, "/api/backtests/"+*origin.BacktestId, nil)
		if err != nil {
			return invalidInput
		}
		r.api.operations.ServeHTTP(answer, request)
		if answer.status != http.StatusOK || json.Unmarshal(answer.body.Bytes(), &backtest) != nil {
			return toolError("read_failed: service_unavailable")
		}
		origin.BacktestName = &backtest.Settings.Name
	}
	if origin.BotId != nil {
		bot, err := r.api.store.Bot(ctx, currentSession(ctx).AccountID, *origin.BotId)
		if err != nil {
			return toolError("read_failed: bot_not_found")
		}
		origin.BotName = &bot.Settings.Name
	}
	return nil
}

// memoryResponse keeps a response of the API, up to the size of one read.
type memoryResponse struct {
	header http.Header
	status int
	body   bytes.Buffer
	full   bool
}

func (m *memoryResponse) Header() http.Header    { return m.header }
func (m *memoryResponse) WriteHeader(status int) { m.status = status }
func (m *memoryResponse) Write(content []byte) (int, error) {
	if m.full = m.full || m.body.Len()+len(content) > maxReadSize; m.full {
		// The rest is dropped, and full tells that the content is not usable.
		return len(content), nil
	}
	return m.body.Write(content)
}
