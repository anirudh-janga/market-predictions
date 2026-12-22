CREATE TABLE series (
    id   INTEGER PRIMARY KEY,
    name TEXT NOT NULL UNIQUE
) STRICT;

-- Append only. A revised figure is a new row with a later public date.
CREATE TABLE observation (
    series_id INTEGER NOT NULL REFERENCES series (id),
    month     TEXT    NOT NULL, -- YYYY-MM
    public    TEXT    NOT NULL, -- YYYY-MM-DD
    value     REAL    NOT NULL,
    PRIMARY KEY (series_id, month, public)
) STRICT, WITHOUT ROWID;
