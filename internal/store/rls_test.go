package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dhananjay6561/kaya-dukaan/internal/db"
	"github.com/dhananjay6561/kaya-dukaan/internal/dbtest"
)

var shopTables = []string{"actions", "audio", "customers", "distributors", "entries", "join_codes", "messages", "orders", "pending", "products", "reminders", "sessions", "shop_locks", "shop_members", "stock_moves"}

// fill makes a shop with a row in every shop table.
func fill(t *testing.T, st *Store, pool *pgxpool.Pool, phone string) int64 {
	t.Helper()
	ctx := context.Background()
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	sh, err := st.CreateShop(ctx, phone)
	ok(err)
	shop := sh.ID
	owner, err := st.Owner(ctx, shop)
	ok(err)
	code, err := st.NewJoinCode(ctx, shop, &owner.ID, time.Minute)
	ok(err)
	_, helper, err := st.Join(ctx, phone+"9", code)
	ok(err)
	_, err = st.NewJoinCode(ctx, shop, &owner.ID, time.Minute)
	ok(err)
	_, err = st.CreateSession(ctx, shop, helper.ID, "session-"+phone, "app", "", time.Now().Add(time.Hour))
	ok(err)
	cust, err := st.CreateCustomer(ctx, shop, "Ramesh", []string{"ramesh"})
	ok(err)
	audio, err := st.SaveAudio(ctx, shop, "audio/webm", []byte("x"))
	ok(err)
	_, err = st.AddEntry(ctx, shop, cust, "credit", 100, "", "", &audio, "web", &helper.ID)
	ok(err)
	var dist, prod int64
	ok(pool.QueryRow(ctx, `INSERT INTO distributors (shop_id, name) VALUES ($1, 'Gupta') RETURNING id`, shop).Scan(&dist))
	ok(pool.QueryRow(ctx, `INSERT INTO products (shop_id, name, distributor_id) VALUES ($1, 'Aata', $2) RETURNING id`, shop, dist).Scan(&prod))
	_, err = st.CreateOrder(ctx, shop, dist, &prod, 2, "bori", "2 bori aata")
	ok(err)
	_, err = st.CreateReminder(ctx, shop, cust, 100, "please pay", "approved")
	ok(err)
	ok(st.RecordAction(ctx, shop, "entry", "100 credit", "entries", 1, &helper.ID))
	ok(st.SetPending(ctx, shop, "confirm", map[string]int{"n": 1}, &helper.ID))
	_, err = st.AddMessage(ctx, shop, Message{Role: "owner", Text: "hi", Source: "web", MemberID: &helper.ID})
	ok(err)
	_, _, err = st.MoveStock(ctx, shop, prod, 3, "")
	ok(err)
	_, err = pool.Exec(ctx, `INSERT INTO shop_locks (shop_id, holder, until) VALUES ($1, 'fill', now() + interval '1 hour')`, shop)
	ok(err)
	return shop
}

func twoShops(t *testing.T) (*Store, *pgxpool.Pool, int64, int64) {
	pool := dbtest.New(t)
	st := New(pool)
	return st, pool, fill(t, st, pool, "+911111111111"), fill(t, st, pool, "+912222222222")
}

func roles(t *testing.T, st *Store) (string, string) {
	t.Helper()
	app, system, err := st.roles(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return app, system
}

func shopIDs(ctx context.Context, sc scope, table string) ([]int64, error) {
	col := "shop_id"
	if table == "shops" {
		col = "id"
	}
	return query(ctx, sc, fmt.Sprintf(`SELECT %s FROM %s`, col, table), nil, pgx.RowTo[int64])
}

func TestEveryShopTableHasAPolicy(t *testing.T) {
	st, pool, _, _ := twoShops(t)
	ctx := context.Background()
	app, system := roles(t, st)
	rows, err := pool.Query(ctx, `
SELECT c.relname, c.relrowsecurity, c.relforcerowsecurity,
       (SELECT count(*) = 2 AND count(*) FILTER (WHERE p.cmd = 'ALL' AND (
          (p.policyname = 'shop_isolation' AND p.roles = ARRAY[$1]::name[]) OR
          (p.policyname = 'system_access' AND p.roles = ARRAY[$2]::name[]))) = 2
        FROM pg_policies p WHERE p.schemaname = n.nspname AND p.tablename = c.relname AND p.permissive = 'PERMISSIVE')
FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = current_schema() AND c.relkind = 'r' AND c.relname NOT IN ('admin_audit', 'contact_state', 'email_codes') ORDER BY 1`, app, system)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for rows.Next() {
		var name string
		var enabled, forced, policy bool
		if err := rows.Scan(&name, &enabled, &forced, &policy); err != nil {
			t.Fatal(err)
		}
		if !enabled || !forced || !policy {
			t.Errorf("%s: rls enabled %v, forced %v, policy %v", name, enabled, forced, policy)
		}
		names = append(names, name)
	}
	if want := append([]string{"shops"}, shopTables...); !slices.Equal(names, slices.Sorted(slices.Values(want))) {
		t.Fatalf("tables %v, the tests cover %v", names, want)
	}
}

func TestInShopSeesOnlyItsShop(t *testing.T) {
	st, _, a, b := twoShops(t)
	ctx := context.Background()
	for _, shop := range []int64{a, b} {
		for _, table := range append([]string{"shops"}, shopTables...) {
			ids, err := shopIDs(ctx, st.shop(shop), table)
			if err != nil {
				t.Fatal(table, err)
			}
			if len(ids) == 0 {
				t.Errorf("shop %d sees no rows in %s", shop, table)
			}
			for _, id := range ids {
				if id != shop {
					t.Errorf("shop %d sees a row of shop %d in %s", shop, id, table)
				}
			}
		}
	}
}

func TestInSystemSeesEveryShop(t *testing.T) {
	st, _, a, b := twoShops(t)
	ctx := context.Background()
	for _, table := range append([]string{"shops"}, shopTables...) {
		ids, err := shopIDs(ctx, st.system(), table)
		if err != nil {
			t.Fatal(table, err)
		}
		if !slices.Contains(ids, a) || !slices.Contains(ids, b) {
			t.Errorf("the system role sees %v in %s, want both %d and %d", ids, table, a, b)
		}
	}
}

func TestNoShopSeesNothing(t *testing.T) {
	st, pool, _, _ := twoShops(t)
	ctx := context.Background()
	for _, table := range append([]string{"shops"}, shopTables...) {
		for _, shop := range []int64{0, -1} {
			ids, err := shopIDs(ctx, st.shop(shop), table)
			if err != nil || len(ids) > 0 {
				t.Errorf("shop %d sees %v in %s (err %v)", shop, ids, table, err)
			}
		}
	}

	app, _ := roles(t, st)
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, `BEGIN; SELECT set_config('app.shop_id', '1', true); COMMIT`); err != nil {
		t.Fatal(err)
	}
	for _, table := range append([]string{"shops"}, shopTables...) {
		var n int
		err := pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "SET LOCAL ROLE "+pgx.Identifier{app}.Sanitize()); err != nil {
				return err
			}
			return tx.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&n)
		})
		if err != nil || n != 0 {
			t.Errorf("the app role with no shop set sees %d rows in %s (err %v)", n, table, err)
		}
	}
}

func rlsDenied(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "42501"
}

func TestWritesIntoAnotherShopAreRefused(t *testing.T) {
	st, _, a, b := twoShops(t)
	ctx := context.Background()
	for _, table := range shopTables {
		var row []byte
		if err := st.system().row(ctx, fmt.Sprintf(`SELECT to_jsonb(t) FROM %s t WHERE shop_id = $1 LIMIT 1`, table), b).Scan(&row); err != nil {
			t.Fatal(table, err)
		}
		_, err := st.shop(a).exec(ctx, fmt.Sprintf(`INSERT INTO %[1]s SELECT * FROM jsonb_populate_record(NULL::%[1]s, $1)`, table), row)
		if !rlsDenied(err) {
			t.Errorf("insert into %s with shop %d's id while in shop %d: %v", table, b, a, err)
		}
		_, err = st.shop(a).exec(ctx, fmt.Sprintf(`UPDATE %s SET shop_id = $1`, table), b)
		if !rlsDenied(err) {
			t.Errorf("moving shop %d's %s rows to shop %d: %v", a, table, b, err)
		}
		tag, err := st.shop(a).exec(ctx, fmt.Sprintf(`DELETE FROM %s WHERE shop_id = $1`, table), b)
		if (err != nil || tag.RowsAffected() != 0) && !rlsDenied(err) {
			t.Errorf("shop %d deleted %d of shop %d's %s rows (err %v)", a, tag.RowsAffected(), b, table, err)
		}
	}
	tag, err := st.shop(a).exec(ctx, `UPDATE shops SET name = 'taken' WHERE id = $1`, b)
	if err != nil || tag.RowsAffected() != 0 {
		t.Errorf("shop %d renamed shop %d: %d rows, err %v", a, b, tag.RowsAffected(), err)
	}
	if _, err := st.shop(a).exec(ctx, `INSERT INTO shops (phone) VALUES ('+913333333333')`); !rlsDenied(err) {
		t.Errorf("the app role created a shop: %v", err)
	}
	if _, err := st.shop(a).exec(ctx, `DELETE FROM shops WHERE id = $1`, a); !rlsDenied(err) {
		t.Errorf("the app role deleted its shop: %v", err)
	}
	for _, set := range []string{"is_demo = TRUE", "phone = '+914444444444'", "id = id"} {
		if _, err := st.shop(a).exec(ctx, `UPDATE shops SET `+set+` WHERE id = $1`, a); !rlsDenied(err) {
			t.Errorf("the app role ran SET %s on its shop: %v", set, err)
		}
	}
	if err := st.SetLang(ctx, b, "en"); err != nil {
		t.Fatal(err)
	}
	sh, err := st.Shop(ctx, b)
	if err != nil {
		t.Fatal(err)
	}
	if sh.Name != "" || sh.Lang != "en" {
		t.Errorf("shop %d after shop %d's writes: %+v", b, a, sh)
	}
}

func TestRoles(t *testing.T) {
	st, pool, a, _ := twoShops(t)
	ctx := context.Background()
	app, system := roles(t, st)
	var appSuper, appBypass, appLogin, sysBypass, sysLogin bool
	if err := pool.QueryRow(ctx, `
SELECT a.rolsuper, a.rolbypassrls, a.rolcanlogin, s.rolbypassrls, s.rolcanlogin
FROM pg_roles a, pg_roles s WHERE a.rolname = $1 AND s.rolname = $2`, app, system).
		Scan(&appSuper, &appBypass, &appLogin, &sysBypass, &sysLogin); err != nil {
		t.Fatal(err)
	}
	if appSuper || appBypass || appLogin || sysBypass || sysLogin {
		t.Fatalf("app role super %v bypassrls %v login %v, system role bypassrls %v login %v", appSuper, appBypass, appLogin, sysBypass, sysLogin)
	}
	var user, super, shop string
	if err := st.shop(a).row(ctx, `SELECT current_user, current_setting('is_superuser'), current_setting('app.shop_id')`).Scan(&user, &super, &shop); err != nil {
		t.Fatal(err)
	}
	if user != app || super != "off" || shop != fmt.Sprint(a) {
		t.Errorf("inShop runs as %s (superuser %s) in shop %s", user, super, shop)
	}
	if err := st.system().row(ctx, `SELECT current_user`).Scan(&user); err != nil || user != system {
		t.Errorf("inSystem runs as %s (err %v)", user, err)
	}
}

func TestPooledConnectionsKeepNoShop(t *testing.T) {
	_, pool, a, b := twoShops(t)
	ctx := context.Background()
	cfg := pool.Config().Copy()
	cfg.MaxConns = 2
	small, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer small.Close()
	st := New(small)

	var wg sync.WaitGroup
	errs := make(chan error, 100)
	for g := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 50 {
				shop := []int64{a, b}[(g+i)%2]
				var ids []int64
				var got string
				err := st.inShop(ctx, shop, func(tx pgx.Tx) error {
					if err := tx.QueryRow(ctx, `SELECT current_setting('app.shop_id')`).Scan(&got); err != nil {
						return err
					}
					rows, err := tx.Query(ctx, `SELECT shop_id FROM customers UNION ALL SELECT shop_id FROM entries UNION ALL SELECT id FROM shops`)
					if err != nil {
						return err
					}
					ids, err = pgx.CollectRows(rows, pgx.RowTo[int64])
					return err
				})
				if err == nil && (got != fmt.Sprint(shop) || len(ids) != 3 || slices.ContainsFunc(ids, func(id int64) bool { return id != shop })) {
					err = fmt.Errorf("shop %d saw app.shop_id %s and rows %v", shop, got, ids)
				}
				if err == nil {
					var custs []Customer
					custs, err = st.Customers(ctx, shop)
					if err == nil && len(custs) != 1 {
						err = fmt.Errorf("shop %d has %d customers", shop, len(custs))
					}
				}
				if err != nil {
					errs <- err
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}

	conns := make([]*pgxpool.Conn, 0, 2)
	for range 2 {
		conn, err := small.Acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}
		conns = append(conns, conn)
		var user, sessionUser string
		var shop *string
		if err := conn.QueryRow(ctx, `SELECT current_user, session_user, NULLIF(current_setting('app.shop_id', true), '')`).Scan(&user, &sessionUser, &shop); err != nil {
			t.Fatal(err)
		}
		if user != sessionUser || shop != nil {
			t.Errorf("a pooled connection kept role %s and shop %v", user, shop)
		}
	}
	for _, c := range conns {
		c.Release()
	}
}

// TestAdminAuditIsSystemOnly keeps the admin audit log out of every shop's reach: the app role has no
// grant on it, and the system role can only add and read lines.
func TestAdminAuditIsSystemOnly(t *testing.T) {
	st, pool, a, _ := twoShops(t)
	ctx := context.Background()
	_, system := roles(t, st)
	if _, err := st.system().exec(ctx, `INSERT INTO admin_audit (action, shop_id, actor) VALUES ('mark_paid', $1, 'admin')`, a); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := st.system().row(ctx, `SELECT count(*) FROM admin_audit`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("the system role sees %d audit lines (err %v)", n, err)
	}
	for _, sql := range []string{
		`SELECT count(*) FROM admin_audit`,
		`INSERT INTO admin_audit (action, shop_id) VALUES ('mark_paid', ` + fmt.Sprint(a) + `)`,
		`UPDATE admin_audit SET actor = 'x'`,
		`DELETE FROM admin_audit`,
	} {
		if _, err := st.shop(a).exec(ctx, sql); !rlsDenied(err) {
			t.Errorf("the app role in shop %d ran %q: %v", a, sql, err)
		}
	}
	for _, sql := range []string{`UPDATE admin_audit SET actor = 'x'`, `DELETE FROM admin_audit`, `TRUNCATE admin_audit`} {
		if _, err := st.system().exec(ctx, sql); !rlsDenied(err) {
			t.Errorf("the system role ran %q: %v", sql, err)
		}
	}

	var enabled, forced bool
	if err := pool.QueryRow(ctx, `SELECT relrowsecurity, relforcerowsecurity FROM pg_class WHERE oid = 'admin_audit'::regclass`).Scan(&enabled, &forced); err != nil {
		t.Fatal(err)
	}
	if !enabled || !forced {
		t.Errorf("admin_audit rls enabled %v, forced %v", enabled, forced)
	}
	policies := func() []string {
		t.Helper()
		rows, err := pool.Query(ctx, `SELECT policyname || ' ' || array_to_string(roles, ',') FROM pg_policies WHERE tablename = 'admin_audit' ORDER BY 1`)
		if err != nil {
			t.Fatal(err)
		}
		list, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		return list
	}
	want := []string{"admin_audit_system " + system}
	if got := policies(); !slices.Equal(got, want) {
		t.Fatalf("admin_audit policies %v, want %v", got, want)
	}
	if _, err := pool.Exec(ctx, `CREATE POLICY leak ON admin_audit USING (true)`); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if got := policies(); !slices.Equal(got, want) {
		t.Fatalf("after migrate with an extra policy, admin_audit policies %v, want %v", got, want)
	}
}

func TestEmailCodesAreSystemOnly(t *testing.T) {
	st, pool, a, _ := twoShops(t)
	ctx := context.Background()
	_, system := roles(t, st)
	if _, err := st.system().exec(ctx, `INSERT INTO email_codes (email, purpose, code_hash, expires_at) VALUES ('ramesh@example.com', 'login', 'h', now() + interval '10 minutes')`); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		`SELECT count(*) FROM email_codes`,
		`INSERT INTO email_codes (email, purpose, code_hash, expires_at) VALUES ('x@example.com', 'login', 'h', now())`,
		`UPDATE email_codes SET tries = 0`,
		`DELETE FROM email_codes`,
	} {
		if _, err := st.shop(a).exec(ctx, sql); !rlsDenied(err) {
			t.Errorf("the app role in shop %d ran %q: %v", a, sql, err)
		}
	}
	if _, err := st.system().exec(ctx, `TRUNCATE email_codes`); !rlsDenied(err) {
		t.Errorf("the system role truncated email_codes: %v", err)
	}
	var enabled, forced bool
	if err := pool.QueryRow(ctx, `SELECT relrowsecurity, relforcerowsecurity FROM pg_class WHERE oid = 'email_codes'::regclass`).Scan(&enabled, &forced); err != nil {
		t.Fatal(err)
	}
	if !enabled || !forced {
		t.Errorf("email_codes rls enabled %v, forced %v", enabled, forced)
	}
	policies := func() []string {
		t.Helper()
		rows, err := pool.Query(ctx, `SELECT policyname || ' ' || array_to_string(roles, ',') FROM pg_policies WHERE tablename = 'email_codes' ORDER BY 1`)
		if err != nil {
			t.Fatal(err)
		}
		list, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		return list
	}
	want := []string{"email_codes_system " + system}
	if got := policies(); !slices.Equal(got, want) {
		t.Fatalf("email_codes policies %v, want %v", got, want)
	}
	if _, err := pool.Exec(ctx, `CREATE POLICY leak ON email_codes USING (true)`); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if got := policies(); !slices.Equal(got, want) {
		t.Fatalf("after migrate with an extra policy, email_codes policies %v, want %v", got, want)
	}
}
