-- name: ListSessions :many
-- афиша: сеансы за период с числом свободных мест
SELECT s.id, s.starts_at, s.base_price,
       m.id AS movie_id, m.title, m.duration_min, m.age_rating,
       h.id AS hall_id, h.name AS hall_name, h.hall_type,
       count(st.id) - count(t.id) AS free_seats
  FROM sessions s
  JOIN movies m ON m.id = s.movie_id
  JOIN halls  h ON h.id = s.hall_id
  LEFT JOIN seats st ON st.hall_id = h.id
  LEFT JOIN tickets t ON t.session_id = s.id AND t.seat_id = st.id AND t.status = 'active'
 WHERE s.starts_at >= @starts_from
   AND s.starts_at <  @starts_to
   AND (sqlc.narg(movie_id)::int IS NULL OR s.movie_id = sqlc.narg(movie_id))
 GROUP BY s.id, m.id, h.id
 ORDER BY s.starts_at, h.name;

-- name: GetSession :one
SELECT s.id, s.starts_at, s.base_price,
       m.id AS movie_id, m.title, m.duration_min, m.age_rating,
       h.id AS hall_id, h.name AS hall_name, h.hall_type
  FROM sessions s
  JOIN movies m ON m.id = s.movie_id
  JOIN halls  h ON h.id = s.hall_id
 WHERE s.id = @id;

-- name: CreateSession :one
INSERT INTO sessions (movie_id, hall_id, starts_at, base_price)
VALUES (@movie_id, @hall_id, @starts_at, @base_price)
RETURNING id;

-- name: UpdateSession :execrows
UPDATE sessions
   SET movie_id   = @movie_id,
       hall_id    = @hall_id,
       starts_at  = @starts_at,
       base_price = @base_price
 WHERE id = @id;

-- name: DeleteSession :execrows
DELETE FROM sessions
 WHERE id = @id;

-- name: ListSessionIDsByMovie :many
SELECT id FROM sessions WHERE movie_id = @movie_id;

-- name: ListSessionIDsByHall :many
SELECT id FROM sessions WHERE hall_id = @hall_id;

-- name: ListUpcomingSessionIDs :many
SELECT id FROM sessions WHERE starts_at > localtimestamp;
