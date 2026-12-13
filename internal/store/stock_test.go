package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/dbtest"
	"github.com/dhananjay6561/kaya-dukaan/internal/units"
)

func TestStockMovesInDecimalsAndKeepsPackSizes(t *testing.T) {
	ctx := context.Background()
	st := New(dbtest.New(t))
	sh, err := st.CreateShop(ctx, "919800000201")
	if err != nil {
		t.Fatal(err)
	}
	var pid int64
	if err := st.shop(sh.ID).row(ctx, `INSERT INTO products (shop_id, name, unit, stock, reorder_level, reorder_qty) VALUES ($1, 'Toor dal', 'kilo', 10, 5, 25) RETURNING id`, sh.ID).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	if _, now, moved, err := st.MoveStock(ctx, sh.ID, pid, -1.5, "dedh kilo dal bik gayi"); err != nil || now != 8.5 || moved != -1.5 {
		t.Fatalf("selling 1.5: stock %v, moved %v (err %v)", now, moved, err)
	}
	if _, now, moved, err := st.MoveStock(ctx, sh.ID, pid, 0.25, ""); err != nil || now != 8.75 || moved != 0.25 {
		t.Fatalf("adding 0.25: stock %v, moved %v (err %v)", now, moved, err)
	}
	if _, now, moved, err := st.MoveStock(ctx, sh.ID, pid, -20, ""); err != nil || now != 0 || moved != -8.75 {
		t.Fatalf("selling more than there is: stock %v, moved %v (err %v), want 0 and only 8.75 moved", now, moved, err)
	}
	if _, _, _, err := st.MoveStock(ctx, sh.ID, pid, 98, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetPacks(ctx, sh.ID, pid, units.Packs{"bori": 50}); err != nil {
		t.Fatal(err)
	}
	ps, err := st.Products(ctx, sh.ID)
	if err != nil || len(ps) != 1 {
		t.Fatalf("products: %+v (err %v)", ps, err)
	}
	if p := ps[0]; p.Stock != 98 || p.Packs["bori"] != 50 || p.StockText != "1 bori 48 kilo" || p.ReorderText != "5 kilo" || p.ReorderQtyText != "25 kilo" {
		t.Fatalf("product after the moves: %+v", p)
	}
	if _, err := st.SetPacks(ctx, sh.ID+1, pid, units.Packs{"bori": 1}); err == nil {
		t.Fatal("another shop's id changed the pack sizes")
	}
	id, err := st.CreateOrder(ctx, sh.ID, mustDistributor(t, st, sh.ID), &pid, 2.5, "kilo", "order")
	if err != nil {
		t.Fatal(err)
	}
	if info, err := st.OrderInfo(ctx, sh.ID, id); err != nil || info.Qty != 2.5 {
		t.Fatalf("order quantity %v (err %v), want 2.5", info.Qty, err)
	}
}

func mustDistributor(t *testing.T, st *Store, shopID int64) int64 {
	t.Helper()
	var id int64
	if err := st.shop(shopID).row(context.Background(), `INSERT INTO distributors (shop_id, name) VALUES ($1, 'Gupta Traders') RETURNING id`, shopID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestUndoPutsBackThePackSizesAChangeReplaced(t *testing.T) {
	ctx := context.Background()
	st := New(dbtest.New(t))
	sh, err := st.CreateShop(ctx, "919800000202")
	if err != nil {
		t.Fatal(err)
	}
	var pid int64
	if err := st.shop(sh.ID).row(ctx, `INSERT INTO products (shop_id, name, unit, packs) VALUES ($1, 'Cheeni', 'kilo', '{"bori": 50}') RETURNING id`, sh.ID).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	change, err := st.SetPacks(ctx, sh.ID, pid, units.Packs{"bori": 30})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.RecordAction(ctx, sh.ID, "stock", "Pack: 1 bori = 30 kilo Cheeni", "pack_changes", change, nil); err != nil {
		t.Fatal(err)
	}
	if a, err := st.UndoLast(ctx, sh.ID, time.Minute, UndoScope{}); err != nil || a.RefTable != "pack_changes" {
		t.Fatalf("undo: %+v %v", a, err)
	}
	ps, _ := st.Products(ctx, sh.ID)
	if ps[0].Packs["bori"] != 50 {
		t.Fatalf("packs after undo %v, want the 50 kilo bori back", ps[0].Packs)
	}
	if _, err := st.UndoLast(ctx, sh.ID, time.Minute, UndoScope{}); !errors.Is(err, ErrNothingToUndo) {
		t.Fatalf("a second undo: %v, want nothing left", err)
	}
}
