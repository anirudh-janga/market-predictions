package evidence

import (
	"context"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/model"
	"github.com/anirudh-janga/market-predictions/internal/study"
	"github.com/anirudh-janga/market-predictions/internal/volatility"
)

// StudyVolatility names the study of how much prices move. Tests are corrected for
// multiplicity within each study.
const StudyVolatility = "volatility"

// trial is one data set at one horizon, with the models to test on it.
type trial struct {
	study    string
	build    func(context.Context, study.Source, domain.Horizon) (study.Study, error)
	baseline model.Model
	models   []model.Model
}

// trials lists the registered hypotheses whose code is still here. docs/EVIDENCE.md has the
// results of all.
func trials() []trial {
	return []trial{{
		study: StudyVolatility, build: study.Movement, baseline: volatility.Baseline(), models: volatilityModels(),
	}}
}

func volatilityModels() []model.Model {
	var out []model.Model
	for _, m := range volatility.Models() {
		out = append(out, m)
	}
	return out
}
