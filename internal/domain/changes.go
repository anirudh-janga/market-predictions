package domain

// Changes marks the state of stored data. Two that are equal mean that nothing changed.
type Changes struct {
	Any    int64  // rises with any change
	Inputs string // differs once companies, prices or series have changed, which can alter a forecast
}
