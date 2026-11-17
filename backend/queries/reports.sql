-- name: CustomerTickets :many
SELECT c.full_name, o.id AS order_id, t.id AS ticket_id, t.session_id, t.seat_id, t.price
  FROM customers c, orders o, tickets t
 WHERE o.customer_id = c.id
   AND t.order_id    = o.id
   AND c.email       = $1
   AND t.status      = 'active'
 ORDER BY o.id, t.id;

-- name: MoviesAboveAverage :many
SELECT id, title, tickets_sold, revenue
  FROM movie_revenue
 WHERE revenue > (SELECT avg(revenue) FROM movie_revenue)
 ORDER BY revenue DESC, id;

-- name: CustomersWithoutOrders :many
SELECT id, full_name, email
  FROM customers
 WHERE role = 'customer'
   AND id NOT IN (SELECT customer_id FROM orders WHERE status = 'paid')
 ORDER BY id;

-- name: RevenueByHall :many
SELECT h.id, h.name, count(t.id) AS tickets,
       sum(t.price)::numeric AS revenue, round(avg(t.price), 2)::numeric AS avg_price
  FROM halls h
  JOIN sessions s ON s.hall_id = h.id
  JOIN tickets  t ON t.session_id = s.id AND t.status = 'active'
 GROUP BY h.id, h.name
HAVING count(t.id) > 0
 ORDER BY revenue DESC, h.id;

-- name: SeatTypeSales :many
SELECT st.seat_type, count(*) AS sold, sum(t.price)::numeric AS revenue
  FROM tickets t JOIN seats st ON st.id = t.seat_id
 WHERE t.status = 'active'
 GROUP BY st.seat_type
 ORDER BY st.seat_type;

-- name: TopCustomers :many
SELECT id, full_name, email, spent, place
  FROM (SELECT c.id, c.full_name, c.email, sum(o.total)::numeric AS spent,
               rank() OVER (ORDER BY sum(o.total) DESC) AS place
          FROM customers c JOIN orders o ON o.customer_id = c.id
         WHERE o.status = 'paid'
         GROUP BY c.id) ranked
 WHERE place <= 10
 ORDER BY place, id;

-- name: SessionOccupancy :one
SELECT s.id, m.title, h.name AS hall, s.starts_at,
       session_occupancy(s.id) AS occupancy,
       (SELECT count(*) FROM free_seats(s.id)) AS free_seats
  FROM sessions s
  JOIN movies m ON m.id = s.movie_id
  JOIN halls  h ON h.id = s.hall_id
 WHERE s.id = $1;

-- name: PriceLog :many
SELECT l.id, l.session_id, m.title, s.starts_at, l.old_price, l.new_price, l.changed_at
  FROM session_price_log l
  JOIN sessions s ON s.id = l.session_id
  JOIN movies   m ON m.id = s.movie_id
 ORDER BY l.changed_at DESC, l.id DESC
 LIMIT 100;
