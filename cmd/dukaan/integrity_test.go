package main

import (
	"context"
	"testing"
)

func (h *hub) live(shop int64, amount int64) bool {
	h.t.Helper()
	var live bool
	if err := h.pool.QueryRow(context.Background(), `SELECT undone_at IS NULL FROM entries WHERE shop_id = $1 AND amount = $2`, shop, amount).Scan(&live); err != nil {
		h.t.Fatal(err)
	}
	return live
}

func TestTheOwnersUndoTakesBackTheirOwnEntry(t *testing.T) {
	h := newHub(t)
	shop := h.openShop(ownerA, "Shree Ganesh Kirana")
	h.saved(shop, "customer", "Ramesh Yadav", ramesh, 0)
	h.saved(shop, "customer", "Suresh Kumar", "919800000007", 0)
	h.addHelper(ownerA, helperA)
	h.expect(ownerA, "Suresh ne 300 udhaar liya", "₹300")
	h.expect(helperA, "Ramesh ne 500 udhaar liya", "₹500")

	h.expect(ownerA, "galat hai hata do", "हटा दिया: ₹300 udhaar · Suresh Kumar")
	if h.live(shop, 300) || !h.live(shop, 500) {
		t.Fatal("the owner's undo took the helper's entry instead of their own")
	}
	h.expect(ownerA, "galat hai hata do", "हेल्पर", "₹500 udhaar · Ramesh Yadav")
	if !h.live(shop, 500) {
		t.Fatal("the owner's plain undo took the helper's entry")
	}
	h.expect(ownerA, "Ramesh wali entry hata do", "हटा दिया: ₹500 udhaar · Ramesh Yadav")
	if h.live(shop, 500) {
		t.Fatal("naming the customer did not take the helper's entry")
	}

	h.expect(helperA, "Ramesh ne 200 udhaar liya", "₹200")
	h.expect(ownerA, "helper wali entry hata do", "हटा दिया: ₹200 udhaar · Ramesh Yadav")
}
