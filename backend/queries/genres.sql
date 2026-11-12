-- name: ListGenres :many
SELECT id, name
  FROM genres
 ORDER BY name;

-- name: GetGenre :one
SELECT id, name
  FROM genres
 WHERE id = @id;

-- name: CreateGenre :one
INSERT INTO genres (name)
VALUES (@name)
RETURNING id, name;

-- name: UpdateGenre :one
UPDATE genres
   SET name = @name
 WHERE id = @id
RETURNING id, name;

-- name: DeleteGenre :execrows
DELETE FROM genres
 WHERE id = @id;
