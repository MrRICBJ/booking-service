-- btree_gist lets a GiST exclusion constraint combine an equality test on
-- room_id with a range-overlap test on the booking interval.
CREATE EXTENSION IF NOT EXISTS btree_gist;

CREATE TABLE IF NOT EXISTS rooms (
    id   TEXT PRIMARY KEY,
    name TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS bookings (
    id              TEXT PRIMARY KEY,
    room_id         TEXT NOT NULL REFERENCES rooms (id),
    during          TSTZRANGE NOT NULL,
    status          TEXT NOT NULL CHECK (status IN ('HELD', 'CONFIRMED', 'CANCELLED', 'EXPIRED')),
    hold_expires_at TIMESTAMPTZ NOT NULL,
    version         BIGINT NOT NULL DEFAULT 0,
    created_at      TIMESTAMPTZ NOT NULL,

    -- The core invariant, enforced by the database itself: two bookings that
    -- are still active (HELD or CONFIRMED) may never overlap on the same room.
    -- Cancelled and expired bookings are excluded by the WHERE clause, which is
    -- why the ExpireHolds sweep must run to release abandoned holds.
    CONSTRAINT no_overlap EXCLUDE USING gist (
        room_id WITH =,
        during WITH &&
    ) WHERE (status IN ('HELD', 'CONFIRMED'))
);
CREATE INDEX IF NOT EXISTS bookings_room_idx ON bookings (room_id);

-- idempotency_keys stores the result of each processed operation so retries
-- replay the original outcome instead of acting twice.
CREATE TABLE IF NOT EXISTS idempotency_keys (
    key        TEXT PRIMARY KEY,
    result     JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
