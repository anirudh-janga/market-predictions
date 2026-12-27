-- What agents concluded about companies. Like forecasts, never updated or deleted.
CREATE TABLE opinion (
    id     INTEGER PRIMARY KEY,
    ticker TEXT NOT NULL,
    made   TEXT NOT NULL, -- YYYY-MM-DD
    author TEXT NOT NULL, -- the program that the agent runs in
    lean   TEXT NOT NULL CHECK (lean IN ('bearish', 'neutral', 'bullish')),
    text   TEXT NOT NULL,
    UNIQUE (ticker, made, author, lean, text)
) STRICT;
