package money

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Money represents an amount in cents to prevent floating point issues.
type Money int64

func NewFromString(s string) (Money, error) {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0, fmt.Errorf("invalid money format: %w", err)
	}
	return Money(math.Round(f * 100)), nil
}

func (m Money) ToInt64() int64 {
	return int64(m)
}

// USD formats signed amounts for reports, including negative cash balances.
func (m Money) USD() string {
	n := int64(m)
	sign := "$"
	if n < 0 {
		sign = "-$"
	}
	return fmt.Sprintf("%s%d.%02d", sign, max(n/100, -(n/100)), max(n%100, -(n%100)))
}

func (m Money) String() string {
	abs := math.Abs(float64(m))
	return fmt.Sprintf("%.2f", abs/100)
}
