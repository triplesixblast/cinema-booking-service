-- файл рассчитан на пустую базу, запускать через make seed
-- ниже id заданы числами, поэтому счётчики должны начинаться с 1
ALTER SEQUENCE genres_id_seq    RESTART;
ALTER SEQUENCE movies_id_seq    RESTART;
ALTER SEQUENCE halls_id_seq     RESTART;
ALTER SEQUENCE seats_id_seq     RESTART;
ALTER SEQUENCE sessions_id_seq  RESTART;
ALTER SEQUENCE customers_id_seq RESTART;
ALTER SEQUENCE orders_id_seq    RESTART;
ALTER SEQUENCE tickets_id_seq   RESTART;

INSERT INTO seat_price_coef VALUES ('standard', 1.00), ('vip', 1.50), ('sofa', 2.20);

INSERT INTO genres (name) VALUES
    ('Драма'), ('Комедия'), ('Фантастика'), ('Боевик'), ('Мультфильм'), ('Ужасы');

INSERT INTO movies (title, duration_min, age_rating, release_year, description) VALUES
    ('Звёздный путь домой',     142, '12+', 2026, 'Экипаж корабля возвращается на Землю спустя сто лет.'),
    ('Кот в большом городе',     95, '0+',  2026, 'Мультфильм о приключениях кота в мегаполисе.'),
    ('Последний поезд',         118, '16+', 2025, 'Драма о путешествии через всю страну.'),
    ('Тихий дом',               104, '18+', 2026, 'Фильм ужасов о старом особняке.'),
    ('Офисный переполох',        99, '12+', 2026, 'Комедия о корпоративе, который пошёл не по плану.');

INSERT INTO movie_genres VALUES
    (1,3),(1,4),(2,5),(2,2),(3,1),(4,6),(5,2);

INSERT INTO halls (name, hall_type) VALUES
    ('Зал 1', '2D'), ('Зал 2', '3D'), ('IMAX', 'IMAX');

INSERT INTO seats (hall_id, row_num, seat_num, seat_type)
SELECT h.id, r, s,
       CASE WHEN r = h.rows THEN 'sofa'::seat_type
            WHEN r >= h.rows - 2 THEN 'vip'::seat_type
            ELSE 'standard'::seat_type END
  FROM (VALUES (1, 8, 12), (2, 6, 10), (3, 10, 16)) AS h(id, rows, per_row),
       generate_series(1, h.rows) r,
       generate_series(1, h.per_row) s;

INSERT INTO sessions (movie_id, hall_id, starts_at, base_price) VALUES
    (1, 3, date_trunc('day', now()) + INTERVAL '1 day 10:00', 550),
    (1, 3, date_trunc('day', now()) + INTERVAL '1 day 13:30', 650),
    (1, 3, date_trunc('day', now()) + INTERVAL '1 day 19:00', 800),
    (2, 1, date_trunc('day', now()) + INTERVAL '1 day 10:00', 300),
    (2, 1, date_trunc('day', now()) + INTERVAL '1 day 12:00', 300),
    (3, 1, date_trunc('day', now()) + INTERVAL '1 day 18:00', 400),
    (4, 2, date_trunc('day', now()) + INTERVAL '1 day 22:00', 450),
    (5, 2, date_trunc('day', now()) + INTERVAL '1 day 17:00', 420),
    (5, 1, date_trunc('day', now()) + INTERVAL '2 day 20:30', 380),
    (3, 2, date_trunc('day', now()) + INTERVAL '2 day 15:00', 350);

-- пароль у всех: password
INSERT INTO customers (full_name, email, phone, password_hash)
SELECT c.*, '$2a$10$RcLSM7iG3Igvci.HIc1e3eXO/xLZki0su.276Q52.it9tDdSqDjLu'
  FROM (VALUES
    ('Иванов Иван',      'ivanov@mail.ru',   '+79001112233'),
    ('Петрова Анна',     'petrova@mail.ru',  '+79002223344'),
    ('Сидоров Пётр',     'sidorov@gmail.com','+79003334455'),
    ('Кузнецова Мария',  'kuz@yandex.ru',    '+79004445566'),
    ('Смирнов Алексей',  'smirnov@mail.ru',  NULL),
    ('Новикова Ольга',   'novikova@mail.ru', '+79005556677')  -- пока без покупок
  ) AS c(full_name, email, phone);

INSERT INTO customers (full_name, email, role, password_hash) VALUES
    ('Администратор', 'admin@cinema.local', 'admin',
     '$2a$10$RcLSM7iG3Igvci.HIc1e3eXO/xLZki0su.276Q52.it9tDdSqDjLu');

CALL buy_tickets(1, 1, ARRAY[seat_of(3,5,8),
                             seat_of(3,5,9)]);
CALL buy_tickets(2, 3, ARRAY[seat_of(3,10,1),
                             seat_of(3,10,2)]);
CALL buy_tickets(3, 4, ARRAY[seat_of(1,3,4), seat_of(1,3,5), seat_of(1,3,6)]);
CALL buy_tickets(4, 6, ARRAY[seat_of(1,7,6)]);
CALL buy_tickets(5, 7, ARRAY[seat_of(2,6,5)]);
CALL buy_tickets(1, 8, ARRAY[seat_of(2,2,3)]);
CALL buy_tickets(2, 1, ARRAY[seat_of(3,8,7)]);

REFRESH MATERIALIZED VIEW movie_revenue;
