-- The last attempt to update each source of data.
CREATE TABLE source (
    name    TEXT PRIMARY KEY,
    tried   TEXT    NOT NULL, -- YYYY-MM-DD
    added   INTEGER NOT NULL,
    problem TEXT    NOT NULL, -- empty if it worked
    updated TEXT              -- day of the last attempt that worked, if any did
) STRICT, WITHOUT ROWID;
