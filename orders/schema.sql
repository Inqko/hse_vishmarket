CREATE TABLE orders (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id text NOT NULL,
    amount bigint NOT NULL CHECK (amount > 0),
    description text NOT NULL,
    status text NOT NULL DEFAULT 'NEW' CHECK (status IN ('NEW','FINISHED','CANCELLED')),
    result_event_id text UNIQUE
);
CREATE INDEX orders_user ON orders(user_id, id);
