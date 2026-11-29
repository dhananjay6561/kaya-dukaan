CREATE TABLE IF NOT EXISTS shops (
    id          BIGSERIAL PRIMARY KEY,
    name        TEXT NOT NULL DEFAULT '',
    phone       TEXT UNIQUE,
    lang        TEXT NOT NULL DEFAULT 'hi',
    onboarded   BOOLEAN NOT NULL DEFAULT FALSE,
    paused      BOOLEAN NOT NULL DEFAULT FALSE,
    is_demo     BOOLEAN NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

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
    stock          INT NOT NULL DEFAULT 0,
    reorder_level  INT NOT NULL DEFAULT 0,
    reorder_qty    INT NOT NULL DEFAULT 0,
    distributor_id BIGINT REFERENCES distributors(id) ON DELETE SET NULL
);

CREATE TABLE IF NOT EXISTS orders (
    id             BIGSERIAL PRIMARY KEY,
    shop_id        BIGINT NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
    distributor_id BIGINT NOT NULL REFERENCES distributors(id) ON DELETE CASCADE,
    product_id     BIGINT REFERENCES products(id) ON DELETE SET NULL,
    qty            INT NOT NULL,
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
    delta       INT NOT NULL,
    transcript  TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    undone_at   TIMESTAMPTZ
);
