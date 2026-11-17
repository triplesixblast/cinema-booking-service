-- name: TryLockMovieRevenueRefresh :one
-- блокировка держится до конца транзакции. кто её не получил, не ждёт: обновление уже идёт
SELECT pg_try_advisory_xact_lock(hashtext('cinema:movie_revenue'));

-- name: RefreshMovieRevenue :exec
REFRESH MATERIALIZED VIEW CONCURRENTLY movie_revenue;
