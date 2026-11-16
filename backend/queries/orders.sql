-- name: GetOrder :one
SELECT id, customer_id, created_at, status, total
  FROM orders
 WHERE id = @id;

-- name: ListOrderTickets :many
SELECT t.id, t.session_id, t.seat_id, st.row_num, st.seat_num, st.seat_type, t.price, t.status
  FROM tickets t
  JOIN seats st ON st.id = t.seat_id
 WHERE t.order_id = @order_id
 ORDER BY st.row_num, st.seat_num;
