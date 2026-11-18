-- +goose Up
-- конец сеанса для проверки пересечений: длительность фильма плюс 15 минут на уборку зала
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION session_end(p_starts_at TIMESTAMP, p_duration_min INT)
RETURNS TIMESTAMP LANGUAGE sql IMMUTABLE AS $$
    SELECT p_starts_at + (p_duration_min + 15) * INTERVAL '1 minute';
$$;
-- +goose StatementEnd

-- сеансы в одном зале не должны пересекаться.
-- две транзакции не видят незакоммиченные сеансы друг друга, поэтому строка зала
-- блокируется, и сеансы одного зала добавляются и переносятся по очереди
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION trg_check_session_overlap() RETURNS trigger AS $$
DECLARE
    new_end TIMESTAMP;
BEGIN
    PERFORM 1 FROM halls WHERE id = NEW.hall_id FOR NO KEY UPDATE;

    SELECT session_end(NEW.starts_at, m.duration_min)
      INTO new_end
      FROM movies m WHERE m.id = NEW.movie_id;

    IF EXISTS (
        SELECT 1
          FROM sessions s
          JOIN movies m ON m.id = s.movie_id
         WHERE s.hall_id = NEW.hall_id
           AND s.id <> COALESCE(NEW.id, -1)
           AND s.starts_at < new_end
           AND NEW.starts_at < session_end(s.starts_at, m.duration_min)
    ) THEN
        RAISE EXCEPTION 'Сеанс пересекается с другим сеансом в зале %', NEW.hall_id
            USING ERRCODE = 'P0101';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER session_overlap
    BEFORE INSERT OR UPDATE ON sessions
    FOR EACH ROW EXECUTE FUNCTION trg_check_session_overlap();


-- цена места: базовая цена сеанса × коэффициент типа места
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION seat_price(p_base_price NUMERIC, p_seat_type seat_type)
RETURNS NUMERIC LANGUAGE sql STABLE AS $$
    SELECT round(p_base_price * coef, 2) FROM seat_price_coef WHERE seat_type = p_seat_type;
$$;
-- +goose StatementEnd

-- проверки при продаже билета + автоматический расчёт цены
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION trg_ticket_before_insert() RETURNS trigger AS $$
DECLARE
    s_hall  INT;
    s_start TIMESTAMP;
    s_price NUMERIC;
    st_hall INT;
    st_type seat_type;
BEGIN
    SELECT hall_id, starts_at, base_price INTO s_hall, s_start, s_price
      FROM sessions WHERE id = NEW.session_id;
    SELECT hall_id, seat_type INTO st_hall, st_type
      FROM seats WHERE id = NEW.seat_id;

    IF s_hall <> st_hall THEN
        RAISE EXCEPTION 'Место % не находится в зале сеанса %', NEW.seat_id, NEW.session_id
            USING ERRCODE = 'P0103';
    END IF;

    IF s_start <= now() THEN
        RAISE EXCEPTION 'Сеанс % уже начался, продажа закрыта', NEW.session_id
            USING ERRCODE = 'P0102';
    END IF;

    IF NEW.price IS NULL THEN
        NEW.price := seat_price(s_price, st_type);
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER ticket_before_insert
    BEFORE INSERT ON tickets
    FOR EACH ROW EXECUTE FUNCTION trg_ticket_before_insert();


-- пересчёт суммы заказа при любом изменении билетов
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION trg_recalc_order_total() RETURNS trigger AS $$
DECLARE
    oid INT := COALESCE(NEW.order_id, OLD.order_id);
BEGIN
    UPDATE orders
       SET total = COALESCE((SELECT sum(price) FROM tickets
                              WHERE order_id = oid AND status = 'active'), 0)
     WHERE id = oid;
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER recalc_order_total
    AFTER INSERT OR UPDATE OR DELETE ON tickets
    FOR EACH ROW EXECUTE FUNCTION trg_recalc_order_total();


-- журнал изменения цены сеанса
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION trg_log_price_change() RETURNS trigger AS $$
BEGIN
    IF NEW.base_price <> OLD.base_price THEN
        INSERT INTO session_price_log (session_id, old_price, new_price)
        VALUES (OLD.id, OLD.base_price, NEW.base_price);
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER log_price_change
    AFTER UPDATE OF base_price ON sessions
    FOR EACH ROW EXECUTE FUNCTION trg_log_price_change();



-- id места по залу, ряду и номеру
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION seat_of(p_hall INT, p_row INT, p_seat INT)
RETURNS INT LANGUAGE sql STABLE AS $$
    SELECT id FROM seats WHERE hall_id = p_hall AND row_num = p_row AND seat_num = p_seat;
$$;
-- +goose StatementEnd

-- покупка нескольких мест одной транзакцией, если хоть одно место занято, откатывается весь заказ
-- +goose StatementBegin
CREATE OR REPLACE PROCEDURE buy_tickets(
    p_customer INT,
    p_session  INT,
    p_seats    INT[],
    INOUT p_order_id INT DEFAULT NULL
) LANGUAGE plpgsql AS $$
DECLARE
    sid INT;
BEGIN
    INSERT INTO orders (customer_id, status)
    VALUES (p_customer, 'paid')
    RETURNING id INTO p_order_id;

    FOREACH sid IN ARRAY p_seats LOOP
        INSERT INTO tickets (order_id, session_id, seat_id)
        VALUES (p_order_id, p_session, sid);
    END LOOP;
END;
$$;
-- +goose StatementEnd

-- возврат заказа: разрешён не позже чем за час до начала сеанса.
-- возвращать можно только оплаченный заказ; FOR UPDATE ставит второй одновременный
-- возврат в очередь, и после первого он увидит статус refunded
-- +goose StatementBegin
CREATE OR REPLACE PROCEDURE refund_order(p_order_id INT)
LANGUAGE plpgsql AS $$
DECLARE
    o_status order_status;
BEGIN
    SELECT status INTO o_status FROM orders WHERE id = p_order_id FOR UPDATE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'Заказ % не найден', p_order_id
            USING ERRCODE = 'no_data_found';
    END IF;

    IF o_status <> 'paid' THEN
        RAISE EXCEPTION 'Возврат невозможен: заказ % не оплачен или уже возвращён', p_order_id
            USING ERRCODE = 'P0105';
    END IF;

    IF EXISTS (
        SELECT 1 FROM tickets t
          JOIN sessions s ON s.id = t.session_id
         WHERE t.order_id = p_order_id
           AND s.starts_at - now() < INTERVAL '1 hour'
    ) THEN
        RAISE EXCEPTION 'Возврат невозможен: до сеанса меньше часа'
            USING ERRCODE = 'P0104';
    END IF;

    UPDATE tickets SET status = 'refunded' WHERE order_id = p_order_id;
    UPDATE orders  SET status = 'refunded' WHERE id = p_order_id;
END;
$$;
-- +goose StatementEnd

-- заполненность зала на сеансе, %
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION session_occupancy(p_session INT)
RETURNS NUMERIC LANGUAGE sql STABLE AS $$
    SELECT round(100.0 * count(t.id) / count(DISTINCT st.id), 1)
      FROM sessions s
      JOIN seats st ON st.hall_id = s.hall_id
      LEFT JOIN tickets t ON t.session_id = s.id
                         AND t.seat_id = st.id
                         AND t.status = 'active'
     WHERE s.id = p_session;
$$;
-- +goose StatementEnd

-- свободные места на сеансе
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION free_seats(p_session INT)
RETURNS TABLE (seat_id INT, row_num INT, seat_num INT, seat_type seat_type)
LANGUAGE sql STABLE AS $$
    SELECT st.id, st.row_num, st.seat_num, st.seat_type
      FROM sessions s
      JOIN seats st ON st.hall_id = s.hall_id
     WHERE s.id = p_session
       AND NOT EXISTS (SELECT 1 FROM tickets t
                        WHERE t.session_id = s.id
                          AND t.seat_id = st.id
                          AND t.status = 'active')
     ORDER BY st.row_num, st.seat_num;
$$;
-- +goose StatementEnd

-- материализованное представление для отчёта по выручке
CREATE MATERIALIZED VIEW movie_revenue AS
SELECT m.id, m.title,
       count(t.id)              AS tickets_sold,
       COALESCE(sum(t.price),0) AS revenue
  FROM movies m
  LEFT JOIN sessions s ON s.movie_id = m.id
  LEFT JOIN tickets  t ON t.session_id = s.id AND t.status = 'active'
 GROUP BY m.id, m.title;

-- без уникального индекса не работает REFRESH MATERIALIZED VIEW CONCURRENTLY
CREATE UNIQUE INDEX uq_movie_revenue_id ON movie_revenue (id);

-- +goose Down
DROP MATERIALIZED VIEW movie_revenue;
DROP FUNCTION free_seats(INT);
DROP FUNCTION session_occupancy(INT);
DROP PROCEDURE refund_order(INT);
DROP PROCEDURE buy_tickets(INT, INT, INT[], INT);
DROP FUNCTION seat_of(INT, INT, INT);
DROP TRIGGER log_price_change ON sessions;
DROP FUNCTION trg_log_price_change();
DROP TRIGGER recalc_order_total ON tickets;
DROP FUNCTION trg_recalc_order_total();
DROP TRIGGER ticket_before_insert ON tickets;
DROP FUNCTION trg_ticket_before_insert();
DROP FUNCTION seat_price(NUMERIC, seat_type);
DROP TRIGGER session_overlap ON sessions;
DROP FUNCTION trg_check_session_overlap();
DROP FUNCTION session_end(TIMESTAMP, INT);
