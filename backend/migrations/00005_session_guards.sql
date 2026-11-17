-- +goose Up
-- если фильм стал длиннее, его будущие сеансы могут наложиться на соседние в зале

-- +goose StatementBegin
CREATE FUNCTION trg_check_movie_duration() RETURNS trigger AS $$
BEGIN
    IF EXISTS (
        SELECT 1
          FROM sessions s
          JOIN sessions o  ON o.hall_id = s.hall_id AND o.id <> s.id
          JOIN movies   om ON om.id = o.movie_id
         WHERE s.movie_id = NEW.id
           AND s.starts_at + (NEW.duration_min + 15) * INTERVAL '1 minute' > now()
           AND s.starts_at < o.starts_at + (om.duration_min + 15) * INTERVAL '1 minute'
           AND o.starts_at < s.starts_at + (NEW.duration_min + 15) * INTERVAL '1 minute'
    ) THEN
        RAISE EXCEPTION 'С новой длительностью сеансы фильма % пересекаются с другими сеансами', NEW.id
            USING ERRCODE = 'P0101';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER movie_duration_check
    AFTER UPDATE OF duration_min ON movies
    FOR EACH ROW WHEN (NEW.duration_min > OLD.duration_min)
    EXECUTE FUNCTION trg_check_movie_duration();

-- проданный билет привязан к месту в зале и ко времени сеанса,
-- поэтому после продажи менять можно только цену для следующих покупок

-- +goose StatementBegin
CREATE FUNCTION trg_check_session_tickets() RETURNS trigger AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM tickets WHERE session_id = OLD.id AND status = 'active') THEN
        RAISE EXCEPTION 'На сеанс % проданы билеты: фильм, зал и время менять нельзя', OLD.id
            USING ERRCODE = 'P0106';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER session_tickets_guard
    BEFORE UPDATE OF movie_id, hall_id, starts_at ON sessions
    FOR EACH ROW
    WHEN (NEW.movie_id <> OLD.movie_id OR NEW.hall_id <> OLD.hall_id OR NEW.starts_at <> OLD.starts_at)
    EXECUTE FUNCTION trg_check_session_tickets();

-- +goose Down
DROP TRIGGER session_tickets_guard ON sessions;
DROP FUNCTION trg_check_session_tickets();

DROP TRIGGER movie_duration_check ON movies;
DROP FUNCTION trg_check_movie_duration();
