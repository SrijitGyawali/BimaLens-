package analytics

import (
	"math/big"
	"strings"
)

// Ratios use exact rational arithmetic until the presentation boundary.
func percent(a, b int64) *float64 {
	if b <= 0 {
		return nil
	}
	r := new(big.Rat).SetFrac(big.NewInt(a), big.NewInt(b))
	r.Mul(r, big.NewRat(100, 1))
	f, _ := r.Float64()
	return &f
}
func Growth(current, previous *int64) *float64 {
	if current == nil || previous == nil || *previous <= 0 {
		return nil
	}
	return percent(*current-*previous, *previous)
}
func Share(value, total *int64) *float64 {
	if value == nil || total == nil || *value < 0 || *value > *total {
		return nil
	}
	return percent(*value, *total)
}

// HHI is the Herfindahl–Hirschman index: the sum of squared percentage shares (10,000 means one firm).
func HHI(shares []float64) float64 {
	total := 0.0
	for _, share := range shares {
		total += share * share
	}
	return total
}

// GroupNPR formats a whole-rupee amount with Nepali digit grouping, e.g. 16980601515 -> 16,98,06,01,515.
func GroupNPR(value string) string {
	sign := ""
	if strings.HasPrefix(value, "-") {
		sign, value = "-", value[1:]
	}
	if len(value) <= 3 {
		return sign + value
	}
	head, tail := value[:len(value)-3], value[len(value)-3:]
	groups := []string{}
	for len(head) > 2 {
		groups = append([]string{head[len(head)-2:]}, groups...)
		head = head[:len(head)-2]
	}
	groups = append([]string{head}, groups...)
	return sign + strings.Join(groups, ",") + "," + tail
}
