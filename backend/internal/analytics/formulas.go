package analytics

import "math/big"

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
func MonthlyFlow(current, previous *int64, kind, fy, previousFY string, month, previousMonth int) *int64 {
	if current == nil {
		return nil
	}
	if kind == "flow" {
		v := *current
		return &v
	}
	if kind != "cumulative_flow" {
		return nil
	}
	if month == 1 {
		v := *current
		return &v
	}
	if previous == nil || fy != previousFY || month != previousMonth+1 {
		return nil
	}
	v := *current - *previous
	return &v
}
