CREATE TABLE accounts (
    user_id text PRIMARY KEY,
    balance bigint NOT NULL DEFAULT 0 CHECK (balance >= 0)
);

CREATE TABLE inbox (
    event_id text PRIMARY KEY,
    order_id bigint NOT NULL,
    user_id text NOT NULL,
    amount bigint NOT NULL CHECK (amount > 0),
    received_at timestamptz NOT NULL DEFAULT now(),
    processed_at timestamptz
);
CREATE INDEX inbox_pending ON inbox(received_at) WHERE processed_at IS NULL;

CREATE TABLE payments (
    order_id bigint PRIMARY KEY,
    event_id text NOT NULL UNIQUE REFERENCES inbox(event_id),
    success boolean NOT NULL DEFAULT false
);
