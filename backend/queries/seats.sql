-- name: ListSessionSeats :many
-- места зала сеанса с ценой по той же формуле, что в триггере ticket_before_insert
SELECT st.id, st.row_num, st.seat_num, st.seat_type,
       round(s.base_price * c.coef, 2)::numeric(8,2) AS price
  FROM sessions s
  JOIN seats st          ON st.hall_id = s.hall_id
  JOIN seat_price_coef c ON c.seat_type = st.seat_type
 WHERE s.id = @session_id
 ORDER BY st.row_num, st.seat_num;

-- name: ListSoldSeatIDs :many
SELECT seat_id
  FROM tickets
 WHERE session_id = @session_id
   AND status = 'active';
