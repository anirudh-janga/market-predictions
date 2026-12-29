package tui

import (
	"fmt"
	"slices"
	"strings"
	"sync"

	"charm.land/bubbles/v2/progress"
	"github.com/charmbracelet/x/ansi"

	"github.com/anirudh-janga/market-predictions/internal/app"
)

// phase is a kind of step. Phases run one after another, in this order.
type phase int

const (
	lookUp phase = iota
	download
	calculate
	predict
	phases // how many there are
)

func (p phase) String() string { return [...]string{"Look up", "Download", "Calculate", "Predict"}[p] }

// step is one thing that running work does, such as a download.
type step struct {
	phase phase
	name  string
	state app.Progress
}

// tracker notes the steps of the running work. The work's goroutines write to it while the
// interface reads it.
type tracker struct {
	mu    sync.Mutex
	steps []step
}

func (t *tracker) clear() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.steps = nil
}

// set notes the state of a step, which is added if it is new.
func (t *tracker) set(p phase, name string, state app.Progress) {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := slices.IndexFunc(t.steps, func(s step) bool { return s.phase == p && s.name == name })
	if i < 0 {
		t.steps = append(t.steps, step{p, name, state})
		return
	}
	t.steps[i].state = state
}

func (t *tracker) snapshot() []step {
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.Clone(t.steps)
}

// meter is the steps as they were last seen, with the bars that show them.
type meter struct {
	steps  []step
	filled [phases]float64 // moves towards the share that has ended, a little with each frame
}

func (m meter) count(p phase) (ended, failed, total int, running []string) {
	for _, s := range m.steps {
		if s.phase != p {
			continue
		}
		total++
		switch s.state {
		case app.Running:
			running = append(running, s.name)
		case app.Failed:
			failed++
			ended++
		case app.Done:
			ended++
		}
	}
	return ended, failed, total, running
}

// advance moves the bars by one frame.
func (m meter) advance() meter {
	const speed = 0.5 // of the way that is left
	for p := range phases {
		ended, _, total, _ := m.count(p)
		if total == 0 {
			m.filled[p] = 0
			continue
		}
		m.filled[p] += speed * (float64(ended)/float64(total) - m.filled[p])
	}
	return m
}

// view draws a line for each phase that has steps: a bar, how many have ended, and which run.
func (m meter) view(width int, s styles) string {
	bar := progress.New(progress.WithColors(s.accent.GetForeground()), progress.WithoutPercentage(), progress.WithFillCharacters('█', '░'), progress.WithWidth(min(max(width/4, 5), 30)))
	bar.EmptyColor = s.dot.GetForeground()
	var lines []string
	for p := range phases {
		ended, failed, total, running := m.count(p)
		if total == 0 {
			continue
		}
		filled := m.filled[p]
		if ended == total {
			filled = 1
		}
		text := fmt.Sprintf("%-9s %s %d of %d", p, bar.ViewAs(filled), ended, total)
		if failed > 0 {
			text += fmt.Sprintf(" · %d failed", failed)
		}
		if len(running) > 0 {
			text += " · " + strings.Join(running, ", ")
		}
		lines = append(lines, ansi.Truncate(text, width, "…"))
	}
	return strings.Join(lines, "\n")
}
