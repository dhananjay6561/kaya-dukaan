package db_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dhananjay6561/kaya-dukaan/internal/db"
	"github.com/dhananjay6561/kaya-dukaan/internal/dbtest"
	"github.com/dhananjay6561/kaya-dukaan/internal/store"
)

func policies(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `
SELECT count(*) FROM pg_policies p JOIN pg_class c ON c.relname = p.tablename
WHERE p.schemaname = current_schema() AND p.policyname IN ('shop_isolation', 'system_access') AND c.relrowsecurity AND c.relforcerowsecurity`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func policyIDs(t *testing.T, pool *pgxpool.Pool) []uint32 {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT oid FROM pg_policy ORDER BY oid`)
	if err != nil {
		t.Fatal(err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uint32])
	if err != nil {
		t.Fatal(err)
	}
	return ids
}

func TestMigrateTwice(t *testing.T) {
	pool := dbtest.New(t)
	before := policyIDs(t, pool)
	if err := db.Migrate(context.Background(), pool); err != nil {
		t.Fatal(err)
	}
	if n := policies(t, pool); n != 36 {
		t.Fatalf("%d shop policies, want 36", n)
	}
	if after := policyIDs(t, pool); !slices.Equal(before, after) {
		t.Fatalf("a second migrate made the policies again: %v, then %v", before, after)
	}

	ctx := context.Background()
	if _, err := pool.Exec(ctx, `ALTER POLICY shop_isolation ON customers USING (true); ALTER TABLE entries NO FORCE ROW LEVEL SECURITY`); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if n := policies(t, pool); n != 36 {
		t.Fatalf("after a drift, %d shop policies, want 36", n)
	}
	var qual string
	if err := pool.QueryRow(ctx, `SELECT qual FROM pg_policies WHERE tablename = 'customers' AND policyname = 'shop_isolation'`).Scan(&qual); err != nil || qual == "true" {
		t.Fatalf("migrate left the changed policy as %q (err %v)", qual, err)
	}

	if _, err := pool.Exec(ctx, `
CREATE POLICY leak ON customers USING (true);
CREATE POLICY narrow ON customers AS RESTRICTIVE USING (name <> '')`); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	rows, err := pool.Query(ctx, `SELECT policyname FROM pg_policies WHERE tablename = 'customers' ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"narrow", "shop_isolation", "system_access"}; !slices.Equal(names, want) {
		t.Fatalf("customers policies after migrate: %v, want %v (the extra permissive one dropped, the restrictive one kept)", names, want)
	}
}

func TestMigrateDatabaseFromBeforeRLS(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Empty(t)
	if _, err := pool.Exec(ctx, db.Schema); err != nil {
		t.Fatal(err)
	}
	var a, b int64
	if err := pool.QueryRow(ctx, `
WITH s AS (INSERT INTO shops (name, phone) VALUES ('A', '+911'), ('B', '+912') RETURNING id),
     c AS (INSERT INTO customers (shop_id, name) SELECT id, 'Ramesh' FROM s RETURNING shop_id)
SELECT min(shop_id), max(shop_id) FROM c`).Scan(&a, &b); err != nil {
		t.Fatal(err)
	}
	if n := policies(t, pool); n != 0 {
		t.Fatalf("the old database already has %d policies", n)
	}
	for range 2 {
		if err := db.Migrate(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	if n := policies(t, pool); n != 36 {
		t.Fatalf("%d shop policies, want 36", n)
	}
	st := store.New(pool)
	for _, shop := range []int64{a, b} {
		list, err := st.Customers(ctx, shop)
		if err != nil || len(list) != 1 {
			t.Fatalf("shop %d: %d customers, err %v", shop, len(list), err)
		}
	}
}

type owner struct {
	name  string
	url   string
	pool  *pgxpool.Pool
	admin *pgxpool.Pool
}

// newOwner makes a login role that is not a superuser and a database it owns, as a managed Postgres
// would give the app, and drops both (and the database's roles) afterwards.
func newOwner(t *testing.T, attrs string) *owner {
	t.Helper()
	admin := os.Getenv("KD_TEST_DB")
	if admin == "" {
		t.Skip("set KD_TEST_DB to run tests against Postgres")
	}
	ctx := context.Background()
	adminPool, err := pgxpool.New(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(adminPool.Close)
	var super bool
	if err := adminPool.QueryRow(ctx, `SELECT rolsuper FROM pg_roles WHERE rolname = current_user`).Scan(&super); err != nil || !super {
		t.Skip("KD_TEST_DB is not a superuser")
	}
	name := fmt.Sprintf("kd_owner_%d", rand.Int63())
	app, system := db.Roles(name)
	for _, q := range []string{
		`CREATE ROLE ` + name + ` LOGIN ` + attrs + ` PASSWORD 'owner'`,
		`CREATE DATABASE ` + name + ` OWNER ` + name,
	} {
		if _, err := adminPool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	u, err := url.Parse(admin)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword(name, "owner")
	u.Path = "/" + name
	pool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		for _, q := range []string{
			`DROP DATABASE IF EXISTS ` + name + ` WITH (FORCE)`,
			`DROP ROLE IF EXISTS ` + app + `, ` + system,
			`DROP OWNED BY ` + name,
			`DROP ROLE IF EXISTS ` + name,
		} {
			if _, err := adminPool.Exec(context.Background(), q); err != nil {
				t.Log(q, err)
			}
		}
	})
	return &owner{name: name, url: u.String(), pool: pool, admin: adminPool}
}

// works checks the store runs on the owner's database while the owner's own unscoped queries see nothing.
func (o *owner) works(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	st := store.New(o.pool)
	shop, err := st.CreateShop(ctx, "+913")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateCustomer(ctx, shop.ID, "Ramesh", []string{"ramesh"}); err != nil {
		t.Fatal(err)
	}
	if list, err := st.Customers(ctx, shop.ID); err != nil || len(list) != 1 {
		t.Fatalf("%d customers, err %v", len(list), err)
	}
	var n int
	if err := o.pool.QueryRow(ctx, `SELECT count(*) FROM customers`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("the owner's unscoped query saw %d customers (err %v)", n, err)
	}
}

func TestMigrateAsCreateRoleOwner(t *testing.T) {
	o := newOwner(t, "CREATEROLE")
	for range 2 {
		if err := db.Migrate(context.Background(), o.pool); err != nil {
			t.Fatal(err)
		}
	}
	o.works(t)
}

func TestMigrateWithoutTheRoles(t *testing.T) {
	ctx := context.Background()
	o := newOwner(t, "")
	app, system := db.Roles(o.name)
	err := db.Migrate(ctx, o.pool)
	if err == nil || !strings.Contains(err.Error(), "needs the roles "+app+" and "+system) {
		t.Fatalf("migrate with no roles and no CREATEROLE: %v", err)
	}
	t.Log(err)
	if _, err := o.admin.Exec(ctx, `CREATE ROLE `+app+` NOLOGIN; CREATE ROLE `+system+` NOLOGIN`); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx, o.pool); err == nil {
		t.Fatal("migrate passed while the owner is not a member of the roles")
	}
	if _, err := o.admin.Exec(ctx, `GRANT `+app+`, `+system+` TO `+o.name+` WITH INHERIT FALSE`); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx, o.pool); err != nil {
		t.Fatal(err)
	}
	o.works(t)
}

func TestMigrateRefusesAnInheritedSystemRole(t *testing.T) {
	ctx := context.Background()
	o := newOwner(t, "")
	app, system := db.Roles(o.name)
	if _, err := o.admin.Exec(ctx, `CREATE ROLE `+app+` NOLOGIN; CREATE ROLE `+system+` NOLOGIN; GRANT `+app+`, `+system+` TO `+o.name); err != nil {
		t.Fatal(err)
	}
	err := db.Migrate(ctx, o.pool)
	if err == nil || !strings.Contains(err.Error(), "inherits "+system) {
		t.Fatalf("migrate with an inherited system role: %v", err)
	}
}

func TestTwoDatabasesStayApart(t *testing.T) {
	ctx := context.Background()
	one, two := newOwner(t, "CREATEROLE"), newOwner(t, "CREATEROLE")
	for _, o := range []*owner{one, two} {
		if err := db.Migrate(ctx, o.pool); err != nil {
			t.Fatal(err)
		}
		o.works(t)
	}

	u, err := url.Parse(one.url)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + two.name
	conn, err := pgx.Connect(ctx, u.String())
	if err == nil {
		_ = conn.Close(ctx)
		t.Fatalf("%s connected to %s", one.name, two.name)
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Fatalf("%s connecting to %s: %v", one.name, two.name, err)
	}

	app, system := db.Roles(two.name)
	for _, role := range []string{app, system} {
		err := pgx.BeginFunc(ctx, one.pool, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "SET LOCAL ROLE "+pgx.Identifier{role}.Sanitize())
			return err
		})
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Errorf("%s switching to %s: %v", one.name, role, err)
		}
	}
}

func TestMigrateRefusesUnsafeRoles(t *testing.T) {
	ctx := context.Background()
	for _, which := range []string{"app", "system"} {
		for _, attr := range []string{"LOGIN", "SUPERUSER", "BYPASSRLS"} {
			t.Run(which+" "+attr, func(t *testing.T) {
				pool := dbtest.Empty(t)
				var name string
				if err := pool.QueryRow(ctx, `SELECT current_database()`).Scan(&name); err != nil {
					t.Fatal(err)
				}
				app, system := db.Roles(name)
				role := map[string]string{"app": app, "system": system}[which]
				if _, err := pool.Exec(ctx, `CREATE ROLE `+role+` `+attr); err != nil {
					t.Fatal(err)
				}
				err := db.Migrate(ctx, pool)
				if err == nil || !strings.Contains(err.Error(), "role "+role+" already exists") {
					t.Fatalf("migrate with %s %s: %v", role, attr, err)
				}
				var granted bool
				if err := pool.QueryRow(ctx, `SELECT has_table_privilege($1, 'customers', 'SELECT')`, role).Scan(&granted); err != nil {
					t.Fatal(err)
				}
				if granted && attr != "SUPERUSER" {
					t.Errorf("%s was granted the shop tables before being refused", role)
				}
			})
		}
	}
}

func publicCanConnect(t *testing.T, pool *pgxpool.Pool, database string) bool {
	t.Helper()
	var ok bool
	if err := pool.QueryRow(context.Background(), `
SELECT EXISTS (SELECT 1 FROM pg_database d, aclexplode(COALESCE(d.datacl, acldefault('d', d.datdba))) a
               WHERE d.datname = $1 AND a.grantee = 0 AND a.privilege_type = 'CONNECT')`, database).Scan(&ok); err != nil {
		t.Fatal(err)
	}
	return ok
}

// TestConnectIsRevokedOnlyByTheOwner keeps a superuser pointed at someone else's database (the shared
// postgres one, say) from locking everyone else out of it.
func TestConnectIsRevokedOnlyByTheOwner(t *testing.T) {
	ctx := context.Background()
	o := newOwner(t, "")
	u, err := url.Parse(os.Getenv("KD_TEST_DB"))
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + o.name
	super, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer super.Close()
	if err := db.Migrate(ctx, super); err != nil {
		t.Fatal(err)
	}
	if !publicCanConnect(t, super, o.name) {
		t.Fatalf("a superuser that does not own %s revoked connect on it", o.name)
	}

	mine := dbtest.New(t)
	var name string
	if err := mine.QueryRow(ctx, `SELECT current_database()`).Scan(&name); err != nil {
		t.Fatal(err)
	}
	if publicCanConnect(t, mine, name) {
		t.Fatalf("the owner's migrate left connect on %s open to public", name)
	}
}

// asSystem runs sql as the database's system role, which a login that is not a superuser needs to see shops.
func asSystem(t *testing.T, pool *pgxpool.Pool, sql string, dest ...any) {
	t.Helper()
	ctx := context.Background()
	var database string
	if err := pool.QueryRow(ctx, `SELECT current_database()`).Scan(&database); err != nil {
		t.Fatal(err)
	}
	_, system := db.Roles(database)
	err := pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{BeginQuery: "BEGIN; SET LOCAL ROLE " + pgx.Identifier{system}.Sanitize()}, func(tx pgx.Tx) error {
		if len(dest) > 0 {
			return tx.QueryRow(ctx, sql).Scan(dest...)
		}
		_, err := tx.Exec(ctx, sql)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestMigrateGivesOldShopsAnOwner(t *testing.T) {
	ctx := context.Background()
	super := dbtest.New(t)
	o := newOwner(t, "CREATEROLE")
	if err := db.Migrate(ctx, o.pool); err != nil {
		t.Fatal(err)
	}
	for name, pool := range map[string]*pgxpool.Pool{"superuser": super, "owner": o.pool} {
		t.Run(name, func(t *testing.T) {
			asSystem(t, pool, `
WITH s AS (INSERT INTO shops (name, phone) VALUES ('A', '911'), ('B', '912'), ('C', NULL), ('D', '914'), ('E', '915') RETURNING id, name)
INSERT INTO shop_members (shop_id, phone, role)
SELECT id, CASE name WHEN 'D' THEN '914' ELSE '915' END, CASE name WHEN 'D' THEN 'owner' ELSE 'helper' END FROM s WHERE name IN ('A', 'D')`)
			var before string
			for i := range 2 {
				if err := db.Migrate(ctx, pool); err != nil {
					t.Fatal(err)
				}
				var got string
				asSystem(t, pool, `
SELECT string_agg(s.name || ':' || COALESCE(m.role || ' ' || m.phone || ' #' || m.id, '-'), ', ' ORDER BY s.name, m.role)
FROM shops s LEFT JOIN shop_members m ON m.shop_id = s.id`, &got)
				if i == 1 && got != before {
					t.Fatalf("a second migrate changed the members:\n%s\n%s", before, got)
				}
				before = got
			}
			want := []string{"A:helper 915", "A:owner 911", "B:owner 912", "C:-", "D:owner 914", "E:owner 915"}
			parts := strings.Split(before, ", ")
			for i := range parts {
				parts[i], _, _ = strings.Cut(parts[i], " #")
			}
			if !slices.Equal(parts, want) {
				t.Fatalf("members after migrate: %v, want %v (E's owner is also A's helper)", parts, want)
			}
			shops, err := store.New(pool).PhoneShops(ctx, "915")
			if err != nil || len(shops) != 2 || shops[0].Shop.Name != "A" {
				t.Fatalf("915's shops after migrate: %+v (err %v), want A, the shop it was helping in, first", shops, err)
			}
		})
	}
}

func TestMigrateLetsANumberOwnTwoShops(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	if _, err := pool.Exec(ctx, `
DROP INDEX shop_members_shop_phone;
CREATE UNIQUE INDEX shop_members_phone ON shop_members (phone) WHERE removed_at IS NULL;
ALTER TABLE shops ADD CONSTRAINT shops_phone_key UNIQUE (phone);
ALTER TABLE shop_members DROP COLUMN active_at`); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := db.Migrate(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	var got string
	if err := pool.QueryRow(ctx, `
SELECT string_agg(indexname, ',' ORDER BY indexname) FROM pg_indexes
WHERE tablename = 'shop_members' AND indexname LIKE 'shop_members_%phone%'`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != "shop_members_by_phone,shop_members_shop_phone" {
		t.Fatalf("phone indexes after migrate: %s", got)
	}
	asSystem(t, pool, `
WITH s AS (INSERT INTO shops (name, phone) VALUES ('A', '911'), ('B', '911') RETURNING id)
INSERT INTO shop_members (shop_id, phone, role, active_at) SELECT id, '911', 'owner', now() FROM s`)
}

func TestMigrateTurnsWholeNumberStockIntoDecimals(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	if _, err := pool.Exec(ctx, `
ALTER TABLE products ALTER COLUMN stock TYPE INT, ALTER COLUMN reorder_level TYPE INT, ALTER COLUMN reorder_qty TYPE INT, DROP COLUMN packs;
ALTER TABLE orders ALTER COLUMN qty TYPE INT;
ALTER TABLE stock_moves ALTER COLUMN delta TYPE INT`); err != nil {
		t.Fatal(err)
	}
	asSystem(t, pool, `
WITH s AS (INSERT INTO shops (name) VALUES ('Old Kirana') RETURNING id),
     d AS (INSERT INTO distributors (shop_id, name) SELECT id, 'Gupta Traders' FROM s RETURNING id, shop_id),
     p AS (INSERT INTO products (shop_id, name, unit, stock, reorder_level, reorder_qty, distributor_id) SELECT shop_id, 'Cheeni', 'bori', 2147483647, 3, 5, id FROM d RETURNING id, shop_id, distributor_id),
     o AS (INSERT INTO orders (shop_id, distributor_id, product_id, qty, unit, message) SELECT shop_id, distributor_id, id, 5, 'bori', 'order' FROM p)
INSERT INTO stock_moves (shop_id, product_id, delta) SELECT shop_id, id, -2 FROM p`)
	for range 2 {
		if err := db.Migrate(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	var types string
	if err := pool.QueryRow(ctx, `
SELECT string_agg(attrelid::regclass || '.' || attname || ' ' || format_type(atttypid, atttypmod), ', ' ORDER BY attrelid::regclass::text, attname)
FROM pg_attribute WHERE (attrelid, attname) IN (('products'::regclass, 'stock'), ('products'::regclass, 'reorder_level'), ('products'::regclass, 'reorder_qty'),
       ('products'::regclass, 'packs'), ('orders'::regclass, 'qty'), ('stock_moves'::regclass, 'delta'))`).Scan(&types); err != nil {
		t.Fatal(err)
	}
	if want := "orders.qty numeric(18,6), products.packs jsonb, products.reorder_level numeric(18,6), products.reorder_qty numeric(18,6), products.stock numeric(18,6), stock_moves.delta numeric(18,6)"; types != want {
		t.Fatalf("columns after migrate:\n%s\nwant\n%s", types, want)
	}
	var kept string
	asSystem(t, pool, `
SELECT p.stock || ' ' || p.reorder_level || ' ' || p.reorder_qty || ' ' || p.packs || ' ' || o.qty || ' ' || m.delta
FROM products p JOIN orders o ON o.product_id = p.id JOIN stock_moves m ON m.product_id = p.id`, &kept)
	if kept != "2147483647.000000 3.000000 5.000000 {} 5.000000 -2.000000" {
		t.Fatalf("values after migrate: %s", kept)
	}
}

func TestOldRowsThatBreakACheckDoNotStopAStart(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	validated := func() bool {
		var ok bool
		if err := pool.QueryRow(ctx, `SELECT convalidated FROM pg_constraint WHERE conname = 'orders_status_check'`).Scan(&ok); err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if !validated() {
		t.Fatal("the check on a new database is not validated")
	}
	if _, err := pool.Exec(ctx, `
ALTER TABLE orders DROP CONSTRAINT orders_status_check;
WITH s AS (INSERT INTO shops (name) VALUES ('A') RETURNING id),
     d AS (INSERT INTO distributors (shop_id, name) SELECT id, 'Gupta' FROM s RETURNING shop_id, id)
INSERT INTO orders (shop_id, distributor_id, qty, message, status) SELECT shop_id, id, 1, 'x', 'shipped' FROM d`); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatalf("an old row with an unknown status stopped the start: %v", err)
	}
	if validated() {
		t.Fatal("the check says it is validated though an old row breaks it")
	}
	var pgErr *pgconn.PgError
	if _, err := pool.Exec(ctx, `UPDATE orders SET status = 'lost'`); !errors.As(err, &pgErr) || pgErr.Code != "23514" {
		t.Fatalf("a new unknown status was written: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE orders SET status = 'confirmed'`); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if !validated() {
		t.Fatal("the check was not validated once every row passed")
	}
}

func TestTwoStartsAtOnceBothMigrate(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	for range 3 {
		errs := make(chan error, 4)
		for range 4 {
			go func() { errs <- db.Migrate(ctx, pool) }()
		}
		for range 4 {
			if err := <-errs; err != nil {
				t.Fatalf("a migrate run at the same time as others failed: %v", err)
			}
		}
	}
}

func TestACheckLeftUnvalidatedIsLogged(t *testing.T) {
	ctx := context.Background()
	setup := dbtest.New(t)
	if _, err := setup.Exec(ctx, `
ALTER TABLE reminders DROP CONSTRAINT reminders_status_check;
WITH s AS (INSERT INTO shops (name) VALUES ('A') RETURNING id),
     c AS (INSERT INTO customers (shop_id, name) SELECT id, 'Ramesh' FROM s RETURNING shop_id, id)
INSERT INTO reminders (shop_id, customer_id, amount, message, status) SELECT shop_id, id, 1, 'x', 'lost' FROM c`); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	pool, err := db.Open(ctx, setup.Config().ConnString(), slog.New(slog.NewTextHandler(&out, nil)))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "level=WARN") || !strings.Contains(out.String(), "reminders_status_check") {
		t.Fatalf("no warning about the unvalidated check in the log:\n%s", out.String())
	}
	if strings.Contains(out.String(), "skipping") {
		t.Fatalf("notices that are not warnings were logged:\n%s", out.String())
	}
}

func TestTwoOldDemoShopsDoNotStopAStart(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	index := func() bool {
		var ok bool
		if err := pool.QueryRow(ctx, `SELECT to_regclass('shops_one_demo') IS NOT NULL`).Scan(&ok); err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if _, err := pool.Exec(ctx, `DROP INDEX shops_one_demo; INSERT INTO shops (name, is_demo) VALUES ('A', TRUE), ('B', TRUE)`); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatalf("two old demo shops stopped the start: %v", err)
	}
	if index() {
		t.Fatal("the one demo shop index exists over two demo shops")
	}
	if _, err := pool.Exec(ctx, `DELETE FROM shops WHERE name = 'B'`); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if !index() {
		t.Fatal("the one demo shop index was not made once one demo shop was left")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO shops (name, is_demo) VALUES ('C', TRUE)`); err == nil {
		t.Fatal("a second demo shop was added")
	}
}

func TestMigrateFillsSentAtUnderRowSecurity(t *testing.T) {
	ctx := context.Background()
	o := newOwner(t, "CREATEROLE")
	if err := db.Migrate(ctx, o.pool); err != nil {
		t.Fatal(err)
	}
	asSystem(t, o.pool, `
WITH s AS (INSERT INTO shops (name) VALUES ('A') RETURNING id),
     c AS (INSERT INTO customers (shop_id, name) SELECT id, 'Ramesh' FROM s RETURNING shop_id, id),
     d AS (INSERT INTO distributors (shop_id, name) SELECT id, 'Gupta' FROM s RETURNING shop_id, id),
     r AS (INSERT INTO reminders (shop_id, customer_id, amount, message, status) SELECT shop_id, id, 1, 'x', 'sent' FROM c)
INSERT INTO orders (shop_id, distributor_id, qty, message, status) SELECT shop_id, id, 1, 'x', 'sent' FROM d`)
	if err := db.Migrate(ctx, o.pool); err != nil {
		t.Fatal(err)
	}
	var missing int
	asSystem(t, o.pool, `SELECT (SELECT count(*) FROM reminders WHERE sent_at IS NULL) + (SELECT count(*) FROM orders WHERE sent_at IS NULL)`, &missing)
	if missing != 0 {
		t.Fatalf("%d sent rows still have no sent_at after a migrate by a login that is not a superuser", missing)
	}
}

func TestAHeldLockDoesNotHoldAConnectionForGood(t *testing.T) {
	ctx := context.Background()
	setup := dbtest.New(t)
	u, err := url.Parse(setup.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("pool_max_conns", "1")
	u.RawQuery = q.Encode()
	pool, err := db.Open(ctx, u.String(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	holder, err := setup.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback(ctx) }()
	if _, err := holder.Exec(ctx, `LOCK TABLE messages IN ACCESS EXCLUSIVE MODE; SELECT pg_advisory_xact_lock(1801745767)`); err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	waited, cancel := context.WithTimeout(ctx, 8*time.Second)
	_, err = pool.Exec(waited, `SELECT count(*) FROM messages`)
	cancel()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "55P03" {
		t.Fatalf("a query behind a held lock: %v, want a lock timeout", err)
	}
	if took := time.Since(start); took > 6*time.Second {
		t.Fatalf("a query behind a held lock waited %s", took)
	}

	migrated := make(chan error, 1)
	go func() { migrated <- db.Migrate(ctx, pool) }()
	time.Sleep(4 * time.Second)
	if err := holder.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-migrated; err != nil {
		t.Fatalf("a start waiting for another start's migrate gave up: %v", err)
	}
	for setting, want := range map[string]string{"statement_timeout": "10s", "lock_timeout": "3s", "idle_in_transaction_session_timeout": "30s"} {
		var got string
		if err := pool.QueryRow(ctx, "SHOW "+setting).Scan(&got); err != nil || got != want {
			t.Fatalf("after migrate, %s is %q (%v), want %q", setting, got, err, want)
		}
	}
}

func TestAWrongPasswordOrMissingDatabaseStopsTheStartAtOnce(t *testing.T) {
	admin := os.Getenv("KD_TEST_DB")
	if admin == "" {
		t.Skip("set KD_TEST_DB to run tests against Postgres")
	}
	wrongPassword, err := url.Parse(admin)
	if err != nil {
		t.Fatal(err)
	}
	wrongPassword.User = url.UserPassword(wrongPassword.User.Username(), "not-the-password")
	noDatabase, _ := url.Parse(admin)
	noDatabase.Path = "/kd_no_such_database"
	for code, u := range map[string]*url.URL{"28P01": wrongPassword, "3D000": noDatabase} {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		start := time.Now()
		var out bytes.Buffer
		pool, err := db.Open(ctx, u.String(), slog.New(slog.NewTextHandler(&out, nil)))
		cancel()
		if pool != nil {
			pool.Close()
		}
		if err == nil || !strings.Contains(err.Error(), code) {
			t.Fatalf("%s: err %v", code, err)
		}
		if took := time.Since(start); took > 3*time.Second {
			t.Fatalf("%s: the start waited %s before giving up:\n%s", code, took, out.String())
		}
		if strings.Contains(out.String(), "waiting for postgres") {
			t.Fatalf("%s was waited on like a server still starting:\n%s", code, out.String())
		}
	}
}
