// Package limits holds the largest values Kaya writes, so the parsers and the store agree on them.
package limits

const (
	// Amount is the most one entry can be, in rupees (₹10 lakh).
	Amount int64 = 1_000_000
	// Qty is the most one order or stock move can count.
	Qty = 10_000
	// Stock is the most a product's stock can reach.
	Stock = 1_000_000
	// Total bounds every sum of amounts, well inside what a browser's numbers hold exactly.
	Total int64 = 1_000_000_000_000_000
)

// AmountOK reports whether n is a whole-rupee amount Kaya may write.
func AmountOK(n int64) bool { return n >= 1 && n <= Amount }

// QtyOK reports whether n is a count Kaya may order or move.
func QtyOK(n int) bool { return n >= 1 && n <= Qty }

// Add adds two sums, stopping at ±Total instead of overflowing.
func Add(a, b int64) int64 { return Clamp(Clamp(a) + Clamp(b)) }

// Clamp keeps n within ±Total.
func Clamp(n int64) int64 { return min(max(n, -Total), Total) }
