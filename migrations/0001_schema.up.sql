CREATE TABLE garages (
    code text PRIMARY KEY,
    name text NOT NULL
);

CREATE TABLE terminals (
    code  char(3) PRIMARY KEY,
    city  text NOT NULL,
    tz    text NOT NULL
);

CREATE TABLE drivers (
    registration text PRIMARY KEY CHECK (registration ~ '^[0-9]{1,8}$'),
    name         text NOT NULL,
    garage_code  text NOT NULL REFERENCES garages (code)
);

CREATE TABLE vehicles (
    prefix      text PRIMARY KEY CHECK (char_length(prefix) BETWEEN 1 AND 6),
    garage_code text NOT NULL REFERENCES garages (code)
);

CREATE TABLE trips (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    external_id         text NOT NULL UNIQUE,
    garage_code         text NOT NULL REFERENCES garages (code),
    line_code           text NOT NULL,
    origin              char(3) NOT NULL REFERENCES terminals (code),
    destination         char(3) NOT NULL REFERENCES terminals (code),
    departure           timestamptz NOT NULL,
    arrival             timestamptz NOT NULL,
    status              text NOT NULL CHECK (status IN ('scheduled', 'cancelled')),
    updated_at          timestamptz NOT NULL,
    driver_registration text REFERENCES drivers (registration),
    vehicle_prefix      text REFERENCES vehicles (prefix),
    CHECK ((driver_registration IS NULL) = (vehicle_prefix IS NULL)),
    CHECK (status <> 'cancelled' OR driver_registration IS NULL),
    CHECK (arrival > departure)
);

CREATE INDEX trips_driver_departure_idx  ON trips (driver_registration, departure) WHERE status = 'scheduled';
CREATE INDEX trips_vehicle_departure_idx ON trips (vehicle_prefix, departure)      WHERE status = 'scheduled';
CREATE INDEX trips_garage_departure_idx  ON trips (garage_code, departure);
