-- +goose Up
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
