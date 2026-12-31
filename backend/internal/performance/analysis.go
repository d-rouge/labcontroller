package performance

import (
	"cmp"
	"math/big"
	"slices"
	"time"
)

// Trade is a closed trade. NetUSD already includes fees and funding.
type Trade struct {
	BotID, BotName, Market, Direction, ExitReason string
	ClosedAt                                      time.Time
	NetUSD, FeesUSD, FundingUSD                   string
}

// Analysis describes a set of closed trades. Optional values are nil when there is nothing to compute them from.
type Analysis struct {
	Trades, Wins, Losses                   int
	Net, Profit, Loss, Fees, Funding       string
	MaxDrawdown                            string
	Average, AverageWin, AverageLoss       *string
	Best, Worst                            *string
	ProfitFactor                           *float64
	Days                                   []Day
	Bots, Markets, Directions, ExitReasons []Slice
}

// Day holds the trades closed on one day in UTC. Cumulative counts from the first trade of the analysis.
type Day struct {
	Date            time.Time
	Trades          int
	Net, Cumulative string
}

// Slice holds the trades that share a value, such as the market.
type Slice struct {
	Key, Label   string
	Trades, Wins int
	Net          string
	net          big.Rat
}

// StartOfDay returns the start of the day of t in UTC.
func StartOfDay(t time.Time) time.Time { return t.UTC().Truncate(24 * time.Hour) }

// Analyse orders trades by closing time and computes everything from that order.
func Analyse(trades []Trade) (Analysis, error) {
	trades = slices.Clone(trades)
	slices.SortStableFunc(trades, func(a, b Trade) int {
		return cmp.Or(a.ClosedAt.Compare(b.ClosedAt), cmp.Compare(a.BotID, b.BotID))
	})
	var fees, funding Sum
	var net, profit, loss, peak, drawdown, best, worst, dayNet big.Rat
	result := Analysis{Trades: len(trades), Days: []Day{}}
	groups := map[*[]Slice]map[string]int{}
	add := func(list *[]Slice, key, label string, amount *big.Rat) {
		if groups[list] == nil {
			groups[list] = map[string]int{}
		}
		index, known := groups[list][key]
		if !known {
			index = len(*list)
			groups[list][key] = index
			*list = append(*list, Slice{Key: key, Label: label})
		}
		slice := &(*list)[index]
		slice.Trades++
		if amount.Sign() > 0 {
			slice.Wins++
		}
		slice.net.Add(&slice.net, amount)
	}
	for i, trade := range trades {
		amount, err := parse(trade.NetUSD)
		if err != nil {
			return Analysis{}, err
		}
		if err := fees.Add(trade.FeesUSD); err != nil {
			return Analysis{}, err
		}
		if err := funding.Add(trade.FundingUSD); err != nil {
			return Analysis{}, err
		}
		net.Add(&net, amount)
		switch amount.Sign() {
		case 1:
			result.Wins++
			profit.Add(&profit, amount)
		case -1:
			result.Losses++
			loss.Add(&loss, amount)
		}
		if i == 0 || amount.Cmp(&best) > 0 {
			best.Set(amount)
		}
		if i == 0 || amount.Cmp(&worst) < 0 {
			worst.Set(amount)
		}
		if net.Cmp(&peak) > 0 {
			peak.Set(&net)
		}
		if fall := new(big.Rat).Sub(&peak, &net); fall.Cmp(&drawdown) > 0 {
			drawdown.Set(fall)
		}

		date := StartOfDay(trade.ClosedAt)
		if len(result.Days) == 0 || !result.Days[len(result.Days)-1].Date.Equal(date) {
			result.Days = append(result.Days, Day{Date: date})
			dayNet.SetInt64(0)
		}
		day := &result.Days[len(result.Days)-1]
		day.Trades++
		dayNet.Add(&dayNet, amount)
		day.Net, day.Cumulative = format(&dayNet), format(&net)

		add(&result.Bots, trade.BotID, trade.BotName, amount)
		add(&result.Markets, trade.Market, trade.Market, amount)
		add(&result.Directions, trade.Direction, trade.Direction, amount)
		add(&result.ExitReasons, trade.ExitReason, trade.ExitReason, amount)
	}
	result.Net, result.Profit, result.Loss = format(&net), format(&profit), format(&loss)
	result.Fees, result.Funding, result.MaxDrawdown = fees.String(), funding.String(), format(&drawdown)
	result.Average = average(&net, result.Trades)
	result.AverageWin, result.AverageLoss = average(&profit, result.Wins), average(&loss, result.Losses)
	if result.Trades > 0 {
		highest, lowest := format(&best), format(&worst)
		result.Best, result.Worst = &highest, &lowest
	}
	if result.Losses > 0 {
		factor, _ := new(big.Rat).Quo(&profit, new(big.Rat).Neg(&loss)).Float64()
		result.ProfitFactor = &factor
	}
	for _, list := range []*[]Slice{&result.Bots, &result.Markets, &result.Directions, &result.ExitReasons} {
		slices.SortFunc(*list, func(a, b Slice) int {
			return cmp.Or(b.net.Cmp(&a.net), cmp.Compare(a.Label, b.Label), cmp.Compare(a.Key, b.Key))
		})
		for i := range *list {
			(*list)[i].Net = format(&(*list)[i].net)
		}
	}
	return result, nil
}

// average rounds to the cent.
func average(total *big.Rat, count int) *string {
	if count == 0 {
		return nil
	}
	text := new(big.Rat).Quo(total, big.NewRat(int64(count), 1)).FloatString(2)
	return &text
}
