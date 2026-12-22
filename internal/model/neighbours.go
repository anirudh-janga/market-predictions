package model

import (
	"fmt"
	"slices"
)

// Neighbours forecasts the average outcome of the past moments most like the present one.
// If a market followed a low-dimensional chaotic system, moments that look alike would
// have like futures for a while, and this model would find them without knowing the
// system. The features are successive values of one series, most recent first.
type Neighbours struct {
	name     string
	features []Feature
	k        int
}

// NewNeighbours returns a model that averages the k examples nearest in the features.
func NewNeighbours(name string, k int, features ...Feature) (Neighbours, error) {
	if k < 1 || len(features) == 0 {
		return Neighbours{}, fmt.Errorf("%s needs at least one neighbour and one feature", name)
	}
	return Neighbours{name, slices.Clone(features), k}, nil
}

// Name implements Model.
func (n Neighbours) Name() string { return n.name }

// Fit implements Model.
func (n Neighbours) Fit(t Training) (Predictor, error) {
	if t.Len() < n.k {
		return nil, fmt.Errorf("%d examples are fewer than %d neighbours", t.Len(), n.k)
	}
	p := neighbourPredictor{model: n, outcomes: make([]float64, t.Len())}
	for i, e := range t.examples {
		point, err := n.point(e.Case)
		if err != nil {
			return nil, err
		}
		p.points = append(p.points, point...)
		p.outcomes[i] = e.outcome
	}
	return p, nil
}

func (n Neighbours) point(c Case) ([]float64, error) {
	out := make([]float64, len(n.features))
	for i, f := range n.features {
		x, err := c.Feature(f)
		if err != nil {
			return nil, err
		}
		out[i] = x
	}
	return out, nil
}

type neighbourPredictor struct {
	model    Neighbours
	points   []float64 // one after another, each as long as the list of features
	outcomes []float64
}

func (p neighbourPredictor) Predict(c Case) (float64, error) {
	at, err := p.model.point(c)
	if err != nil {
		return 0, err
	}
	distances := make([]float64, 0, p.model.k+1) // of the nearest so far, in order
	nearest := make([]float64, 0, p.model.k+1)   // their outcomes
	for i, outcome := range p.outcomes {
		d := squaredDistance(at, p.points[i*len(at):])
		if len(distances) == p.model.k && d >= distances[p.model.k-1] {
			continue
		}
		j, _ := slices.BinarySearch(distances, d)
		distances = slices.Insert(distances, j, d)
		nearest = slices.Insert(nearest, j, outcome)
		distances = distances[:min(len(distances), p.model.k)]
		nearest = nearest[:min(len(nearest), p.model.k)]
	}
	sum := 0.0
	for _, outcome := range nearest {
		sum += outcome
	}
	return sum / float64(len(nearest)), nil
}

func squaredDistance(a, b []float64) float64 {
	sum := 0.0
	for i := range a {
		sum += (a[i] - b[i]) * (a[i] - b[i])
	}
	return sum
}

// TunedNeighbours tunes the number of neighbours and how many of the features to use, over
// the registered settings. It needs four features, most recent first.
func TunedNeighbours(name string, features ...Feature) (Tuned, error) {
	if len(features) != 4 {
		return Tuned{}, fmt.Errorf("%s needs four features, got %d", name, len(features))
	}
	var candidates []Model
	for _, k := range []int{5, 10, 20, 40} {
		for dim := 2; dim <= 4; dim++ {
			c, err := NewNeighbours(name, k, features[:dim]...)
			if err != nil {
				return Tuned{}, err
			}
			candidates = append(candidates, c)
		}
	}
	fallback, err := NewNeighbours(name, 20, features[:3]...)
	if err != nil {
		return Tuned{}, err
	}
	return NewTuned(fallback, candidates...)
}
