CREATE TABLE IF NOT EXISTS shops (
    id          BIGSERIAL PRIMARY KEY,
    name        TEXT NOT NULL DEFAULT '',
    phone       TEXT,
    lang        TEXT NOT NULL DEFAULT 'hi',
    onboarded   BOOLEAN NOT NULL DEFAULT FALSE,
    paused      BOOLEAN NOT NULL DEFAULT FALSE,
    is_demo     BOOLEAN NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
ALTER TABLE shops ADD COLUMN IF NOT EXISTS owner_name TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS customers (
    id          BIGSERIAL PRIMARY KEY,
    shop_id     BIGINT NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    aliases     TEXT[] NOT NULL DEFAULT '{}',
    phone       TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS audio (
    id          BIGSERIAL PRIMARY KEY,
    shop_id     BIGINT NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
    mime        TEXT NOT NULL,
    data        BYTEA NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS entries (
    id          BIGSERIAL PRIMARY KEY,
    shop_id     BIGINT NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
    customer_id BIGINT NOT NULL REFERENCES customers(id) ON DELETE CASCADE,
    kind        TEXT NOT NULL CHECK (kind IN ('credit', 'payment')),
    amount      BIGINT NOT NULL CHECK (amount > 0),
    items       TEXT NOT NULL DEFAULT '',
    transcript  TEXT NOT NULL DEFAULT '',
    audio_id    BIGINT REFERENCES audio(id) ON DELETE SET NULL,
    source      TEXT NOT NULL DEFAULT 'web',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    undone_at   TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS entries_shop_customer ON entries (shop_id, customer_id, created_at DESC);

CREATE TABLE IF NOT EXISTS distributors (
    id          BIGSERIAL PRIMARY KEY,
    shop_id     BIGINT NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    phone       TEXT
);

CREATE TABLE IF NOT EXISTS products (
    id             BIGSERIAL PRIMARY KEY,
    shop_id        BIGINT NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
    name           TEXT NOT NULL,
    aliases        TEXT[] NOT NULL DEFAULT '{}',
    unit           TEXT NOT NULL DEFAULT '',
    stock          NUMERIC(18,6) NOT NULL DEFAULT 0,
    reorder_level  NUMERIC(18,6) NOT NULL DEFAULT 0,
    reorder_qty    NUMERIC(18,6) NOT NULL DEFAULT 0,
    distributor_id BIGINT REFERENCES distributors(id) ON DELETE SET NULL
);

CREATE TABLE IF NOT EXISTS orders (
    id             BIGSERIAL PRIMARY KEY,
    shop_id        BIGINT NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
    distributor_id BIGINT NOT NULL REFERENCES distributors(id) ON DELETE CASCADE,
    product_id     BIGINT REFERENCES products(id) ON DELETE SET NULL,
    qty            NUMERIC(18,6) NOT NULL,
    unit           TEXT NOT NULL DEFAULT '',
    message        TEXT NOT NULL,
    status         TEXT NOT NULL DEFAULT 'confirmed',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    undone_at      TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS reminders (
    id          BIGSERIAL PRIMARY KEY,
    shop_id     BIGINT NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
    customer_id BIGINT NOT NULL REFERENCES customers(id) ON DELETE CASCADE,
    amount      BIGINT NOT NULL,
    message     TEXT NOT NULL,
    status      TEXT NOT NULL DEFAULT 'approved',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS actions (
    id          BIGSERIAL PRIMARY KEY,
    shop_id     BIGINT NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
    kind        TEXT NOT NULL,
    summary     TEXT NOT NULL,
    ref_table   TEXT NOT NULL DEFAULT '',
    ref_id      BIGINT NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    undone_at   TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS pending (
    shop_id     BIGINT PRIMARY KEY REFERENCES shops(id) ON DELETE CASCADE,
    kind        TEXT NOT NULL,
    payload     JSONB NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS messages (
    id          BIGSERIAL PRIMARY KEY,
    shop_id     BIGINT NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
    role        TEXT NOT NULL CHECK (role IN ('owner', 'kaya')),
    text        TEXT NOT NULL,
    speak       TEXT NOT NULL DEFAULT '',
    lang        TEXT NOT NULL DEFAULT 'hi',
    audio_id    BIGINT REFERENCES audio(id) ON DELETE SET NULL,
    source      TEXT NOT NULL DEFAULT 'web',
    meta        JSONB NOT NULL DEFAULT '{}',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS messages_shop ON messages (shop_id, id DESC);

CREATE TABLE IF NOT EXISTS stock_moves (
    id          BIGSERIAL PRIMARY KEY,
    shop_id     BIGINT NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
    product_id  BIGINT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    delta       NUMERIC(18,6) NOT NULL,
    transcript  TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    undone_at   TIMESTAMPTZ
);

ALTER TABLE shops ADD COLUMN IF NOT EXISTS paid_until TIMESTAMPTZ;
ALTER TABLE shops ADD COLUMN IF NOT EXISTS plan TEXT NOT NULL DEFAULT 'trial';
ALTER TABLE shops ADD COLUMN IF NOT EXISTS admin_paused BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE shops ADD COLUMN IF NOT EXISTS due_warned_at TIMESTAMPTZ;
ALTER TABLE shops ADD COLUMN IF NOT EXISTS summary_on DATE;

CREATE INDEX IF NOT EXISTS customers_shop ON customers (shop_id);
CREATE INDEX IF NOT EXISTS products_shop ON products (shop_id);
CREATE INDEX IF NOT EXISTS distributors_shop ON distributors (shop_id);
CREATE INDEX IF NOT EXISTS orders_shop_created ON orders (shop_id, created_at DESC);
CREATE INDEX IF NOT EXISTS reminders_shop_created ON reminders (shop_id, created_at DESC);
CREATE INDEX IF NOT EXISTS actions_shop_id ON actions (shop_id, id DESC);
CREATE INDEX IF NOT EXISTS audio_shop ON audio (shop_id);
CREATE INDEX IF NOT EXISTS audio_shop_created ON audio (shop_id, created_at);
CREATE INDEX IF NOT EXISTS messages_audio ON messages (audio_id) WHERE audio_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS entries_audio ON entries (audio_id) WHERE audio_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS stock_moves_shop ON stock_moves (shop_id);

CREATE TABLE IF NOT EXISTS shop_members (
    id          BIGSERIAL PRIMARY KEY,
    shop_id     BIGINT NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
    phone       TEXT NOT NULL,
    role        TEXT NOT NULL CHECK (role IN ('owner', 'helper')),
    added_by    BIGINT REFERENCES shop_members(id) ON DELETE SET NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    removed_at  TIMESTAMPTZ
);
DROP INDEX IF EXISTS shop_members_phone;
CREATE UNIQUE INDEX IF NOT EXISTS shop_members_shop_phone ON shop_members (shop_id, phone) WHERE removed_at IS NULL;
CREATE INDEX IF NOT EXISTS shop_members_by_phone ON shop_members (phone) WHERE removed_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS shop_members_one_owner ON shop_members (shop_id) WHERE role = 'owner' AND removed_at IS NULL;
CREATE INDEX IF NOT EXISTS shop_members_shop ON shop_members (shop_id);

CREATE TABLE IF NOT EXISTS join_codes (
    shop_id     BIGINT PRIMARY KEY REFERENCES shops(id) ON DELETE CASCADE,
    code_hash   TEXT NOT NULL UNIQUE,
    created_by  BIGINT REFERENCES shop_members(id) ON DELETE SET NULL,
    expires_at  TIMESTAMPTZ NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE entries ADD COLUMN IF NOT EXISTS member_id BIGINT REFERENCES shop_members(id) ON DELETE SET NULL;
ALTER TABLE actions ADD COLUMN IF NOT EXISTS member_id BIGINT REFERENCES shop_members(id) ON DELETE SET NULL;
ALTER TABLE messages ADD COLUMN IF NOT EXISTS member_id BIGINT REFERENCES shop_members(id) ON DELETE SET NULL;
ALTER TABLE pending ADD COLUMN IF NOT EXISTS member_id BIGINT REFERENCES shop_members(id) ON DELETE SET NULL;
CREATE INDEX IF NOT EXISTS entries_member ON entries (member_id);
CREATE INDEX IF NOT EXISTS actions_member ON actions (member_id);
CREATE INDEX IF NOT EXISTS messages_member ON messages (member_id);
CREATE INDEX IF NOT EXISTS shop_members_added_by ON shop_members (added_by);
CREATE INDEX IF NOT EXISTS join_codes_created_by ON join_codes (created_by);

CREATE TABLE IF NOT EXISTS admin_audit (
    id          BIGSERIAL PRIMARY KEY,
    at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    action      TEXT NOT NULL,
    shop_id     BIGINT,
    detail      JSONB NOT NULL DEFAULT '{}',
    actor       TEXT NOT NULL DEFAULT ''
);

ALTER TABLE customers ADD COLUMN IF NOT EXISTS reminders_off_at TIMESTAMPTZ;
CREATE INDEX IF NOT EXISTS customers_phone_key ON customers ((ltrim(regexp_replace(phone, '[^0-9]', '', 'g'), '0')));
CREATE INDEX IF NOT EXISTS distributors_phone_key ON distributors ((ltrim(regexp_replace(phone, '[^0-9]', '', 'g'), '0')));

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid = 'messages'::regclass AND conname = 'messages_role_check'
            AND pg_get_constraintdef(oid) NOT LIKE '%contact%') THEN
        ALTER TABLE messages DROP CONSTRAINT messages_role_check;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid = 'messages'::regclass AND conname = 'messages_role_check') THEN
        ALTER TABLE messages ADD CONSTRAINT messages_role_check CHECK (role IN ('owner', 'kaya', 'contact'));
    END IF;
END $$;

CREATE TABLE IF NOT EXISTS contact_state (
    phone       TEXT NOT NULL,
    key         TEXT NOT NULL,
    value       JSONB NOT NULL DEFAULT '{}',
    expires_at  TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (phone, key)
);
CREATE INDEX IF NOT EXISTS contact_state_phone_expires ON contact_state (phone, expires_at);
ALTER TABLE customers ADD COLUMN IF NOT EXISTS replied_at TIMESTAMPTZ;

ALTER TABLE reminders ADD COLUMN IF NOT EXISTS sent_at TIMESTAMPTZ;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS sent_at TIMESTAMPTZ;
CREATE INDEX IF NOT EXISTS contact_state_expires ON contact_state (expires_at);

-- A check is added NOT VALID so old rows never stop a start, then validated once they all pass.
-- To change one, give it a new name and drop the old one.
ALTER TABLE actions DROP CONSTRAINT IF EXISTS actions_ref_table_check;
DO $$
DECLARE
    c record;
BEGIN
    FOR c IN SELECT * FROM (VALUES
        ('orders', 'orders_status_check', $q$status IN ('confirmed', 'sent')$q$),
        ('reminders', 'reminders_status_check', $q$status IN ('approved', 'sent', 'no_phone', 'expired', 'opted_out')$q$),
        ('actions', 'actions_ref_table_check2', $q$ref_table IN ('', 'customers', 'entries', 'orders', 'reminders', 'stock_moves', 'shop_members', 'pack_changes')$q$),
        ('shops', 'shops_plan_check', $q$plan IN ('trial', 'paid')$q$),
        ('shops', 'shops_paid_has_end', $q$plan <> 'paid' OR paid_until IS NOT NULL$q$),
        ('entries', 'entries_amount_cap', $q$amount <= 1000000 OR undone_at IS NOT NULL$q$)
    ) v(tbl, name, def) LOOP
        IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid = c.tbl::regclass AND conname = c.name) THEN
            EXECUTE format('ALTER TABLE %I ADD CONSTRAINT %I CHECK (%s) NOT VALID', c.tbl, c.name, c.def);
        END IF;
        IF EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid = c.tbl::regclass AND conname = c.name AND NOT convalidated) THEN
            BEGIN
                EXECUTE format('ALTER TABLE %I VALIDATE CONSTRAINT %I', c.tbl, c.name);
            EXCEPTION WHEN check_violation THEN
                RAISE WARNING '% has old rows that break %: new rows are checked, and those rows cannot be changed until they are fixed', c.tbl, c.name;
            END;
        END IF;
    END LOOP;
END $$;

DO $$
BEGIN
    CREATE UNIQUE INDEX IF NOT EXISTS shops_one_demo ON shops (is_demo) WHERE is_demo;
EXCEPTION WHEN unique_violation THEN
    RAISE WARNING 'there is more than one demo shop, so another one is not refused yet';
END $$;

CREATE TABLE IF NOT EXISTS sessions (
    id          BIGSERIAL PRIMARY KEY,
    shop_id     BIGINT NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
    member_id   BIGINT NOT NULL REFERENCES shop_members(id) ON DELETE CASCADE,
    token_hash  TEXT NOT NULL UNIQUE,
    client      TEXT NOT NULL CHECK (client IN ('web', 'app')),
    device      TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen   TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at  TIMESTAMPTZ NOT NULL,
    ended_at    TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS sessions_member ON sessions (member_id) WHERE ended_at IS NULL;
CREATE INDEX IF NOT EXISTS sessions_shop ON sessions (shop_id);

CREATE TABLE IF NOT EXISTS push_tokens (
    id          BIGSERIAL PRIMARY KEY,
    session_id  BIGINT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    shop_id     BIGINT NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
    member_id   BIGINT NOT NULL REFERENCES shop_members(id) ON DELETE CASCADE,
    token       TEXT NOT NULL,
    platform    TEXT NOT NULL CHECK (platform IN ('android')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS push_tokens_session ON push_tokens (session_id);
ALTER TABLE push_tokens DROP CONSTRAINT IF EXISTS push_tokens_token_key;
CREATE UNIQUE INDEX IF NOT EXISTS push_tokens_shop_token ON push_tokens (shop_id, token);
CREATE INDEX IF NOT EXISTS push_tokens_shop ON push_tokens (shop_id);
CREATE INDEX IF NOT EXISTS push_tokens_member ON push_tokens (member_id);

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid = 'shops'::regclass AND conname = 'shops_phone_key') THEN
        ALTER TABLE shops DROP CONSTRAINT shops_phone_key;
    END IF;
END $$;
ALTER TABLE shop_members ADD COLUMN IF NOT EXISTS active_at TIMESTAMPTZ;

DO $$
BEGIN
    IF (SELECT format_type(atttypid, atttypmod) FROM pg_attribute WHERE attrelid = 'products'::regclass AND attname = 'stock') = 'integer' THEN
        ALTER TABLE products ALTER COLUMN stock TYPE NUMERIC(18,6), ALTER COLUMN reorder_level TYPE NUMERIC(18,6), ALTER COLUMN reorder_qty TYPE NUMERIC(18,6);
    END IF;
    IF (SELECT format_type(atttypid, atttypmod) FROM pg_attribute WHERE attrelid = 'orders'::regclass AND attname = 'qty') = 'integer' THEN
        ALTER TABLE orders ALTER COLUMN qty TYPE NUMERIC(18,6);
    END IF;
    IF (SELECT format_type(atttypid, atttypmod) FROM pg_attribute WHERE attrelid = 'stock_moves'::regclass AND attname = 'delta') = 'integer' THEN
        ALTER TABLE stock_moves ALTER COLUMN delta TYPE NUMERIC(18,6);
    END IF;
END $$;
ALTER TABLE products ADD COLUMN IF NOT EXISTS packs JSONB NOT NULL DEFAULT '{}';

CREATE TABLE IF NOT EXISTS pack_changes (
    id          BIGSERIAL PRIMARY KEY,
    shop_id     BIGINT NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
    product_id  BIGINT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    before      JSONB NOT NULL,
    after       JSONB NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    undone_at   TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS pack_changes_shop ON pack_changes (shop_id);

CREATE TABLE IF NOT EXISTS shop_locks (
    shop_id     BIGINT PRIMARY KEY,
    holder      TEXT NOT NULL,
    until       TIMESTAMPTZ NOT NULL
);
