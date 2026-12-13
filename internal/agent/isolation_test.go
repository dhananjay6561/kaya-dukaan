package agent

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dhananjay6561/kaya-dukaan/internal/nlu"
	"github.com/dhananjay6561/kaya-dukaan/internal/store"
)

// shopWithRamesh opens a second, onboarded shop that shares the rig's database and agent.
func (r *rig) shopWithRamesh(phone string, owes int64) (*rig, int64) {
	r.t.Helper()
	ctx := context.Background()
	sh, err := r.st.CreateShop(ctx, phone)
	if err != nil {
		r.t.Fatal(err)
	}
	if err := r.st.FinishOnboarding(ctx, sh.ID, "Shop "+phone, "", "hi"); err != nil {
		r.t.Fatal(err)
	}
	id, err := r.st.CreateCustomer(ctx, sh.ID, "Ramesh", []string{"ramesh"})
	if err != nil {
		r.t.Fatal(err)
	}
	if _, err := r.st.AddEntry(ctx, sh.ID, id, "credit", owes, "", "", nil, "test", nil); err != nil {
		r.t.Fatal(err)
	}
	other := *r
	other.shop = sh.ID
	return &other, id
}

func (r *rig) refuse(text, notWant string) {
	r.t.Helper()
	if rep := r.say(text); strings.Contains(rep.Text, notWant) {
		r.t.Fatalf("%q in shop %d\n  got  %q\n  which shows %q from another shop", text, r.shop, rep.Text, notWant)
	}
}

// insert writes a row with raw SQL, the way a bug or another writer could, and returns its id.
func (r *rig) insert(query string, args ...any) int64 {
	r.t.Helper()
	var id int64
	if err := r.pool.QueryRow(context.Background(), query+" RETURNING id", args...).Scan(&id); err != nil {
		r.t.Fatal(err)
	}
	return id
}

func notFound(t *testing.T, what string, err error) {
	t.Helper()
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("%s across shops: got %v, want ErrNotFound", what, err)
	}
}

func TestEachShopSeesOnlyItsOwnRamesh(t *testing.T) {
	r := newRig(t)
	a, _ := r.shopWithRamesh("919800000011", 700)
	b, _ := r.shopWithRamesh("919800000012", 300)
	a.expect("Ramesh ka kitna baaki hai?", "₹700")
	a.refuse("Ramesh ka kitna baaki hai?", "₹300")
	b.expect("Ramesh ka kitna baaki hai?", "₹300")
	b.refuse("Ramesh ka kitna baaki hai?", "₹700")
}

func TestUndoInOneShopNeverTouchesAnother(t *testing.T) {
	r := newRig(t)
	a, _ := r.shopWithRamesh("919800000011", 700)
	b, _ := r.shopWithRamesh("919800000012", 300)
	b.expect("Ramesh ne 50 udhaar liya", "₹350")
	a.expect("Ramesh ne 100 udhaar liya", "₹800")
	a.expect("galat hai, hata do", "हटा दिया")
	a.expect("galat hai, hata do", "हटाने को कुछ नहीं")
	a.expect("Ramesh ka kitna baaki hai?", "₹700")
	b.expect("Ramesh ka kitna baaki hai?", "₹350")
	b.expect("galat hai, hata do", "हटा दिया")
	b.expect("Ramesh ka kitna baaki hai?", "₹300")
}

func TestAnotherShopCannotReadOrChangeOrdersRemindersOrAudio(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	b, _ := r.shopWithRamesh("919800000012", 300)
	r.expect("aata ka order bhej do", "ऑर्डर भेजूँ")
	r.expect("haan, bhej do", "ऑर्डर पक्का")
	order := r.orders()[0]

	notFound(t, "order status", r.st.SetOrderStatus(ctx, b.shop, order.ID, "sent"))
	if got := r.orders()[0].Status; got != order.Status {
		t.Fatalf("order status changed from %s to %s by another shop", order.Status, got)
	}
	_, err := r.st.OrderInfo(ctx, b.shop, order.ID)
	notFound(t, "order info", err)
	if _, err := r.st.OrderInfo(ctx, r.shop, order.ID); err != nil {
		t.Fatalf("own order info: %v", err)
	}

	custs, _ := r.st.Customers(ctx, r.shop)
	rem, err := r.st.CreateReminder(ctx, r.shop, custs[0].ID, custs[0].Balance, "yaad", "approved")
	if err != nil {
		t.Fatal(err)
	}
	notFound(t, "reminder status", r.st.SetReminderStatus(ctx, b.shop, rem, "sent"))
	if got := r.reminders()[0].Status; got != "approved" {
		t.Fatalf("reminder status %s, want approved", got)
	}

	audio, err := r.st.SaveAudio(ctx, r.shop, "audio/ogg", []byte("voice"))
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = r.st.Audio(ctx, b.shop, audio)
	notFound(t, "audio", err)
	if _, data, err := r.st.Audio(ctx, r.shop, audio); err != nil || string(data) != "voice" {
		t.Fatalf("own audio: %q %v", data, err)
	}
}

func TestAnotherShopsIDsCannotBeWritten(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	b, bRamesh := r.shopWithRamesh("919800000012", 300)
	custs, _ := r.st.Customers(ctx, r.shop)
	prods, _ := r.st.Products(ctx, r.shop)
	dists, _ := r.st.Distributors(ctx, r.shop)
	audio, _ := r.st.SaveAudio(ctx, r.shop, "audio/ogg", []byte("voice"))

	_, err := r.st.AddEntry(ctx, b.shop, custs[0].ID, "credit", 100, "", "", nil, "test", nil)
	notFound(t, "entry for a customer", err)
	_, err = r.st.CreateReminder(ctx, b.shop, custs[0].ID, 100, "yaad", "approved")
	notFound(t, "reminder for a customer", err)
	_, err = r.st.CreateOrder(ctx, b.shop, dists[0].ID, &prods[0].ID, 1, "bori", "order")
	notFound(t, "order to a distributor", err)
	bDist := r.insert(`INSERT INTO distributors (shop_id, name) VALUES ($1, 'B Traders')`, b.shop)
	_, err = r.st.CreateOrder(ctx, b.shop, bDist, &prods[0].ID, 1, "bori", "order")
	notFound(t, "order for a product", err)
	_, _, err = r.st.MoveStock(ctx, b.shop, prods[0].ID, 5, "")
	notFound(t, "stock move", err)

	if _, err := r.st.AddEntry(ctx, b.shop, bRamesh, "credit", 10, "", "", &audio, "test", nil); err != nil {
		t.Fatal(err)
	}
	if es, _ := r.st.Entries(ctx, b.shop, 1); es[0].AudioID != nil {
		t.Fatalf("entry kept another shop's voice note %d", *es[0].AudioID)
	}
	m, err := r.st.AddMessage(ctx, b.shop, store.Message{Role: "owner", Text: "x", AudioID: &audio})
	if err != nil || m.AudioID != nil {
		t.Fatalf("message kept another shop's voice note: %v %v", m.AudioID, err)
	}

	after, _ := r.st.Customers(ctx, r.shop)
	for i := range custs {
		if after[i].Balance != custs[i].Balance {
			t.Fatalf("%s balance moved from %d to %d", custs[i].Name, custs[i].Balance, after[i].Balance)
		}
	}
	if p, _ := r.st.Products(ctx, r.shop); p[0].Stock != prods[0].Stock {
		t.Fatalf("%s stock moved from %d to %d", prods[0].Name, prods[0].Stock, p[0].Stock)
	}
	if n := len(r.orders()); n != 0 {
		t.Fatalf("%d orders landed in the demo shop", n)
	}
	if n := len(b.orders()); n != 0 {
		t.Fatalf("%d orders landed in shop b", n)
	}
}

func TestAPendingAnswerNamingAnotherShopsRowsWritesNothing(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	b, _ := r.shopWithRamesh("919800000012", 300)
	custs, _ := r.st.Customers(ctx, r.shop)
	prods, _ := r.st.Products(ctx, r.shop)
	dists, _ := r.st.Distributors(ctx, r.shop)
	foreign := custs[0]
	opts := []pendingOpt{{ID: foreign.ID, Call: foreign.Name}, {ID: foreign.ID, Call: foreign.Name}}
	bDist := r.insert(`INSERT INTO distributors (shop_id, name, phone) VALUES ($1, 'B Traders', '919800000031')`, b.shop)
	r.sender.setConnected(true)
	cases := []struct {
		kind, said string
		pe         pendingEntry
	}{
		{"ask_amount", "500", pendingEntry{Kind: nlu.AddCredit, CustomerID: foreign.ID, Call: foreign.Name}},
		{"choose_kind", "udhaar", pendingEntry{CustomerID: foreign.ID, Call: foreign.Name, Amount: 500}},
		{"choose_customer", "pehla", pendingEntry{Kind: nlu.Balance, Options: opts}},
		{"choose_customer", "pehla", pendingEntry{Kind: nlu.Remind, Options: opts}},
		{"send_order", "haan", pendingEntry{Orders: []pendingOrder{{DistributorID: dists[0].ID, ProductID: prods[0].ID, Product: prods[0].Name, Qty: 1}}}},
		{"send_order", "haan", pendingEntry{Orders: []pendingOrder{{DistributorID: bDist, Distributor: "B Traders", ProductID: prods[0].ID, Product: prods[0].Name, Qty: 1}}}},
	}
	for _, c := range cases {
		if err := r.st.SetPending(ctx, b.shop, c.kind, c.pe, nil); err != nil {
			t.Fatal(err)
		}
		b.expect(c.said, "पक्का समझ नहीं आया")
	}
	if sent := r.sender.messages(); len(sent) != 0 {
		t.Fatalf("sent on WhatsApp for rows outside the shop: %v", sent)
	}
	if after, _ := r.st.Customer(ctx, r.shop, foreign.ID); after.Balance != foreign.Balance {
		t.Fatalf("%s balance moved from %d to %d", foreign.Name, foreign.Balance, after.Balance)
	}
	if n := len(r.orders()); n != 0 {
		t.Fatalf("%d orders landed in the demo shop", n)
	}
	if n := len(b.orders()); n != 0 {
		t.Fatalf("%d orders landed in shop b", n)
	}
	if es, _ := r.st.Entries(ctx, b.shop, 10); len(es) != 1 {
		t.Fatalf("shop b has %d entries, want only its seeded one", len(es))
	}
}

func TestListingsIgnoreRowsLinkedAcrossShops(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	b, bRamesh := r.shopWithRamesh("919800000012", 300)
	if err := r.st.SetCustomersPhone(ctx, b.shop, "919800000032"); err != nil {
		t.Fatal(err)
	}
	dists, _ := r.st.Distributors(ctx, r.shop)
	bDist := r.insert(`INSERT INTO distributors (shop_id, name) VALUES ($1, 'B Traders')`, b.shop)
	bProd := r.insert(`INSERT INTO products (shop_id, name, distributor_id) VALUES ($1, 'B Maal', $2)`, b.shop, bDist)
	r.insert(`INSERT INTO entries (shop_id, customer_id, kind, amount) VALUES ($1, $2, 'credit', 999)`, r.shop, bRamesh)
	r.insert(`INSERT INTO reminders (shop_id, customer_id, amount, message) VALUES ($1, $2, 999, 'galat')`, r.shop, bRamesh)
	foreignDist := r.insert(`INSERT INTO orders (shop_id, distributor_id, qty, message) VALUES ($1, $2, 1, 'galat')`, r.shop, bDist)
	foreignProd := r.insert(`INSERT INTO orders (shop_id, distributor_id, product_id, qty, message) VALUES ($1, $2, $3, 1, 'sahi')`, r.shop, dists[0].ID, bProd)
	r.insert(`INSERT INTO products (shop_id, name, distributor_id) VALUES ($1, 'A Maal', $2)`, r.shop, bDist)

	if c, _ := r.st.Customer(ctx, b.shop, bRamesh); c.Balance != 300 {
		t.Fatalf("shop b's Ramesh owes %d, want 300", c.Balance)
	}
	if es, _ := r.st.Entries(ctx, r.shop, 100); len(es) > 0 && es[0].Amount == 999 {
		t.Fatalf("demo shop lists an entry for another shop's customer: %+v", es[0])
	}
	if rs := r.reminders(); len(rs) != 0 {
		t.Fatalf("demo shop lists reminders for another shop's customer: %+v", rs)
	}
	if q, _ := r.st.QueuedReminders(ctx, 50, nil); len(q) != 0 {
		t.Fatalf("queued a reminder to another shop's customer: %+v", q)
	}
	ords := r.orders()
	if len(ords) != 1 || ords[0].Message != "sahi" || ords[0].ProductName != "" {
		t.Fatalf("demo shop orders show another shop's distributor or product: %+v", ords)
	}
	_, err := r.st.OrderInfo(ctx, r.shop, foreignDist)
	notFound(t, "order info with a distributor", err)
	if o, err := r.st.OrderInfo(ctx, r.shop, foreignProd); err != nil || o.Product != "" {
		t.Fatalf("order info shows another shop's product %q (%v)", o.Product, err)
	}
	ps, _ := r.st.Products(ctx, r.shop)
	for _, p := range ps {
		if p.Name == "A Maal" && p.DistributorName != "" {
			t.Fatalf("demo shop product shows another shop's distributor %q", p.DistributorName)
		}
	}
}

func TestUndoPointingOutsideTheShopChangesNothing(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	b, _ := r.shopWithRamesh("919800000012", 300)
	r.expect("Ramesh bhaiya ne 100 udhaar liya", "₹980")
	r.expect("2 bori cheeni bik gayi", "स्टॉक खत्म हो गया")
	r.expect("nahi", "कैंसल")
	r.expect("aata ka order bhej do", "ऑर्डर भेजूँ")
	r.expect("haan, bhej do", "ऑर्डर पक्का")
	acts, _ := r.st.Actions(ctx, r.shop, 10)
	for _, a := range acts {
		if err := r.st.RecordAction(ctx, b.shop, a.Kind, a.Summary, a.RefTable, a.RefID, nil); err != nil {
			t.Fatal(err)
		}
		_, err := r.st.UndoLast(ctx, b.shop, time.Minute, store.UndoScope{})
		notFound(t, "undo of "+a.RefTable, err)
		if mine, _ := r.st.Actions(ctx, b.shop, 1); mine[0].UndoneAt != nil {
			t.Fatalf("shop b's %s action was marked undone though nothing changed", a.RefTable)
		}
	}
	b.expect("galat hai, hata do", "पक्का समझ नहीं आया")

	if after, _ := r.st.Actions(ctx, r.shop, 10); len(after) != len(acts) {
		t.Fatalf("demo shop has %d actions, want %d", len(after), len(acts))
	} else {
		for _, a := range after {
			if a.UndoneAt != nil {
				t.Fatalf("demo shop's %s was undone from shop b", a.RefTable)
			}
		}
	}
	r.expect("Ramesh bhaiya ka kitna baaki hai?", "₹980")
	r.expect("cheeni kitni bachi hai", "Cheeni का स्टॉक खत्म हो गया है")
	if o := r.orders(); o[0].Status == "cancelled" {
		t.Fatal("demo shop's order was cancelled from shop b")
	}
	r.expect("galat hai, hata do", "हटा दिया")
}
