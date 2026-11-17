-- +goose Up
-- P0101 пересечение сеансов, P0102 сеанс начался, P0103 место не в зале,
-- P0104 до сеанса меньше часа, P0105 заказ не оплачен или уже возвращён, P0002 заказа нет

-- две транзакции не видят незакоммиченные сеансы друг друга, поэтому строка зала
-- блокируется, и сеансы одного зала добавляются и переносятся по очереди
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION trg_check_session_overlap() RETURNS trigger AS $$
DECLARE
    new_end TIMESTAMP;
BEGIN
    PERFORM 1 FROM halls WHERE id = NEW.hall_id FOR NO KEY UPDATE;

    SELECT NEW.starts_at + (m.duration_min + 15) * INTERVAL '1 minute'
      INTO new_end
      FROM movies m WHERE m.id = NEW.movie_id;

    IF EXISTS (
        SELECT 1
          FROM sessions s
          JOIN movies m ON m.id = s.movie_id
         WHERE s.hall_id = NEW.hall_id
           AND s.id <> COALESCE(NEW.id, -1)
           AND s.starts_at < new_end
           AND NEW.starts_at < s.starts_at + (m.duration_min + 15) * INTERVAL '1 minute'
    ) THEN
        RAISE EXCEPTION 'Сеанс пересекается с другим сеансом в зале %', NEW.hall_id
            USING ERRCODE = 'P0101';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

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
        SELECT round(s_price * c.coef, 2) INTO NEW.price
          FROM seat_price_coef c WHERE c.seat_type = st_type;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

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

-- +goose Down

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION trg_check_session_overlap() RETURNS trigger AS $$
DECLARE
    new_end TIMESTAMP;
BEGIN
    SELECT NEW.starts_at + (m.duration_min + 15) * INTERVAL '1 minute'
      INTO new_end
      FROM movies m WHERE m.id = NEW.movie_id;

    IF EXISTS (
        SELECT 1
          FROM sessions s
          JOIN movies m ON m.id = s.movie_id
         WHERE s.hall_id = NEW.hall_id
           AND s.id <> COALESCE(NEW.id, -1)
           AND s.starts_at < new_end
           AND NEW.starts_at < s.starts_at + (m.duration_min + 15) * INTERVAL '1 minute'
    ) THEN
        RAISE EXCEPTION 'Сеанс пересекается с другим сеансом в зале %', NEW.hall_id;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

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
        RAISE EXCEPTION 'Место % не находится в зале сеанса %', NEW.seat_id, NEW.session_id;
    END IF;

    IF s_start <= now() THEN
        RAISE EXCEPTION 'Сеанс % уже начался, продажа закрыта', NEW.session_id;
    END IF;

    IF NEW.price IS NULL THEN
        SELECT round(s_price * c.coef, 2) INTO NEW.price
          FROM seat_price_coef c WHERE c.seat_type = st_type;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE PROCEDURE refund_order(p_order_id INT)
LANGUAGE plpgsql AS $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM tickets t
          JOIN sessions s ON s.id = t.session_id
         WHERE t.order_id = p_order_id
           AND s.starts_at - now() < INTERVAL '1 hour'
    ) THEN
        RAISE EXCEPTION 'Возврат невозможен: до сеанса меньше часа';
    END IF;

    UPDATE tickets SET status = 'refunded' WHERE order_id = p_order_id;
    UPDATE orders  SET status = 'refunded' WHERE id = p_order_id;
END;
$$;
-- +goose StatementEnd
