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
