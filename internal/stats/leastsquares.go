package stats

import (
	"fmt"

	"gonum.org/v1/gonum/mat"
)

// LeastSquares returns the weights with which the columns of x come closest to y. It works on
// the normal equations, which is accurate enough for a few columns that are not nearly equal.
func LeastSquares(x [][]float64, y []float64) ([]float64, error) {
	if len(x) == 0 || len(x) != len(y) || len(x) < len(x[0]) {
		return nil, fmt.Errorf("%d rows for %d outcomes are not enough", len(x), len(y))
	}
	n := len(x[0])
	products, target := mat.NewSymDense(n, nil), mat.NewVecDense(n, nil)
	for i, row := range x {
		for a := range n {
			target.SetVec(a, target.AtVec(a)+row[a]*y[i])
			for b := a; b < n; b++ {
				products.SetSym(a, b, products.At(a, b)+row[a]*row[b])
			}
		}
	}
	var factors mat.Cholesky
	if !factors.Factorize(products) {
		return nil, fmt.Errorf("the columns cannot be told apart")
	}
	var weights mat.VecDense
	if err := factors.SolveVecTo(&weights, target); err != nil {
		return nil, fmt.Errorf("the columns cannot be told apart: %w", err)
	}
	return weights.RawVector().Data, nil
}
