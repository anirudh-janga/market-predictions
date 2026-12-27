package store

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

// SaveObservations adds new figures to a series and returns how many were added. Figures
// already stored are skipped, so the same download can be saved any number of times. A
// download must give each month once.
//
// A figure that differs from the stored one is a revision. It is added beside the original
// as public from the day it was retrieved, because that is the first day this program
// could have known it.
func (s *Store) SaveObservations(ctx context.Context, name timeline.Name, obs []timeline.Observation, retrieved domain.Date) (int, error) {
	if m, repeated := repeatedMonth(obs); repeated {
		return 0, fmt.Errorf("save series %s: %s appears twice", name, m)
	}
	added := 0
	err := s.write(ctx, func(tx *sql.Tx) error {
		id, err := seriesID(ctx, tx, name)
		if err != nil {
			return err
		}
		stored, err := latestValues(ctx, tx, id)
		if err != nil {
			return err
		}
		insert, err := tx.PrepareContext(ctx,
			`INSERT INTO observation (series_id, month, public, value) VALUES (?, ?, ?, ?)
			 ON CONFLICT DO UPDATE SET value = excluded.value`)
		if err != nil {
			return err
		}
		defer func() { _ = insert.Close() }()
		for _, o := range obs {
			value, exists := stored[o.Month().String()]
			if exists && value == o.Value() {
				continue
			}
			public := o.Public()
			if exists && public.Before(retrieved) {
				public = retrieved
			}
			if _, err := insert.ExecContext(ctx, id, o.Month().String(), public.String(), o.Value()); err != nil {
				return err
			}
			added++
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("save series %s: %w", name, err)
	}
	return added, nil
}

func repeatedMonth(obs []timeline.Observation) (domain.Month, bool) {
	seen := make(map[domain.Month]bool, len(obs))
	for _, o := range obs {
		if seen[o.Month()] {
			return o.Month(), true
		}
		seen[o.Month()] = true
	}
	return domain.Month{}, false
}

func seriesID(ctx context.Context, tx *sql.Tx, name timeline.Name) (int64, error) {
	if _, err := tx.ExecContext(ctx, "INSERT INTO series (name) VALUES (?) ON CONFLICT DO NOTHING", name); err != nil {
		return 0, err
	}
	var id int64
	err := tx.QueryRowContext(ctx, "SELECT id FROM series WHERE name = ?", name).Scan(&id)
	return id, err
}

// latestValues returns the most recently published value of each month.
func latestValues(ctx context.Context, tx *sql.Tx, seriesID int64) (map[string]float64, error) {
	rows, err := tx.QueryContext(ctx,
		"SELECT month, value FROM observation WHERE series_id = ? ORDER BY month, public", seriesID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]float64{}
	for rows.Next() {
		var month string
		var value float64
		if err := rows.Scan(&month, &value); err != nil {
			return nil, err
		}
		out[month] = value
	}
	return out, rows.Err()
}

// Series returns a stored series, or ErrNotFound.
func (s *Store) Series(ctx context.Context, name timeline.Name) (timeline.Series, error) {
	obs, err := s.observations(ctx, name)
	if err != nil {
		return timeline.Series{}, fmt.Errorf("load series %s: %w", name, err)
	}
	if len(obs) == 0 {
		return timeline.Series{}, fmt.Errorf("series %s: %w", name, ErrNotFound)
	}
	return timeline.NewSeries(name, obs)
}

func (s *Store) observations(ctx context.Context, name timeline.Name) ([]timeline.Observation, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT o.month, o.public, o.value FROM observation o
		 JOIN series s ON s.id = o.series_id WHERE s.name = ? ORDER BY o.month, o.public`, name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []timeline.Observation
	for rows.Next() {
		var month, public string
		var value float64
		if err := rows.Scan(&month, &public, &value); err != nil {
			return nil, err
		}
		o, err := decodeObservation(month, public, value)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func decodeObservation(month, public string, value float64) (timeline.Observation, error) {
	first, err := domain.ParseDate(month + "-01")
	if err != nil {
		return timeline.Observation{}, err
	}
	day, err := domain.ParseDate(public)
	if err != nil {
		return timeline.Observation{}, err
	}
	return timeline.Observe(first.Month(), value, day)
}
