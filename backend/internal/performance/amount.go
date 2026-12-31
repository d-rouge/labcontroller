// Package performance adds up the results of bots and analyses their closed trades, with exact arithmetic.
package performance

import (
	"fmt"
	"math/big"
	"regexp"
)

// decimal also bounds the size of a number, because big.Rat accepts exponents and fractions.
var decimal = regexp.MustCompile(`^-?[0-9]{1,40}(\.[0-9]{1,40})?$`)

// Sum is an exact total of decimal strings. The zero value is an empty total.
type Sum struct{ total big.Rat }

func parse(amount string) (*big.Rat, error) {
	if decimal.MatchString(amount) {
		if value, ok := new(big.Rat).SetString(amount); ok {
			return value, nil
		}
	}
	return nil, fmt.Errorf("invalid amount of %d characters", len(amount))
}

func (s *Sum) Add(amount string) error {
	value, err := parse(amount)
	if err == nil {
		s.total.Add(&s.total, value)
	}
	return err
}

func (s *Sum) String() string { return format(&s.total) }

// Product multiplies two amounts exactly.
func Product(a, b string) (string, error) {
	x, err := parse(a)
	if err != nil {
		return "", err
	}
	y, err := parse(b)
	if err != nil {
		return "", err
	}
	return format(x.Mul(x, y)), nil
}

// format writes every digit: sums and products of decimals always have a finite number of them.
func format(value *big.Rat) string {
	digits, _ := value.FloatPrec()
	return value.FloatString(digits)
}
