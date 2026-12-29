-- What each method expected when a forecast was made, so that methods can be compared later.
-- Forecasts from before have none.
CREATE TABLE forecast_estimate (
    forecast   INTEGER NOT NULL REFERENCES forecast (id),
    method     TEXT    NOT NULL,
    volatility REAL    NOT NULL, -- yearly standard deviation of daily returns
    PRIMARY KEY (forecast, method)
) STRICT, WITHOUT ROWID;

CREATE TRIGGER forecast_estimate_is_final BEFORE UPDATE ON forecast_estimate
BEGIN SELECT RAISE(ABORT, 'a forecast cannot be changed'); END;

CREATE TRIGGER forecast_estimate_is_kept BEFORE DELETE ON forecast_estimate
BEGIN SELECT RAISE(ABORT, 'a forecast cannot be deleted'); END;
