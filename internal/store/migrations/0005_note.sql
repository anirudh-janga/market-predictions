CREATE TABLE note (
    id      INTEGER PRIMARY KEY,
    subject TEXT NOT NULL,
    made    TEXT NOT NULL, -- YYYY-MM-DD
    source  TEXT NOT NULL, -- web address
    text    TEXT NOT NULL,
    UNIQUE (subject, source, text)
) STRICT;
