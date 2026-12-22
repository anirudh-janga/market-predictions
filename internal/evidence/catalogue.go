package evidence

import (
	"context"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/model"
	"github.com/anirudh-janga/market-predictions/internal/study"
)

// The studies. Tests are corrected for multiplicity within each.
const (
	StudyMarket       = "market"
	StudyCrossSection = "cross-section"
	StudyCrowding     = "crowding"
	StudyRisk         = "risk"
)

// trial is one data set at one horizon, with the models to test on it.
type trial struct {
	study    string
	build    func(context.Context, study.Source, domain.Horizon) (study.Study, error)
	baseline model.Model
	models   []model.Model
	combine  bool // also test the combinations of these models and the baseline
}

// sortNames maps each sort of US companies to the registered name of its model.
func sortNames() map[string]string {
	return map[string]string{
		"value": "value", "profitability": "profitability", "investment": "investment",
		"momentum": "momentum", "variance": "low-volatility", "beta": "low-beta",
	}
}

// PremiumName returns the registered name of the model for a sort.
func PremiumName(sort string) string { return sortNames()[sort] }

// PremiumModel returns the registered model for a sort: excess return in proportion to
// the decile's score.
func PremiumModel(sort string) (model.Model, error) {
	return model.TunedTilt(model.NewTilt(sortNames()[sort], model.Zero{}, study.Score, model.Positive))
}

// trials lists every registered hypothesis.
func trials(sorts []string) ([]trial, error) {
	market, err := marketModels()
	if err != nil {
		return nil, err
	}
	out := []trial{{study: StudyMarket, build: study.Market, baseline: model.Mean{}, models: market, combine: true}}
	for _, sort := range sorts {
		premium, err := PremiumModel(sort)
		if err != nil {
			return nil, err
		}
		out = append(out, trial{
			study: StudyCrossSection, baseline: model.Zero{}, models: []model.Model{premium},
			build: func(ctx context.Context, src study.Source, h domain.Horizon) (study.Study, error) {
				return study.CrossSection(ctx, src, sort, h)
			},
		})
	}
	crowding, err := model.TunedTilt(model.NewTilt("crowding", model.Mean{}, study.ShareGain, model.Negative))
	if err != nil {
		return nil, err
	}
	past := model.NewLine(study.LogVolatility36)
	entropy, err := model.TunedTilt(model.NewCentredTilt("entropy", past, study.Entropy, model.Either))
	if err != nil {
		return nil, err
	}
	hurst, err := model.TunedTilt(model.NewCentredTilt("hurst", past, study.Hurst, model.Either))
	if err != nil {
		return nil, err
	}
	return append(out,
		trial{study: StudyCrowding, build: study.Crowding, baseline: model.Mean{}, models: []model.Model{crowding}},
		trial{study: StudyRisk, build: study.Risk, baseline: past, models: []model.Model{entropy, hurst}},
	), nil
}

func marketModels() ([]model.Model, error) {
	cape, err := model.TunedTilt(model.NewCentredTilt("cape", model.Mean{}, study.LogCAPE, model.Negative))
	if err != nil {
		return nil, err
	}
	regime, err := model.TunedRegime("regime", study.Volatility12)
	if err != nil {
		return nil, err
	}
	neighbours, err := model.TunedNeighbours("neighbours",
		study.AnnualReturn(0), study.AnnualReturn(1), study.AnnualReturn(2), study.AnnualReturn(3))
	if err != nil {
		return nil, err
	}
	return []model.Model{cape, regime, neighbours}, nil
}
