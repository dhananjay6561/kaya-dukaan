package db

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed schema.sql
var schema string

//go:embed roles.sql
var roles string

//go:embed rls.sql
var rls string

// timeouts keep one stuck query or held lock from taking a pooled connection for good, which with a
// small pool stalls every request. A setting given in the URL wins.
var timeouts = map[string]string{
	"statement_timeout":                   "10s",
	"lock_timeout":                        "3s",
	"idle_in_transaction_session_timeout": "30s",
}

func Open(ctx context.Context, url string, log *slog.Logger) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	for k, v := range timeouts {
		if _, set := cfg.ConnConfig.RuntimeParams[k]; !set {
			cfg.ConnConfig.RuntimeParams[k] = v
		}
	}
	cfg.ConnConfig.OnNotice = func(_ *pgconn.PgConn, n *pgconn.Notice) {
		if n.SeverityUnlocalized == "WARNING" {
			log.Warn("postgres", "message", n.Message)
		}
	}
	var lastErr error
	for attempt := 1; attempt <= 30; attempt++ {
		pool, err := pgxpool.NewWithConfig(ctx, cfg)
		if err == nil {
			if err = pool.Ping(ctx); err == nil {
				return pool, nil
			}
			pool.Close()
		}
		if permanent(err) {
			return nil, err
		}
		lastErr = err
		log.Info("waiting for postgres", "attempt", attempt, "err", err)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return nil, fmt.Errorf("postgres not reachable: %w", lastErr)
}

// permanent reports a start error that waiting does not fix: a wrong user or password, or no such database.
func permanent(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (pgErr.Code == "28P01" || pgErr.Code == "28000" || pgErr.Code == "3D000")
}

// Roles names the two roles row-level security uses in one database: the app role, which only
// sees the shop set for the transaction, and the system role for the few calls across shops. They
// are named after the database, so two databases on one server never share them.
func Roles(database string) (app, system string) {
	base := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' {
			return r
		}
		return '_'
	}, strings.ToLower(database))
	if base != database || len(base) > 40 {
		sum := sha256.Sum256([]byte(database))
		base = fmt.Sprintf("%.40s_%x", base, sum[:4])
	}
	return base + "_app", base + "_system"
}

// migrateLock is the advisory lock that lets one start migrate at a time; Postgres scopes it to the database.
const migrateLock = 0x6b647567

// Migrate creates the tables, the two roles and the row-level security policies. It refuses to
// finish when the roles cannot be set up, so the app never runs without them. Starts that run at
// once take turns, because concurrent DDL on the same objects fails with "tuple concurrently updated".
// It runs without Open's timeouts, since waiting for the other start and filling in a big table take longer.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, `SET statement_timeout = 0; SET lock_timeout = 0`); err != nil {
		return err
	}
	defer func() {
		reset, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		if _, err := conn.Exec(reset, `RESET statement_timeout; RESET lock_timeout`); err != nil {
			_ = conn.Conn().Close(reset)
		}
	}()
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, migrateLock); err != nil {
		return err
	}
	defer func() {
		unlock, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		if _, err := conn.Exec(unlock, `SELECT pg_advisory_unlock($1)`, migrateLock); err != nil {
			_ = conn.Conn().Close(unlock)
		}
	}()
	return migrate(ctx, conn)
}

func migrate(ctx context.Context, conn *pgxpool.Conn) error {
	var version int
	var shown string
	if err := conn.QueryRow(ctx, `SELECT current_setting('server_version_num')::int, current_setting('server_version')`).Scan(&version, &shown); err != nil {
		return err
	}
	if err := checkVersion(version, shown); err != nil {
		return err
	}
	if _, err := conn.Exec(ctx, schema); err != nil {
		return err
	}
	var database, user string
	if err := conn.QueryRow(ctx, `SELECT current_database(), current_user`).Scan(&database, &user); err != nil {
		return err
	}
	app, system := Roles(database)
	names := strings.NewReplacer("__APP__", app, "__SYSTEM__", system)
	if _, err := conn.Exec(ctx, names.Replace(roles)); err != nil {
		return rolesErr(app, system, user, err)
	}
	if err := checkRoles(ctx, conn, app, system, user); err != nil {
		return err
	}
	if _, err := conn.Exec(ctx, names.Replace(rls)); err != nil {
		return err
	}
	return backfill(ctx, conn, system)
}

// backfill fills in rows from before a column existed: an owner member for every shop with a phone
// and no owner, and sent_at for messages sent before it was kept. It runs as the system role,
// because row-level security hides every shop's rows from a login user that is not a superuser.
func backfill(ctx context.Context, conn *pgxpool.Conn, system string) error {
	return pgx.BeginTxFunc(ctx, conn, pgx.TxOptions{BeginQuery: "BEGIN; SET LOCAL ROLE " + pgx.Identifier{system}.Sanitize()}, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
INSERT INTO shop_members (shop_id, phone, role)
SELECT s.id, s.phone, 'owner' FROM shops s
WHERE s.phone IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM shop_members m WHERE m.shop_id = s.id AND m.role = 'owner' AND m.removed_at IS NULL)
ORDER BY s.id
ON CONFLICT DO NOTHING;
UPDATE reminders SET sent_at = created_at WHERE status = 'sent' AND sent_at IS NULL;
UPDATE orders SET sent_at = created_at WHERE status = 'sent' AND sent_at IS NULL`)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, undoHugeEntries)
		return err
	})
}

// undoHugeEntries marks entries above the ₹10 lakh cap as undone, with their undo actions, and
// logs each one. Older versions saved any amount the built-in parser read, and one huge entry made
// every load of its shop fail. Undone keeps the row, so a real one can be put back by hand. Once
// the check on entries is validated there can be none, so the table is not scanned again.
const undoHugeEntries = `
DO $$
DECLARE
    e record;
BEGIN
    IF EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid = 'entries'::regclass AND conname = 'entries_amount_cap' AND convalidated) THEN
        RETURN;
    END IF;
    FOR e IN UPDATE entries SET undone_at = now() WHERE amount > 1000000 AND undone_at IS NULL
        RETURNING id, shop_id, customer_id, amount
    LOOP
        UPDATE actions SET undone_at = now() WHERE shop_id = e.shop_id AND ref_table = 'entries' AND ref_id = e.id AND undone_at IS NULL;
        RAISE WARNING 'entry % of shop % (customer %) was % rupees, above the 10 lakh cap: marked undone', e.id, e.shop_id, e.customer_id, e.amount;
    END LOOP;
END $$`

func checkVersion(num int, shown string) error {
	if num < 160000 {
		return fmt.Errorf("kaya dukaan needs Postgres 16 or newer for its row-level security roles, this server is %s", shown)
	}
	return nil
}

func rolesErr(app, system, user string, err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Detail+pgErr.Hint != "" {
		err = fmt.Errorf("%w: %s", err, strings.TrimSpace(pgErr.Detail+" "+pgErr.Hint))
	}
	return fmt.Errorf("row-level security needs the roles %[1]s and %[2]s, and %[3]s must be "+
		"a member of both: give %[3]s CREATEROLE, or have a superuser run "+
		"CREATE ROLE %[1]s NOLOGIN; CREATE ROLE %[2]s NOLOGIN; GRANT %[1]s, %[2]s TO %[3]s WITH INHERIT FALSE: %[4]w", app, system, user, err)
}

func checkRoles(ctx context.Context, conn *pgxpool.Conn, app, system, user string) error {
	for _, role := range []string{app, system} {
		var super, bypass, login bool
		err := conn.QueryRow(ctx, `SELECT rolsuper, rolbypassrls, rolcanlogin FROM pg_roles WHERE rolname = $1`, role).Scan(&super, &bypass, &login)
		if err != nil {
			return rolesErr(app, system, user, err)
		}
		if super || bypass || login {
			return fmt.Errorf("role %[1]s already exists and is a superuser, has BYPASSRLS or can log in, so it is not used: "+
				"ALTER ROLE %[1]s NOSUPERUSER NOBYPASSRLS NOLOGIN, or drop it", role)
		}
	}
	var inherits bool
	err := conn.QueryRow(ctx, `
SELECT NOT u.rolsuper AND pg_has_role(u.oid, s.oid, 'USAGE') FROM pg_roles s, pg_roles u WHERE s.rolname = $1 AND u.rolname = current_user`,
		system).Scan(&inherits)
	if err != nil {
		return rolesErr(app, system, user, err)
	}
	if inherits {
		return fmt.Errorf("%[1]s inherits %[2]s, so it sees every shop without switching roles: "+
			"REVOKE %[2]s FROM %[1]s; GRANT %[2]s TO %[1]s WITH INHERIT FALSE", user, system)
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "SET LOCAL ROLE "+pgx.Identifier{app}.Sanitize()+"; SET LOCAL ROLE "+pgx.Identifier{system}.Sanitize()); err != nil {
		return rolesErr(app, system, user, err)
	}
	return nil
}
