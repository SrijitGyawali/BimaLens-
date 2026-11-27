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

func TestHHI(t *testing.T) {
	if got := HHI([]float64{100}); got != 10000 {
		t.Fatalf("monopoly HHI = %v", got)
	}
	if got := HHI([]float64{25, 75}); got != 6250 {
		t.Fatalf("two-firm HHI = %v", got)
	}
}

func TestGroupNPR(t *testing.T) {
	for in, want := range map[string]string{"515": "515", "1234": "1,234", "12345": "12,345", "16980601515": "16,98,06,01,515", "-1234567": "-12,34,567"} {
		if got := GroupNPR(in); got != want {
			t.Errorf("GroupNPR(%s) = %s, want %s", in, got, want)
		}
	}
}
