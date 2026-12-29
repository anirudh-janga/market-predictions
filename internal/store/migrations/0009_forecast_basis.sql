-- What made the width of the range, and the range that the plain average gives. Forecasts from
-- before used the average, so theirs is their own.
ALTER TABLE forecast ADD COLUMN method TEXT NOT NULL DEFAULT 'past-average';
ALTER TABLE forecast ADD COLUMN plain_low REAL;
ALTER TABLE forecast ADD COLUMN plain_high REAL;
