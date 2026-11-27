CREATE TABLE IF NOT EXISTS accounts (
    user_id TEXT PRIMARY KEY,
    profile TEXT NOT NULL,
    parameters BYTEA NOT NULL,
    public_key BYTEA NOT NULL,
    relinearization_key BYTEA NOT NULL,
    balance_ciphertext BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS products (
    product_id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    price NUMERIC NOT NULL CHECK (price >= 0),
    active BOOLEAN NOT NULL DEFAULT TRUE
);

CREATE TABLE IF NOT EXISTS discounts (
    discount_id TEXT PRIMARY KEY,
    rate NUMERIC NOT NULL CHECK (rate >= 0 AND rate <= 1),
    fixed_amount NUMERIC NOT NULL DEFAULT 0 CHECK (fixed_amount >= 0),
    active BOOLEAN NOT NULL DEFAULT TRUE
);

CREATE TABLE IF NOT EXISTS transactions (
    transaction_id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES accounts(user_id),
    product_id TEXT NOT NULL REFERENCES products(product_id),
    discount_id TEXT REFERENCES discounts(discount_id),
    metadata_ciphertext BYTEA NOT NULL,
    total_ciphertext BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS transactions_user_created
    ON transactions(user_id, created_at);
