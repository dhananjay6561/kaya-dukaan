package store

import (
	"context"
	"testing"

	"github.com/dhananjay6561/kaya-dukaan/internal/dbtest"
)

func TestADemoResetKeepsTheStagePhones(t *testing.T) {
	st := New(dbtest.New(t))
	ctx := context.Background()
	if err := st.SeedDemo(ctx); err != nil {
		t.Fatal(err)
	}
	demo, err := st.DemoShop(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AttachPhone(ctx, demo.ID, "919811111111"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetDistributorPhone(ctx, demo.ID, "Gupta Traders", "919800000001"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetCustomersPhone(ctx, demo.ID, "919800000002"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetRemindersOff(ctx, demo.ID, "919800000002", true); err != nil {
		t.Fatal(err)
	}
	if err := st.ResetDemo(ctx); err != nil {
		t.Fatal(err)
	}
	shop, m, err := st.MemberByPhone(ctx, "919811111111")
	if err != nil || shop == nil || !shop.IsDemo || !m.IsOwner() || shop.Phone != "919811111111" {
		t.Fatalf("after a reset the owner's phone finds %+v as %+v (err %v)", shop, m, err)
	}
	dists, err := st.Distributors(ctx, shop.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range dists {
		if d.Name == "Gupta Traders" && d.Phone != "919800000001" {
			t.Fatalf("after a reset Gupta Traders has phone %q", d.Phone)
		}
	}
	custs, err := st.Customers(ctx, shop.ID)
	if err != nil || len(custs) == 0 {
		t.Fatalf("customers after a reset: %v (err %v)", custs, err)
	}
	for _, c := range custs {
		if c.Phone != "919800000002" || !c.Replied || !c.RemindersOff {
			t.Fatalf("after a reset %s has phone %q, replied %v, reminders off %v", c.Name, c.Phone, c.Replied, c.RemindersOff)
		}
	}
}
