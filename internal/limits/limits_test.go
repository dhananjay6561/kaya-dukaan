package limits

import (
	"math"
	"testing"
)

func TestSumsStopAtTheTotal(t *testing.T) {
	for _, c := range []struct{ a, b, want int64 }{
		{1, 2, 3},
		{Total, 1, Total},
		{math.MaxInt64, math.MaxInt64, Total},
		{math.MinInt64, -1, -Total},
		{Total, -Total, 0},
	} {
		if got := Add(c.a, c.b); got != c.want {
			t.Errorf("Add(%d, %d) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestTheCaps(t *testing.T) {
	for n, want := range map[int64]bool{0: false, -1: false, 1: true, Amount: true, Amount + 1: false} {
		if AmountOK(n) != want {
			t.Errorf("AmountOK(%d) = %v", n, !want)
		}
	}
	for n, want := range map[int]bool{0: false, -1: false, 1: true, Qty: true, Qty + 1: false} {
		if QtyOK(n) != want {
			t.Errorf("QtyOK(%d) = %v", n, !want)
		}
	}
}
