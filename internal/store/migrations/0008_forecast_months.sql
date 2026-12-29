-- Horizons are now counted in months. The forecasts move to a new table as they are, because
-- the old one refuses changes.
CREATE TABLE forecast_in_months (
    id      INTEGER PRIMARY KEY,
    ticker  TEXT    NOT NULL,
    made    TEXT    NOT NULL, -- YYYY-MM-DD
    months  INTEGER NOT NULL,
    version TEXT    NOT NULL, -- of the models
    priced  TEXT    NOT NULL, -- day of the last price, YYYY-MM-DD
    usd     REAL    NOT NULL, -- that price
    middle  REAL    NOT NULL, -- yearly return
    low     REAL    NOT NULL,
    high    REAL    NOT NULL,
    level   REAL    NOT NULL, -- probability of low to high
    gains   REAL    NOT NULL, -- probability
    beats   REAL    NOT NULL, -- probability
    UNIQUE (ticker, made, months, version)
) STRICT;

INSERT INTO forecast_in_months SELECT id, ticker, made, years * 12, version, priced, usd, middle, low, high, level, gains, beats FROM forecast;
DROP TABLE forecast;
ALTER TABLE forecast_in_months RENAME TO forecast;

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
       OR (ticker = NEW.ticker AND made = NEW.made AND months = NEW.months AND version = NEW.version)
)
BEGIN SELECT RAISE(IGNORE); END;
