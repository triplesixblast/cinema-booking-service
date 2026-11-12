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

-- +goose Down
DROP TRIGGER movie_duration_check ON movies;
DROP FUNCTION trg_check_movie_duration();
