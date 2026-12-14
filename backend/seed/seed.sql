ALTER TABLE genres    ALTER COLUMN id RESTART;
ALTER TABLE movies    ALTER COLUMN id RESTART;
ALTER TABLE halls     ALTER COLUMN id RESTART;
ALTER TABLE seats     ALTER COLUMN id RESTART;
ALTER TABLE sessions  ALTER COLUMN id RESTART;
ALTER TABLE customers ALTER COLUMN id RESTART;
ALTER TABLE orders    ALTER COLUMN id RESTART;
ALTER TABLE tickets   ALTER COLUMN id RESTART;

INSERT INTO seat_price_coef VALUES ('standard', 1.00), ('vip', 1.50), ('sofa', 2.20);

INSERT INTO genres (name) VALUES
    ('Драма'), ('Комедия'), ('Фантастика'), ('Боевик'), ('Мультфильм'), ('Ужасы'),
    ('Триллер'), ('Фэнтези'), ('Семейный'), ('Криминал'), ('История'), ('Приключения');

INSERT INTO movies (title, duration_min, age_rating, release_year, description, poster_url) VALUES
    ('Чернила', 116, '18+', 2026,
     'Лондон, 1969 год. Руперт Мердок и редактор Ларри Лэмб превращают газету The Sun в фабрику сенсаций.',
     'https://external-content.duckduckgo.com/iu/?u=https%3A%2F%2Fimages.kinorium.com%2Fmovie%2Fposter%2F12606170%2Fw1500_57711578.jpg&f=1&nofb=1&ipt=fc508467a6d38ed9a1270d1aceedeefa3c25b98e1948effaefbcc2d5677a9a8a&ipo=images'),
    ('Кай и Герда: Путешествие к Снежной королеве', 85, '6+', 2025,
     'Герда отправляется на север искать пропавшего Кая и встречает новых друзей на пути к ледяному дворцу.',
     'https://external-content.duckduckgo.com/iu/?u=https%3A%2F%2Fwww.chaikovskie.ru%2Fupload%2Fiblock%2Fb5d%2Fs4ktzaf1ohgalittdlqxthjwjaac90jh.jpg&f=1&nofb=1&ipt=14256ffc6f4a66ffd77ffcd2ba4267d91ad95ed001076c677b0a38af9b6dc706&ipo=images'),
    ('Дива', 125, '16+', 2026,
     'Юная оперная певица Майя становится звездой сцены и сталкивается с тайнами мира призраков.',
     'https://external-content.duckduckgo.com/iu/?u=https%3A%2F%2Ftse1.mm.bing.net%2Fth%2Fid%2FOIP._wlvjvEV1V13bdDMffoBVwHaLL%3Fr%3D0%26pid%3DApi&f=1&ipt=f2035cd9f5fb4fc36bf545d422784ea22d91043b8c1bccebf3686b4adcbfb9f0&ipo=images'),
    ('Родная кровь', 88, '16+', 2026,
     'После аварии Соня теряет память и возвращается домой, где начинает подозревать, что её семья хранит страшную тайну.',
     'https://external-content.duckduckgo.com/iu/?u=https%3A%2F%2Fstatic.kinoafisha.info%2Fk%2Fmovie_posters%2F1920x1080%2Fupload%2Fmovie_posters%2F7%2F7%2F4%2F8388477%2F931735229150.jpg&f=1&nofb=1&ipt=792e72f3a070efb8b99fa30b1c9f1d4175aa969af72dc69188d5dd2b6e2d11c1&ipo=images'),
    ('Дедмобиль', 84, '12+', 2026,
     'Опытный водитель Валера устраивается в беспилотное такси и учится находить общий язык с искусственным интеллектом.',
     'https://external-content.duckduckgo.com/iu/?u=https%3A%2F%2Fru-images.kinorium.com%2Fmovie%2F300%2F12540219.jpg%3F1795074022&f=1&nofb=1&ipt=764f800d4433bb3792e224ded52a53453e45ad03a73d4edb3c09f25fe805bfde&ipo=images'),
    ('Ноябрь 63', 120, '18+', 2026,
     'Криминальная драма о событиях накануне убийства Джона Кеннеди и предполагаемой роли чикагской мафии.',
     'https://kinovoice.com/_astro/1287520-29f5b10a.C2Px-sU0_2qWGUx.webp'),
    ('Вершина', 113, '18+', 2026,
     'Группа туристов и проводников отправляется в горы, где непогода превращает восхождение в борьбу за жизнь.',
     'https://external-content.duckduckgo.com/iu/?u=https%3A%2F%2Fresizer.mail.ru%2Fp%2Fa1dad995-2b8b-5837-9e70-90db62a44f5d%2FAQACop9lSqLi_2YBT9DGCdnZ4tf7--gSA62AgAzXX50r_k-QDaC4xwkf6NR5w9pPGci8Edgw4IuPI0Fy4_WwuCvtuwU.png&f=1&nofb=1&ipt=b9f39be107a5bd35aa606950f4f1c457b563aac520fc104587f055d28c61e337&ipo=images'),
    ('Гнев улья', 130, '18+', 2025,
     'Пчеловод и музыкант Амзиа вновь встречает приёмную дочь, пока соперники угрожают его медовому бизнесу.',
     'https://external-content.duckduckgo.com/iu/?u=https%3A%2F%2Fs1ru1.kinoplan24.ru%2F779%2F0406060507c02e0bf9c6c3ee%2Fvertikalnyj_poster_18.jpg&f=1&nofb=1&ipt=6026e23d07b6e49a27b8ec75c2b6d4e7799288668ccaf36d00bffa1e4c11e444&ipo=images');

INSERT INTO movie_genres VALUES
    (1,1), (1,11), (2,5), (2,9), (2,12), (3,1), (3,8),
    (4,1), (4,6), (4,7), (5,2), (5,9), (6,7), (6,10), (6,11),
    (7,1), (7,7), (8,1), (8,7), (8,10);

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


-- Пять сеансов в каждом зале сегодня и на 3–6-й день: интервалы учитывают уборку.
-- Первые десять сеансов оставлены отдельно, чтобы демонстрационные покупки ссылались на них.
INSERT INTO sessions (movie_id, hall_id, starts_at, base_price)
SELECT ((day_offset + hall_id + slot_no - 1) % 8) + 1,
       hall_id,
       date_trunc('day', now()) + day_offset * INTERVAL '1 day' + INTERVAL '10 hours' + slot_no * INTERVAL '3 hours',
       CASE WHEN slot_no >= 3 THEN 600 WHEN slot_no = 2 THEN 480 ELSE 350 END
  FROM unnest(ARRAY[0, 3, 4, 5, 6]) AS day_offset
 CROSS JOIN generate_series(1, 3) AS hall_id
 CROSS JOIN generate_series(0, 4) AS slot_no;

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
    ('Администратор', 'admin@cinema.local', 'root',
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
