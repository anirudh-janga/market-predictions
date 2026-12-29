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
			if n == 0 {
				continue // its estimates stand as well
			}
			added++
			if err := saveEstimates(ctx, tx, result, f.Estimates()); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("save forecasts: %w", err)
	}
	return added, nil
}

// saveEstimates keeps the estimates behind the forecast that was just added.
func saveEstimates(ctx context.Context, tx *sql.Tx, added sql.Result, estimates []domain.Estimate) error {
	id, err := added.LastInsertId()
	if err != nil {
		return err
	}
	for _, e := range estimates {
		if _, err := tx.ExecContext(ctx, `INSERT INTO forecast_estimate (forecast, method, volatility) VALUES (?, ?, ?)`,
			id, e.Method(), e.Volatility()); err != nil {
			return err
		}
	}
	return nil
}

// estimates returns those behind every forecast, by its id.
func (s *Store) estimates(ctx context.Context) (map[int64][]domain.Estimate, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT forecast, method, volatility FROM forecast_estimate ORDER BY forecast, method`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[int64][]domain.Estimate{}
	for rows.Next() {
		var id int64
		var method string
		var volatility float64
		if err := rows.Scan(&id, &method, &volatility); err != nil {
			return nil, err
		}
		e, err := domain.NewEstimate(method, volatility)
		if err != nil {
			return nil, err
		}
		out[id] = append(out[id], e)
	}
	return out, rows.Err()
}

// Forecasts returns every forecast kept, oldest first.
func (s *Store) Forecasts(ctx context.Context) ([]domain.Forecast, error) {
	estimates, err := s.estimates(ctx)
	if err != nil {
		return nil, fmt.Errorf("load forecasts: %w", err)
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, ticker, made, months, version, priced, usd, middle, low, high, level, gains, beats,
			method, coalesce(plain_low, low), coalesce(plain_high, high)
		 FROM forecast ORDER BY made, ticker, months, version`)
	if err != nil {
		return nil, fmt.Errorf("load forecasts: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []domain.Forecast
	for rows.Next() {
		var r forecastRow
		if err := rows.Scan(&r.id, &r.ticker, &r.made, &r.months, &r.version, &r.priced, &r.usd,
			&r.middle, &r.low, &r.high, &r.level, &r.gains, &r.beats,
			&r.method, &r.plainLow, &r.plainHigh); err != nil {
			return nil, fmt.Errorf("load forecasts: %w", err)
		}
		f, err := r.decode(estimates[r.id])
		if err != nil {
			return nil, fmt.Errorf("load forecasts: %w", err)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

type forecastRow struct {
	id                            int64
	ticker, made, version, priced string
	months                        int
	usd, middle, low, high        float64
	level, gains, beats           float64
	method                        string
	plainLow, plainHigh           float64
}

func (r forecastRow) decode(estimates []domain.Estimate) (domain.Forecast, error) {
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
	basis, err := domain.NewBasis(r.version, r.method, plain, estimates...)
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
