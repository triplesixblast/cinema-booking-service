-- +goose Up
CREATE TYPE seat_type     AS ENUM ('standard', 'vip', 'sofa');
CREATE TYPE order_status  AS ENUM ('pending', 'paid', 'cancelled', 'refunded');
CREATE TYPE ticket_status AS ENUM ('active', 'refunded');

CREATE TABLE genres (
    id   INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name VARCHAR(50) NOT NULL UNIQUE
);

CREATE TABLE movies (
    id           INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    title        VARCHAR(200) NOT NULL,
    duration_min INT          NOT NULL CHECK (duration_min BETWEEN 1 AND 400),
    age_rating   VARCHAR(3)   NOT NULL CHECK (age_rating IN ('0+','6+','12+','16+','18+')),
    release_year INT          CHECK (release_year BETWEEN 1895 AND 2100),
    description  TEXT
);

CREATE TABLE movie_genres (
    movie_id INT REFERENCES movies(id) ON DELETE CASCADE,
    genre_id INT REFERENCES genres(id) ON DELETE CASCADE,
    PRIMARY KEY (movie_id, genre_id)
);

CREATE TABLE halls (
    id        INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name      VARCHAR(50) NOT NULL UNIQUE,
    hall_type VARCHAR(10) NOT NULL DEFAULT '2D' CHECK (hall_type IN ('2D','3D','IMAX'))
);

CREATE TABLE seats (
    id        INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    hall_id   INT       NOT NULL REFERENCES halls(id) ON DELETE CASCADE,
    row_num   INT       NOT NULL CHECK (row_num > 0),
    seat_num  INT       NOT NULL CHECK (seat_num > 0),
    seat_type seat_type NOT NULL DEFAULT 'standard',
    UNIQUE (hall_id, row_num, seat_num)
);

CREATE TABLE seat_price_coef (
    seat_type seat_type PRIMARY KEY,
    coef      NUMERIC(3,2) NOT NULL CHECK (coef > 0)
);

CREATE TABLE sessions (
    id         INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    movie_id   INT           NOT NULL REFERENCES movies(id),
    hall_id    INT           NOT NULL REFERENCES halls(id),
    starts_at  TIMESTAMP     NOT NULL,
    base_price NUMERIC(8,2)  NOT NULL CHECK (base_price > 0)
);

CREATE TABLE customers (
    id         INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    full_name  VARCHAR(150) NOT NULL,
    email      VARCHAR(150) NOT NULL UNIQUE CHECK (email LIKE '%@%'),
    phone      VARCHAR(20),
    created_at TIMESTAMP    NOT NULL DEFAULT now()
);

CREATE TABLE orders (
    id          INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    customer_id INT          NOT NULL REFERENCES customers(id),
    created_at  TIMESTAMP    NOT NULL DEFAULT now(),
    status      order_status NOT NULL DEFAULT 'pending',
    total       NUMERIC(10,2) NOT NULL DEFAULT 0
);

CREATE TABLE tickets (
    id         INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id   INT           NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    session_id INT           NOT NULL REFERENCES sessions(id),
    seat_id    INT           NOT NULL REFERENCES seats(id),
    price      NUMERIC(8,2),
    status     ticket_status NOT NULL DEFAULT 'active'
);

CREATE UNIQUE INDEX uq_ticket_active_seat
    ON tickets (session_id, seat_id) WHERE status = 'active';

CREATE INDEX idx_sessions_starts   ON sessions (starts_at);
CREATE INDEX idx_sessions_hall     ON sessions (hall_id, starts_at);
CREATE INDEX idx_tickets_session   ON tickets (session_id);
CREATE INDEX idx_orders_customer   ON orders (customer_id);

CREATE TABLE session_price_log (
    id         INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    session_id INT          NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    old_price  NUMERIC(8,2) NOT NULL,
    new_price  NUMERIC(8,2) NOT NULL,
    changed_at TIMESTAMP    NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE session_price_log;
DROP TABLE tickets;
DROP TABLE orders;
DROP TABLE customers;
DROP TABLE sessions;
DROP TABLE seat_price_coef;
DROP TABLE seats;
DROP TABLE halls;
DROP TABLE movie_genres;
DROP TABLE movies;
DROP TABLE genres;
DROP TYPE ticket_status;
DROP TYPE order_status;
DROP TYPE seat_type;
