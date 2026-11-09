-- CRUD
INSERT INTO movies (title, duration_min, age_rating, release_year)
VALUES ('Новый фильм', 110, '16+', 2026) RETURNING id;

SELECT * FROM movies WHERE title ILIKE '%фильм%';

UPDATE movies SET description = 'Описание добавлено' WHERE title = 'Новый фильм';

DELETE FROM movies WHERE title = 'Новый фильм';


-- WHERE 3 таблицы
SELECT c.full_name, o.id AS order_id, t.seat_id, t.price
  FROM customers c, orders o, tickets t
 WHERE o.customer_id = c.id
   AND t.order_id    = o.id
   AND c.email       = 'ivanov@mail.ru'
   AND t.status      = 'active';


-- вложенный SELECT
SELECT title, revenue
  FROM movie_revenue
 WHERE revenue > (SELECT avg(revenue) FROM movie_revenue)
 ORDER BY revenue DESC;

-- клиенты без покупок
SELECT full_name, email
  FROM customers
 WHERE id NOT IN (SELECT customer_id FROM orders WHERE status = 'paid');


-- JOIN
SELECT m.title, h.name AS hall, s.starts_at, s.base_price,
       count(st.id) - count(t.id) AS free_seats
  FROM sessions s
  JOIN movies m  ON m.id  = s.movie_id
  JOIN halls  h  ON h.id  = s.hall_id
  JOIN seats  st ON st.hall_id = h.id
  LEFT JOIN tickets t ON t.session_id = s.id AND t.seat_id = st.id AND t.status = 'active'
 GROUP BY s.id, m.title, h.name
 ORDER BY s.starts_at;

-- фильмы с жанрами
SELECT m.title, string_agg(g.name, ', ' ORDER BY g.name) AS genres
  FROM movies m
  JOIN movie_genres mg ON mg.movie_id = m.id
  JOIN genres g        ON g.id = mg.genre_id
 GROUP BY m.title;


-- выручка и число билетов по залам
SELECT h.name, count(t.id) AS tickets, sum(t.price) AS revenue, round(avg(t.price), 2) AS avg_price
  FROM halls h
  JOIN sessions s ON s.hall_id = h.id
  JOIN tickets  t ON t.session_id = s.id AND t.status = 'active'
 GROUP BY h.name
HAVING count(t.id) > 0
 ORDER BY revenue DESC;

-- продажи по типам мест
SELECT st.seat_type, count(*) AS sold, sum(t.price) AS revenue
  FROM tickets t JOIN seats st ON st.id = t.seat_id
 WHERE t.status = 'active'
 GROUP BY st.seat_type;

-- топ клиентов по сумме покупок
SELECT c.full_name, sum(o.total) AS spent,
       rank() OVER (ORDER BY sum(o.total) DESC) AS place
  FROM customers c JOIN orders o ON o.customer_id = c.id
 WHERE o.status = 'paid'
 GROUP BY c.full_name;


-- заполненность и свободные места
SELECT session_occupancy(1);
SELECT * FROM free_seats(1) LIMIT 10;

-- повторная продажа уже проданного места => ошибка уникального индекса
-- CALL buy_tickets(3, 1, ARRAY[seat_of(3,5,8)]);

-- пересекающийся сеанс => ошибка триггера session_overlap
-- INSERT INTO sessions (movie_id, hall_id, starts_at, base_price)
-- SELECT 2, 3, starts_at + INTERVAL '30 min', 300 FROM sessions WHERE id = 1;

-- изменение цены попадает в журнал
UPDATE sessions SET base_price = 600 WHERE id = 1;
SELECT * FROM session_price_log;

-- возврат заказа
CALL refund_order(1);
SELECT id, status, total FROM orders WHERE id = 1;

-- повторный возврат => ошибка P0105
-- CALL refund_order(1);
