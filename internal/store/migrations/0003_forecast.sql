CREATE TABLE company (
    ticker TEXT PRIMARY KEY,
    cik    TEXT NOT NULL,
    name   TEXT NOT NULL
) STRICT, WITHOUT ROWID;

-- Every forecast made, kept as it was made. The triggers hold even if the code is wrong.
CREATE TABLE forecast (
    id      INTEGER PRIMARY KEY,
    ticker  TEXT    NOT NULL,
    made    TEXT    NOT NULL, -- YYYY-MM-DD
    years   INTEGER NOT NULL,
    version TEXT    NOT NULL, -- of the models
    priced  TEXT    NOT NULL, -- day of the last price, YYYY-MM-DD
    usd     REAL    NOT NULL, -- that price
    middle  REAL    NOT NULL, -- yearly return
    low     REAL    NOT NULL,
    high    REAL    NOT NULL,
    level   REAL    NOT NULL, -- probability of low to high
    gains   REAL    NOT NULL, -- probability
    beats   REAL    NOT NULL, -- probability
    UNIQUE (ticker, made, years, version)
) STRICT;

CREATE TRIGGER forecast_is_final BEFORE UPDATE ON forecast
BEGIN SELECT RAISE(ABORT, 'a forecast cannot be changed'); END;

CREATE TRIGGER forecast_is_kept BEFORE DELETE ON forecast
BEGIN SELECT RAISE(ABORT, 'a forecast cannot be deleted'); END;

-- REPLACE deletes the old row without running the trigger above, so an insert that would
-- replace one is skipped instead.
CREATE TRIGGER forecast_is_not_replaced BEFORE INSERT ON forecast
WHEN EXISTS (
    SELECT 1 FROM forecast
    WHERE id = NEW.id
       OR (ticker = NEW.ticker AND made = NEW.made AND years = NEW.years AND version = NEW.version)
)
BEGIN SELECT RAISE(IGNORE); END;
