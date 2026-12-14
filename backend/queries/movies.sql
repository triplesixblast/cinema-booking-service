-- name: ListMovies :many
SELECT id, title, duration_min, age_rating, release_year, description, poster_url,
       count(*) OVER () AS total
  FROM movies
 WHERE sqlc.narg(pattern)::text IS NULL
    OR title ILIKE sqlc.narg(pattern)
 ORDER BY title, id
 LIMIT @row_limit OFFSET @row_offset;

-- name: CountMovies :one
SELECT count(*)
  FROM movies
 WHERE sqlc.narg(pattern)::text IS NULL
    OR title ILIKE sqlc.narg(pattern);

-- name: GetMovie :one
SELECT id, title, duration_min, age_rating, release_year, description, poster_url
  FROM movies
 WHERE id = @id;

-- name: ListMoviesByIDs :many
SELECT id, title, duration_min, age_rating, release_year, description, poster_url
  FROM movies
 WHERE id = ANY(@ids::int[]);

-- name: ListMovieGenres :many
SELECT mg.movie_id, g.id, g.name
  FROM movie_genres mg
  JOIN genres g ON g.id = mg.genre_id
 WHERE mg.movie_id = ANY(@movie_ids::int[])
 ORDER BY g.name;

-- name: CreateMovie :one
INSERT INTO movies (title, duration_min, age_rating, release_year, description, poster_url)
VALUES (@title, @duration_min, @age_rating, @release_year, @description, @poster_url)
RETURNING id;

-- name: UpdateMovie :execrows
UPDATE movies
   SET title        = @title,
       duration_min = @duration_min,
       age_rating   = @age_rating,
       release_year = @release_year,
       description  = @description,
       poster_url   = @poster_url
 WHERE id = @id;

-- name: DeleteMovieGenres :exec
DELETE FROM movie_genres
 WHERE movie_id = @movie_id;

-- name: AddMovieGenres :exec
INSERT INTO movie_genres (movie_id, genre_id)
SELECT @movie_id, unnest(@genre_ids::int[]);

-- name: DeleteMovie :execrows
DELETE FROM movies
 WHERE id = @id;
