-- Prices are adjusted for later splits, so a new download may replace old rows.
CREATE TABLE quote (
    ticker TEXT NOT NULL,
    day    TEXT NOT NULL, -- YYYY-MM-DD
    usd    REAL NOT NULL CHECK (usd > 0),
    PRIMARY KEY (ticker, day)
) STRICT, WITHOUT ROWID;
