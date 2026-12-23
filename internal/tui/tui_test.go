package tui_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/tui"
)

// service follows two companies, of which only the second can be analysed.
type service struct{ followed *[]app.Company }

func newService() service {
	return service{&[]app.Company{{Ticker: "BAD", Name: "Bad Corp"}, {Ticker: "EXM", Name: "Example Corp"}}}
}

func (s service) Follow(_ context.Context, ticker, cik string) (app.Company, error) {
	c := app.Company{Ticker: ticker, Name: "New Corp", CIK: cik}
	*s.followed = append(*s.followed, c)
	return c, nil
}
func (s service) Companies(context.Context) ([]app.Company, error) { return *s.followed, nil }
func (service) Refresh(context.Context) ([]app.Refreshed, error) {
	return []app.Refreshed{{Dataset: "EXM prices", Added: 7}}, nil
}
func (service) Analyse(_ context.Context, ticker string) (app.Analysis, error) {
	if ticker == "BAD" {
		return app.Analysis{}, errors.New("no prices")
	}
	return app.Analysis{Notice: app.Notice, Company: app.Company{Ticker: ticker, Name: "Example Corp"}}, nil
}
func (service) Compare(context.Context, ...string) (app.Comparison, error) {
	return app.Comparison{Basis: "steadiness"}, nil
}
func (service) Evidence() app.Evidence { return app.Evidence{Summary: "0 of 45 tests"} }
func (service) Review(context.Context) (app.Review, error) {
	return app.Review{Waiting: 3}, nil
}

// screen drives the interface as a terminal would.
type screen struct {
	t     *testing.T
	model tea.Model
	quit  bool
}

func open(t *testing.T) *screen {
	t.Helper()
	s := &screen{t: t, model: tui.New(context.Background(), newService())}
	s.finish(s.model.Init())
	s.send(tea.WindowSizeMsg{Width: 100, Height: 30})
	return s
}

func (s *screen) send(msg tea.Msg) {
	var cmd tea.Cmd
	s.model, cmd = s.model.Update(msg)
	if _, key := msg.(tea.KeyPressMsg); key && strings.Contains(s.text(), "SEC number: ") {
		return // the command only blinks the cursor
	}
	s.finish(cmd)
}

// finish runs a command and all that follow from it, but not the spinner's timer, which
// would never end.
func (s *screen) finish(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		s.finish(msg[0]) // the use case; the second is the spinner
	case tea.QuitMsg:
		s.quit = true
	default:
		s.send(msg)
	}
}

func (s *screen) press(keys ...string) {
	special := map[string]rune{"enter": tea.KeyEnter, "esc": tea.KeyEscape, "down": tea.KeyDown}
	for _, k := range keys {
		if code, ok := special[k]; ok {
			s.send(tea.KeyPressMsg{Code: code})
			continue
		}
		for _, r := range k {
			s.send(tea.KeyPressMsg{Code: r, Text: string(r)})
		}
	}
}

func (s *screen) text() string { return ansi.Strip(s.model.View().Content) }

func (s *screen) shows(want string) {
	s.t.Helper()
	text := s.text()
	if !strings.HasPrefix(text, app.Notice) {
		s.t.Errorf("the screen does not begin with the notice:\n%s", text)
	}
	if !strings.Contains(text, want) {
		s.t.Errorf("the screen lacks %q:\n%s", want, text)
	}
}

func TestPages(t *testing.T) {
	s := open(t)
	s.shows("Example Corp")
	for key, want := range map[string]string{
		"c": "steadiness", "e": "0 of 45 tests", "p": "3 waiting", "u": "EXM prices",
	} {
		s.press(key)
		s.shows(want)
	}
	s.press("esc")
	s.shows("enter analyse")
}

func TestAnalyseTheChosenCompany(t *testing.T) {
	s := open(t)
	s.press("enter")
	s.shows("Problem: no prices")
	s.press("down", "down", "down", "enter")
	s.shows("Example Corp (EXM)")
}

func TestFollow(t *testing.T) {
	s := open(t)
	s.press("a", "enter")
	s.shows("Type a ticker")
	s.press("qed 42") // q is a letter here, not quit
	s.shows("qed 42")
	s.press("enter")
	s.shows("Following New Corp")
	if s.quit {
		t.Error("typing q ended the program")
	}
}

func TestQuit(t *testing.T) {
	s := open(t)
	s.press("q")
	if !s.quit {
		t.Error("q did not end the program")
	}
}

func TestKeysWaitForTheWorkToEnd(t *testing.T) {
	m := tui.New(context.Background(), newService()) // still opening
	next, cmd := m.Update(tea.KeyPressMsg{Code: 'u', Text: "u"})
	if cmd != nil || !strings.Contains(next.View().Content, "Opening") {
		t.Error("a second piece of work started before the first ended")
	}
}

func TestNarrowScreenShowsTheWholeNoticeAndProblem(t *testing.T) {
	s := open(t)
	s.send(tea.WindowSizeMsg{Width: 30, Height: 24})
	s.press("enter")
	text := s.text()
	flat := strings.Join(strings.Fields(text), " ")
	for _, want := range []string{app.Notice, "Problem: no prices", "a add", "q quit"} {
		if !strings.Contains(flat, want) {
			t.Errorf("the screen lacks %q:\n%s", want, text)
		}
	}
	if rows := strings.Count(text, "\n") + 1; rows != 24 {
		t.Errorf("the screen has %d rows, want 24", rows)
	}
}

func TestSmallScreen(t *testing.T) {
	s := open(t)
	for _, size := range []tea.WindowSizeMsg{{Width: 1, Height: 1}, {}, {Width: 20, Height: 8}} {
		s.send(size)
		_ = s.model.View() // must not panic
	}
}
