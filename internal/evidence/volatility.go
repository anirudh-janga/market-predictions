package evidence

import (
	"context"
	"fmt"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/model"
	"github.com/anirudh-janga/market-predictions/internal/stats"
	"github.com/anirudh-janga/market-predictions/internal/study"
)

// DevelopVolatility runs the volatility model, registered later than the others, on
// outcomes that ended by the development cut-off. It is corrected for multiplicity
// together with the first report's risk study, whose own figures stay as they are.
func DevelopVolatility(ctx context.Context, src study.Source, forecast study.Forecaster, first Report) (Report, error) {
	var p []float64
	for _, f := range first.Findings {
		if f.Study == StudyRisk {
			p = append(p, f.Development.PValue)
		}
	}
	const testsBefore = 6 // two models at three horizons
	if len(p) != testsBefore {
		return Report{}, fmt.Errorf("the first report has %d risk tests, want %d", len(p), testsBefore)
	}
	volatility, err := study.ForecastVolatility(ctx, src, developmentEnd(), forecast)
	if err != nil {
		return Report{}, err
	}
	past := model.NewLine(study.LogVolatility36)
	garch, err := model.TunedTilt(model.NewCentredTilt("garch", past, study.ExpectedVolatility, model.Positive))
	if err != nil {
		return Report{}, err
	}
	t := trial{
		study: StudyRisk, baseline: past, models: []model.Model{garch},
		build: func(ctx context.Context, src study.Source, h domain.Horizon) (study.Study, error) {
			return study.RiskWith(ctx, src, h, volatility)
		},
	}
	out := Report{DataThrough: developmentEnd().String(), FailedFits: volatility.Failed()}
	for _, h := range domain.Horizons() {
		findings, err := t.develop(ctx, src, h)
		if err != nil {
			return Report{}, fmt.Errorf("develop %s at %s: %w", garch.Name(), h, err)
		}
		out.Findings = append(out.Findings, findings...)
		p = append(p, findings[0].Development.PValue)
	}
	for i, adjusted := range stats.Holm(p)[testsBefore:] {
		out.Findings[i].Development.HolmPValue = adjusted
	}
	return out, nil
}
