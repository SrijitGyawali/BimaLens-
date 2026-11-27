package analytics

import "testing"

func ptr(v int64) *int64 { return &v }
func TestGrowth(t *testing.T) {
	for _, tc := range []struct {
		a, b *int64
		want *float64
	}{
		{ptr(120), ptr(100), floatptr(20)}, {ptr(0), ptr(100), floatptr(-100)}, {ptr(10), ptr(0), nil}, {nil, ptr(100), nil},
	} {
		got := Growth(tc.a, tc.b)
		if (got == nil) != (tc.want == nil) || got != nil && *got != *tc.want {
			t.Fatalf("Growth: %v expected %v", got, tc.want)
		}
	}
}
func floatptr(v float64) *float64 { return &v }
func TestShare(t *testing.T) {
	if v := Share(ptr(25), ptr(100)); v == nil || *v != 25 {
		t.Fatal(v)
	}
	if Share(ptr(10), ptr(0)) != nil || Share(ptr(110), ptr(100)) != nil {
		t.Fatal("invalid denominator accepted")
	}
}
