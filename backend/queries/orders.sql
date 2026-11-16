-- name: GetOrder :one
SELECT id, customer_id, created_at, status, total
  FROM orders
 WHERE id = @id;

-- name: ListCustomerOrders :many
SELECT id, customer_id, created_at, status, total,
       count(*) OVER () AS total_count
  FROM orders
 WHERE customer_id = @customer_id
 ORDER BY created_at DESC, id DESC
 LIMIT @row_limit OFFSET @row_offset;

-- name: CountCustomerOrders :one
SELECT count(*)
  FROM orders
 WHERE customer_id = @customer_id;

-- name: ListOrderTickets :many
-- buy_tickets создаёт все билеты заказа на один сеанс, поэтому сеанс у заказа один
SELECT t.order_id, t.id, t.seat_id, st.row_num, st.seat_num, st.seat_type, t.price, t.status,
       s.id AS session_id, s.starts_at,
       m.id AS movie_id, m.title, m.duration_min, m.age_rating,
       h.id AS hall_id, h.name AS hall_name, h.hall_type
  FROM tickets t
  JOIN seats    st ON st.id = t.seat_id
  JOIN sessions s  ON s.id = t.session_id
  JOIN movies   m  ON m.id = s.movie_id
  JOIN halls    h  ON h.id = s.hall_id
 WHERE t.order_id = ANY(@order_ids::int[])
 ORDER BY t.order_id, st.row_num, st.seat_num;

-- name: RefundOrder :exec
CALL refund_order(@order_id);
