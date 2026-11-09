-- +goose Up
ALTER TABLE customers
    ADD COLUMN password_hash TEXT NOT NULL,
    ADD COLUMN role          TEXT NOT NULL DEFAULT 'customer' CHECK (role IN ('customer', 'admin'));

-- +goose Down
ALTER TABLE customers
    DROP COLUMN role,
    DROP COLUMN password_hash;
