-- +goose Up
-- без уникального индекса не работает REFRESH MATERIALIZED VIEW CONCURRENTLY
CREATE UNIQUE INDEX uq_movie_revenue_id ON movie_revenue (id);

-- +goose Down
DROP INDEX uq_movie_revenue_id;
