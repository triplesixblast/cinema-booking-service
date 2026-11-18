-- name: ListSessionSeats :many
-- места зала сеанса с той же ценой, что назначит триггер ticket_before_insert
SELECT st.id, st.row_num, st.seat_num, st.seat_type,
       seat_price(s.base_price, st.seat_type)::numeric(8,2) AS price
  FROM sessions s
  JOIN seats st ON st.hall_id = s.hall_id
 WHERE s.id = @session_id
 ORDER BY st.row_num, st.seat_num;

-- name: ListSoldSeatIDs :many
SELECT seat_id
  FROM tickets
 WHERE session_id = @session_id
   AND status = 'active';
