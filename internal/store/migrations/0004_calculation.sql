-- Results of calculations. The key covers everything that went in, so a result never changes.
CREATE TABLE calculation (
    id      INTEGER PRIMARY KEY,
    key     TEXT NOT NULL UNIQUE,
    kind    TEXT NOT NULL,
    subject TEXT NOT NULL,
    made    TEXT NOT NULL, -- YYYY-MM-DD
    result  TEXT NOT NULL, -- JSON
    used    INTEGER NOT NULL -- rises each time the result is asked for, so the highest is current
) STRICT;

CREATE INDEX calculation_by_subject ON calculation (subject, kind, used);
