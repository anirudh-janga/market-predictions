package evidence

import (
	"context"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/model"
	"github.com/anirudh-janga/market-predictions/internal/premium"
	"github.com/anirudh-janga/market-predictions/internal/study"
	"github.com/anirudh-janga/market-predictions/internal/volatility"
)

// The studies. Tests are corrected for multiplicity within each.
const (
	StudyCrossSection = "cross-section"
	StudyVolatility   = "volatility"
)

// trial is one data set at one horizon, with the models to test on it.
type trial struct {
	study    string
	build    func(context.Context, study.Source, domain.Horizon) (study.Study, error)
	baseline model.Model
	models   []model.Model
}

// PremiumModel returns the registered model for a premium: excess return in proportion to
// the decile's score.
func PremiumModel(p premium.Premium) (model.Model, error) {
	return model.TunedTilt(model.NewTilt(p.Model(), model.Zero{}, study.Score, model.Positive))
}

// trials lists the registered hypotheses whose code is still here. docs/EVIDENCE.md has the
// results of all.
func trials() ([]trial, error) {
	var out []trial
	for _, p := range premium.All() {
		excess, err := PremiumModel(p)
		if err != nil {
			return nil, err
		}
		out = append(out, trial{
			study: StudyCrossSection, baseline: model.Zero{}, models: []model.Model{excess},
			build: func(ctx context.Context, src study.Source, h domain.Horizon) (study.Study, error) {
				return study.CrossSection(ctx, src, p, h)
			},
		})
	}
	return append(out, trial{
		study: StudyVolatility, build: study.Movement, baseline: volatility.Baseline(), models: volatilityModels(),
	}), nil
}

func volatilityModels() []model.Model {
	var out []model.Model
	for _, m := range volatility.Models() {
		out = append(out, m)
	}
	return out
}
