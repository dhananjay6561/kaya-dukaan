package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAHelpersHugeAmountsCannotStopTheShop(t *testing.T) {
	h := newHub(t)
	shop := h.openShop(ownerA, "Shree Ganesh Kirana")
	h.addHelper(ownerA, helperA)
	h.saved(shop, "customer", "Ramesh Yadav", ramesh, 100)
	h.saved(shop, "customer", "Suresh", "919800000007", 100)
	for _, text := range []string{"Ramesh ne 5000000000000000000 udhaar liya", "Ramesh ne 9223372036854775807 udhaar liya"} {
		h.expect(helperA, text, "₹10,00,000")
	}
	h.expect(ownerA, "Suresh ne 100 udhaar liya", "₹200")
	h.expect(ownerA, "galat hai hata do", "हटा")
	h.expect(ownerA, "aaj ka hisaab")
	var huge int
	if err := h.pool.QueryRow(context.Background(), `SELECT count(*) FROM entries WHERE shop_id = $1 AND amount > 1000000`, shop).Scan(&huge); err != nil || huge != 0 {
		t.Fatalf("%d huge entries saved (err %v)", huge, err)
	}
	ts := httptest.NewServer(h.srv.Routes())
	defer ts.Close()
	res, err := http.Get(fmt.Sprintf("%s/api/shops/%d/state", ts.URL, shop))
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("dashboard state: %d", res.StatusCode)
	}
	if _, err := h.ag.DailySummary(context.Background(), shop, "scheduled"); err != nil {
		t.Fatalf("summary: %v", err)
	}
}
