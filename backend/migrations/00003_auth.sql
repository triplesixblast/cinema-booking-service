-- +goose Up
ALTER TABLE customers
    ADD COLUMN password_hash TEXT NOT NULL,
    ADD COLUMN role          TEXT NOT NULL DEFAULT 'customer' CHECK (role IN ('customer', 'admin', 'root'));

-- главный администратор может быть только один
CREATE UNIQUE INDEX uq_customers_root ON customers (role) WHERE role = 'root';

CREATE TABLE refresh_tokens (
    id          BIGINT      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    customer_id INT         NOT NULL REFERENCES customers(id) ON DELETE CASCADE,
    token_hash  BYTEA       NOT NULL UNIQUE,
    expires_at  TIMESTAMPTZ NOT NULL,
    revoked_at  TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_refresh_tokens_customer ON refresh_tokens (customer_id);

-- +goose Down
DROP TABLE refresh_tokens;

ALTER TABLE customers
    DROP COLUMN role,
    DROP COLUMN password_hash;
