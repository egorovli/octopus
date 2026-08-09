CREATE TABLE polls (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    observed_at_utc TEXT NOT NULL,
    duration_ms     INTEGER NOT NULL CHECK (duration_ms >= 0),
    outcome         TEXT NOT NULL CHECK (
        outcome IN ('ok', 'missing_group', 'http_error', 'parse_error', 'timeout')
    ),
    http_status     INTEGER,
    raw_json        TEXT,
    error           TEXT
);

CREATE INDEX polls_observed_at_utc_idx ON polls(observed_at_utc);

CREATE TABLE counts (
    poll_id       INTEGER NOT NULL REFERENCES polls(id) ON DELETE CASCADE,
    location_name TEXT NOT NULL,
    service_group TEXT NOT NULL,
    people_count  INTEGER NOT NULL CHECK (people_count >= 0),
    PRIMARY KEY (poll_id, location_name, service_group)
);

CREATE INDEX counts_lookup_idx ON counts(location_name, service_group, poll_id);
