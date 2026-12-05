CREATE TABLE IF NOT EXISTS image_catalog (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    revision BIGINT NOT NULL,
    payload TEXT NOT NULL
);
