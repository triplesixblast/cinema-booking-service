-- name: ListHalls :many
SELECT h.id, h.name, h.hall_type, count(s.id)::int AS seat_count
  FROM halls h
  LEFT JOIN seats s ON s.hall_id = h.id
 GROUP BY h.id
 ORDER BY h.name;

-- name: GetHall :one
SELECT h.id, h.name, h.hall_type, count(s.id)::int AS seat_count
  FROM halls h
  LEFT JOIN seats s ON s.hall_id = h.id
 WHERE h.id = @id
 GROUP BY h.id;

-- name: CreateHall :one
INSERT INTO halls (name, hall_type)
VALUES (@name, @hall_type)
RETURNING id;

-- name: CreateHallSeats :exec
-- ряды нумеруются по порядку в массиве, места в ряду — с единицы
INSERT INTO seats (hall_id, row_num, seat_num, seat_type)
SELECT @hall_id::int, r.row_num, s.seat_num, (@seat_types::text[])[r.row_num]::seat_type
  FROM generate_subscripts(@seat_counts::int[], 1) AS r(row_num),
       generate_series(1, (@seat_counts::int[])[r.row_num]) AS s(seat_num);

-- name: UpdateHall :execrows
UPDATE halls
   SET name = @name, hall_type = @hall_type
 WHERE id = @id;

-- name: DeleteHall :execrows
DELETE FROM halls
 WHERE id = @id;
