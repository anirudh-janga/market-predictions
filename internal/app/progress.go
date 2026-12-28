package app

// Progress is how far one piece of work has come.
type Progress int

// What a progress can be.
const (
	Waiting Progress = iota
	Running
	Done
	Failed
)

// Watch is told how each source is doing while data is refreshed: first that all of them
// wait, then what becomes of each. Several goroutines may call it at once. It may be nil.
type Watch func(source string, p Progress)

func (w Watch) tell(source string, p Progress) {
	if w != nil {
		w(source, p)
	}
}

func (w Watch) ended(source, problem string) {
	if problem != "" {
		w.tell(source, Failed)
		return
	}
	w.tell(source, Done)
}
