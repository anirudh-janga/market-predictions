package store

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/anirudh-janga/market-predictions/internal/domain"
)

// SaveForecasts keeps forecasts for good and returns how many were new. The first forecast
// for a share, day, horizon and version stands; repeating it changes nothing.
func (s *Store) SaveForecasts(ctx context.Context, forecasts []domain.Forecast) (int, error) {
	added := 0
	err := s.write(ctx, func(tx *sql.Tx) error {
		for _, f := range forecasts {
			result, err := tx.ExecContext(ctx,
				`INSERT INTO forecast (ticker, made, months, version, priced, usd, middle, low, high, level, gains, beats, method, plain_low, plain_high)
				 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
				f.Ticker().String(), f.Made().String(), f.Horizon().Months(), f.Version(),
				f.Quote().Day().String(), f.Quote().Price().USD(), f.Return(),
				f.Range().Low(), f.Range().High(), f.Range().Level().Float(),
				f.Gains().Float(), f.BeatsMarket().Float(),
				f.Method(), f.Plain().Low(), f.Plain().High())
			if err != nil {
				return err
			}
			n, err := result.RowsAffected()
			if err != nil {
				return err
			}
			added += int(n)
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("save forecasts: %w", err)
	}
	return added, nil
}

// Forecasts returns every forecast kept, oldest first.
func (s *Store) Forecasts(ctx context.Context) ([]domain.Forecast, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT ticker, made, months, version, priced, usd, middle, low, high, level, gains, beats,
			method, coalesce(plain_low, low), coalesce(plain_high, high)
		 FROM forecast ORDER BY made, ticker, months, version`)
	if err != nil {
		return nil, fmt.Errorf("load forecasts: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []domain.Forecast
	for rows.Next() {
		var r forecastRow
		if err := rows.Scan(&r.ticker, &r.made, &r.months, &r.version, &r.priced, &r.usd,
			&r.middle, &r.low, &r.high, &r.level, &r.gains, &r.beats,
			&r.method, &r.plainLow, &r.plainHigh); err != nil {
			return nil, fmt.Errorf("load forecasts: %w", err)
		}
		f, err := r.decode()
		if err != nil {
			return nil, fmt.Errorf("load forecasts: %w", err)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

type forecastRow struct {
	ticker, made, version, priced string
	months                        int
	usd, middle, low, high        float64
	level, gains, beats           float64
	method                        string
	plainLow, plainHigh           float64
}

func (r forecastRow) decode() (domain.Forecast, error) {
	var d decoder
	ticker := decode(&d, domain.NewTicker, r.ticker)
	made, priced := decode(&d, domain.ParseDate, r.made), decode(&d, domain.ParseDate, r.priced)
	price := decode(&d, domain.NewPrice, r.usd)
	horizon := decode(&d, domain.ParseHorizon, r.months)
	level := decode(&d, domain.NewProbability, r.level)
	gains, beats := decode(&d, domain.NewProbability, r.gains), decode(&d, domain.NewProbability, r.beats)
	if d.err != nil {
		return domain.Forecast{}, d.err
	}
	interval, err := domain.NewInterval(r.low, r.high, level)
	if err != nil {
		return domain.Forecast{}, err
	}
	plain, err := domain.NewInterval(r.plainLow, r.plainHigh, level)
	if err != nil {
		return domain.Forecast{}, err
	}
	basis, err := domain.NewBasis(r.version, r.method, plain)
	if err != nil {
		return domain.Forecast{}, err
	}
	return domain.NewForecast(ticker, made, domain.NewQuote(priced, price), horizon, basis, r.middle, interval, gains, beats)
}

// decoder keeps the first error, so that a row of many columns can be read in one go.
type decoder struct{ err error }

func decode[Raw, Value any](d *decoder, parse func(Raw) (Value, error), raw Raw) Value {
	v, err := parse(raw)
	if err != nil && d.err == nil {
		d.err = err
	}
	return v
}
