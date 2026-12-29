package forecast

import (
	"fmt"

	"github.com/anirudh-janga/market-predictions/internal/company"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
	"github.com/anirudh-janga/market-predictions/internal/model"
	"github.com/anirudh-janga/market-predictions/internal/volatility"
)

// Estimates returns how much each method expects a company to move over a horizon, supported or
// not, so that all can be scored later. The sum is what Chronos-3 forecast for the company's
// relative variances over the horizon, or nil if it did not answer.
func (f Forecaster) Estimates(r company.Risk, h domain.Horizon, sum *float64) ([]domain.Estimate, error) {
	past, ok := r.Past()
	if !ok {
		return nil, nil
	}
	var out []domain.Estimate
	if fit, ok := f.found.Volatility(h); ok {
		e, err := estimate(fit.Model, past, past.Features(), fit.Linear)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	blend, ok := f.blend(h)
	if sum == nil || !ok {
		return out, nil
	}
	said, err := volatility.ChangeOf(*sum, h.Months())
	if err != nil {
		return nil, err
	}
	e, err := estimate(volatility.Pretrained().Name(), past, past.WithPretrained(said), blend.Fit)
	if err != nil {
		return nil, err
	}
	return append(out, e), nil
}

func estimate(method string, past volatility.Past, features map[model.Feature]float64, fitted model.Linear) (domain.Estimate, error) {
	c, err := model.NewCase("company", features)
	if err != nil {
		return domain.Estimate{}, err
	}
	change, err := fitted.Predict(c)
	if err != nil {
		return domain.Estimate{}, fmt.Errorf("%s: %w", method, err)
	}
	return domain.NewEstimate(method, past.Expected(change))
}

// weights returns how much each supported method counts, given how earlier forecasts did.
func (f Forecaster) weights(h domain.Horizon) []volatility.Share {
	fit, ok := f.found.Volatility(h)
	if !ok {
		return nil
	}
	blend, ok := f.blend(h)
	if !ok || !blend.Used() {
		return []volatility.Share{{Method: fit.Model, Weight: 1}}
	}
	start := []volatility.Share{
		{Method: fit.Model, Weight: 1 - blend.Share},
		{Method: volatility.Pretrained().Name(), Weight: blend.Share},
	}
	return volatility.Learn(start, f.record[h], h)
}

func (f Forecaster) blend(h domain.Horizon) (evidence.Blend, bool) {
	for _, b := range f.blends {
		if b.Months == h.Months() {
			return b, true
		}
	}
	return evidence.Blend{}, false
}
