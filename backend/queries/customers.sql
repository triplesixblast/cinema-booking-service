-- name: CreateCustomer :one
INSERT INTO customers (full_name, email, phone, password_hash, role)
VALUES (@full_name, @email, @phone, @password_hash, @role)
RETURNING id, full_name, email, phone, created_at, password_hash, role;

-- name: GetCustomerByID :one
SELECT id, full_name, email, phone, created_at, password_hash, role
  FROM customers
 WHERE id = @id;

-- name: GetCustomerByEmail :one
SELECT id, full_name, email, phone, created_at, password_hash, role
  FROM customers
 WHERE email = @email;

-- name: ListCustomers :many
SELECT id, full_name, email, phone, created_at, role,
       count(*) OVER () AS total
  FROM customers
 WHERE sqlc.narg(pattern)::text IS NULL
    OR full_name ILIKE sqlc.narg(pattern)
    OR email     ILIKE sqlc.narg(pattern)
    OR phone     ILIKE sqlc.narg(pattern)
 ORDER BY id
 LIMIT @row_limit OFFSET @row_offset;

-- name: CountCustomers :one
SELECT count(*)
  FROM customers
 WHERE sqlc.narg(pattern)::text IS NULL
    OR full_name ILIKE sqlc.narg(pattern)
    OR email     ILIKE sqlc.narg(pattern)
    OR phone     ILIKE sqlc.narg(pattern);

-- name: UpdateCustomer :one
UPDATE customers
   SET full_name = @full_name,
       email     = @email,
       phone     = @phone,
       role      = @role
 WHERE id = @id
RETURNING id, full_name, email, phone, created_at, password_hash, role;

-- name: DeleteCustomer :execrows
DELETE FROM customers
 WHERE id = @id;
