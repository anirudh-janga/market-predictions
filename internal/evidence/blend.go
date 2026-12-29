package evidence

import (
	"bytes"
	"context"
	_ "embed" // for the results
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/backtest"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/model"
	"github.com/anirudh-janga/market-predictions/internal/study"
	"github.com/anirudh-janga/market-predictions/internal/volatility"
)

// StudyBlend names the study of whether a blend with Chronos-3 beats the model in use.
const StudyBlend = "blend"

// blendMix holds the shares that Chronos-3 may have, as registered.
func blendMix() backtest.Mix {
	return backtest.Mix{Shares: []float64{0.1, 0.2, 0.3, 0.4}, Start: 0.2, MinMonths: 120}
}

// firstUnseen is the first month after the data that Chronos-3 was trained on.
func firstUnseen() domain.Month { return domain.MonthOf(2025, time.February) }

// Blend is what the study found at one horizon. The baseline of its figures is the model in use,
// not the plain average.
type Blend struct {
	Finding
	Alone  float64      `json:"chronos_3_alone_r2"`        // over the same months as the latest test
	Unseen *Unseen      `json:"unseen_by_model,omitempty"` // nil until the holdout is run
	Share  float64      `json:"chronos_3_share"`           // from every outcome used
	Fit    model.Linear `json:"chronos_3_weights"`         // from every outcome used
}

// Unseen is the part of the holdout that Chronos-3 cannot know. It is too short to tell skill
// from luck.
type Unseen struct {
	Months   int     `json:"months"`
	RSquared float64 `json:"out_of_sample_r2"`
}

// Used reports whether the blend replaces the model in use.
func (b Blend) Used() bool {
	return b.Grade().Weight() > 0 && b.Unseen != nil && b.Unseen.RSquared > 0
}

// DevelopBlend tests the blend on outcomes that ended by the development cut-off.
func DevelopBlend(ctx context.Context, src study.Source) ([]Blend, error) {
	var out []Blend
	for _, h := range domain.Horizons() {
		history, alone, mixed, err := blendTracks(ctx, src, h, developmentEnd())
		if err != nil {
			return nil, err
		}
		b := Blend{Finding: Finding{Study: StudyBlend, Model: mixed.Name(), Months: h.Months()}}
		if b.Development, err = development(mixed, h); err != nil {
			return nil, err
		}
		if err := b.learn(history, alone, alone, developmentEnd()); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	findings := make([]Finding, len(out))
	for i, b := range out {
		findings[i] = b.Finding
	}
	correctForMultiplicity(findings)
	for i := range out {
		out[i].Finding = findings[i]
	}
	return out, nil
}

// ConfirmBlend scores the forecasts made after the cut-off, for the horizons that passed. It
// refuses results that already have a holdout.
func ConfirmBlend(ctx context.Context, src study.Source, developed []Blend) ([]Blend, error) {
	var out []Blend
	for _, b := range developed {
		if b.Holdout != nil {
			return nil, fmt.Errorf("the holdout of the blend was already run")
		}
		h, err := domain.ParseHorizon(b.Months)
		if err != nil {
			return nil, err
		}
		if b.promising() {
			if err := b.confirm(ctx, src, h); err != nil {
				return nil, fmt.Errorf("confirm the blend at %s: %w", h, err)
			}
		}
		out = append(out, b)
	}
	return out, nil
}

func (b *Blend) confirm(ctx context.Context, src study.Source, h domain.Horizon) error {
	end := domain.MonthOf(9999, time.December)
	history, alone, mixed, err := blendTracks(ctx, src, h, end)
	if err != nil {
		return err
	}
	if b.Holdout, err = holdout(mixed, h, b.Development); err != nil {
		return err
	}
	unseen, err := mixed.MadeFrom(firstUnseen())
	if err != nil {
		return err
	}
	b.Unseen = &Unseen{unseen.Months(), unseen.RSquared()}
	late, err := alone.MadeFrom(developmentEnd().Add(1))
	if err != nil {
		return err
	}
	return b.learn(history, alone, late, end)
}

// learn fills in what the program needs from the whole record of Chronos-3, and how it did by
// itself in the part of it that was tested last.
func (b *Blend) learn(history model.History, record, tested backtest.Track, end domain.Month) error {
	b.Alone, b.Share = tested.RSquared(), record.ShareIn(end, blendMix())
	var err error
	b.Fit, err = volatility.Pretrained().FitLinear(history.KnownBy(end))
	return err
}

// blendTracks walks Chronos-3 forward beside the model in use, alone and blended with it.
func blendTracks(ctx context.Context, src study.Source, h domain.Horizon, end domain.Month) (history model.History, alone, mixed backtest.Track, err error) {
	s, err := study.PretrainedMovement(ctx, src, h)
	if err != nil {
		return history, alone, mixed, err
	}
	if history, err = s.History(); err != nil {
		return history, alone, mixed, err
	}
	alone, err = backtest.Walk(ctx, history, volatility.Pretrained(), volatility.Current(), firstForecastMonths, end)
	if err != nil {
		return history, alone, mixed, err
	}
	mixed, err = alone.Mixed(StudyBlend, blendMix())
	return history, alone, mixed, err
}

//go:embed blend.json
var blendResults []byte

// PublishedBlend returns the results of the blend that ship with the program.
func PublishedBlend() ([]Blend, error) { return ReadBlend(bytes.NewReader(blendResults)) }

// ReadBlend loads results saved as JSON.
func ReadBlend(r io.Reader) ([]Blend, error) {
	var out []Blend
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		return nil, fmt.Errorf("read the results of the blend: %w", err)
	}
	return out, nil
}
