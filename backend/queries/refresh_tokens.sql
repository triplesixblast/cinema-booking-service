-- name: CreateRefreshToken :exec
INSERT INTO refresh_tokens (customer_id, token_hash, expires_at)
VALUES (@customer_id, @token_hash, @expires_at);

-- name: RevokeActiveRefreshToken :one
UPDATE refresh_tokens
   SET revoked_at = now()
 WHERE token_hash = @token_hash
   AND revoked_at IS NULL
   AND expires_at > now()
RETURNING customer_id;

-- name: GetRefreshTokenByHash :one
SELECT id, customer_id, token_hash, expires_at, revoked_at, created_at
  FROM refresh_tokens
 WHERE token_hash = @token_hash;

-- name: RevokeCustomerRefreshTokens :exec
UPDATE refresh_tokens
   SET revoked_at = now()
 WHERE customer_id = @customer_id
   AND revoked_at IS NULL;
