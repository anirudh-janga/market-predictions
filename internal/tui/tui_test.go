package tui_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/tui"
)

// service follows two companies, of which only EXM can be analysed.
type service struct {
	companies  []app.Company
	calculated []app.Calculation
	notes      []app.Note
	imported   string
}

func newService() *service {
	return &service{companies: []app.Company{{Ticker: "BAD", Name: "Bad Corp"}, {Ticker: "EXM", Name: "Example Corp"}}}
}

func (s *service) Follow(_ context.Context, ticker, cik string) (app.Company, error) {
	c := app.Company{Ticker: strings.ToUpper(ticker), Name: "New Corp", CIK: cik}
	s.companies = append(s.companies, c)
	return c, nil
}
func (s *service) Companies(context.Context) ([]app.Company, error) { return s.companies, nil }
func (*service) Refresh(context.Context) ([]app.Refreshed, error) {
	return []app.Refreshed{{Dataset: "EXM prices", Added: 7}}, nil
}
func (s *service) ImportPrices(_ context.Context, ticker string, csv io.Reader) (int, error) {
	text, err := io.ReadAll(csv)
	s.imported = ticker + " " + string(text)
	return 9, err
}
func (*service) Compare(_ context.Context, tickers ...string) (app.Comparison, error) {
	var out app.Comparison
	for _, t := range tickers {
		if t != "EXM" {
			out.Failed = append(out.Failed, app.Failure{Ticker: t, Reason: "no prices"})
			continue
		}
		out.Companies = append(out.Companies, app.Analysis{
			Company: app.Company{Ticker: t}, Price: 12.5, Lean: app.Lean{Summary: "neutral: nothing is proven"},
			Outlooks: []app.Outlook{{Years: 5, Low: -0.1, High: 0.2}},
		})
	}
	return out, nil
}
func (*service) Kinds() []app.Kind {
	return []app.Kind{{Name: "returns", Title: "Average return"}, {Name: "chaos", Title: "Chaos and memory"}}
}
func (s *service) CalculateAll(_ context.Context, subject string, kinds ...string) (done []app.Calculation, failed []string) {
	if len(kinds) == 0 {
		return nil, []string{"all of them failed"}
	}
	s.calculated = append(s.calculated, app.Calculation{Kind: kinds[0], Subject: subject, Evidence: "describes the past"})
	return s.calculated, nil
}
func (s *service) Calculations(_ context.Context, subject string) ([]app.Calculation, error) {
	if subject != "EXM" {
		return nil, nil
	}
	return s.calculated, nil
}
func (s *service) Notes(_ context.Context, subject string) ([]app.Note, error) {
	if subject != app.USMarket {
		return nil, nil
	}
	return s.notes, nil
}
func (*service) Evidence() app.Evidence { return app.Evidence{Tested: 48, Summary: "0 of 48 tests"} }
func (*service) Review(context.Context) (app.Review, error) {
	return app.Review{Waiting: 3}, nil
}

// screen drives the interface as a terminal would.
type screen struct {
	t       *testing.T
	service *service
	model   tea.Model
	quit    bool
}

func open(t *testing.T) *screen {
	t.Helper()
	fake := newService()
	s := &screen{t: t, service: fake, model: tui.New(context.Background(), fake, 0)}
	s.finish(s.model.Init())
	s.send(tea.WindowSizeMsg{Width: 100, Height: 30})
	return s
}

func (s *screen) send(msg tea.Msg) {
	var cmd tea.Cmd
	s.model, cmd = s.model.Update(msg)
	if strings.Contains(s.text(), "enter confirm") {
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
		s.finish(msg[0]) // the work; the others are timers
	case tea.QuitMsg:
		s.quit = true
	case spinner.TickMsg:
	default:
		s.send(msg)
	}
}

func (s *screen) press(keys ...string) {
	special := map[string]rune{"enter": tea.KeyEnter, "esc": tea.KeyEscape, "down": tea.KeyDown, "left": tea.KeyLeft, "tab": tea.KeyTab}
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

func (s *screen) shows(wanted ...string) {
	s.t.Helper()
	text := s.text()
	if !strings.HasPrefix(strings.Join(strings.Fields(text), " "), app.Notice) {
		s.t.Errorf("the screen does not begin with the notice:\n%s", text)
	}
	for _, want := range wanted {
		if !strings.Contains(text, want) {
			s.t.Errorf("the screen lacks %q:\n%s", want, text)
		}
	}
}

func TestOpeningTheTreeDownToALeaf(t *testing.T) {
	s := open(t)
	s.shows("Companies · 2", "US market", "Evidence · 0 of 48", "Past forecasts · 3 waiting", "Data")
	s.press("enter")
	s.shows("✗ BAD · Bad Corp", "● EXM · Example Corp", "$12.50 · neutral", "5 years · -10.0% to +20.0% a year")
	s.press("/EXM", "enter", "enter", "down", "enter", "down")
	s.shows("▾ Outlook", "Middle · +0.0%", "↑↓ move")
	s.press("enter") // a leaf: its details get the arrow keys
	s.shows("↑↓ scroll")
	s.press("esc", "left", "left")
	s.shows("▸ Outlook", "↑↓ move")
}

func TestTheReasonForAMissingForecastIsShown(t *testing.T) {
	s := open(t)
	s.press("/bad", "enter")
	s.shows("No forecast", "no prices")
}

func TestFind(t *testing.T) {
	s := open(t)
	s.press("/corp", "enter")
	s.shows("no prices") // the details of BAD
	s.press("n")
	s.shows("bearish") // those of EXM
	s.press("/zebra", "enter")
	s.shows("Nothing found")
}

func TestFollow(t *testing.T) {
	s := open(t)
	s.press("a", "one two three", "enter")
	s.shows("Type a ticker")
	s.press("a", "qed 42") // q is a letter here, not quit
	s.shows("qed 42")
	s.press("enter")
	s.shows("Following New Corp", "Companies · 3")
	if s.quit {
		t.Error("typing q ended the program")
	}
}

func TestUpdate(t *testing.T) {
	s := open(t)
	s.press("u")
	s.shows("Updated", "1 of 1 sources updated")
}

func TestImport(t *testing.T) {
	s := open(t)
	s.press("i")
	s.shows("Choose a company first")
	file := filepath.Join(t.TempDir(), "p.csv")
	if err := os.WriteFile(file, []byte("prices"), 0o600); err != nil {
		t.Fatal(err)
	}
	s.press("/EXM", "enter", "i", file, "enter")
	s.shows("EXM · 9 prices")
	if s.service.imported != "EXM prices" {
		t.Errorf("imported %q", s.service.imported)
	}
	s.press("i", file+"x", "enter")
	s.shows("Problem: ", "no such file")
}

func TestRunACalculation(t *testing.T) {
	s := open(t)
	s.press("r")
	s.shows("Choose a company")
	s.press("/EXM", "enter", "r")
	s.shows("Problem: all of them failed")
	s.press("/average", "enter", "r")
	s.shows("Calculations · 1 of 2")
	s.press("/average", "enter")
	for range 9 { // the US market has the same calculations
		if strings.Contains(s.text(), "Trust · describes the past") {
			return
		}
		s.press("n")
	}
	s.shows("Trust · describes the past")
}

func TestWhatAgentsStoreAppears(t *testing.T) {
	fake := newService()
	s := &screen{t: t, service: fake, model: tui.New(context.Background(), fake, 1)}
	batch, ok := s.model.Init()().(tea.BatchMsg)
	if !ok || len(batch) != 3 {
		t.Fatal("opening does not start a timer")
	}
	s.finish(batch[0])
	fake.notes = []app.Note{{Text: "Rates rose.", Source: "https://example.com"}}
	due, cmd := s.model.Update(batch[2]())
	s.model, _ = due.Update(cmd())
	s.press("/rates", "enter")
	s.shows("Source · https://example.com")
}

func TestOneWorkAtATime(t *testing.T) {
	m := tea.Model(tui.New(context.Background(), newService(), 0)) // still opening
	next, cmd := m.Update(tea.KeyPressMsg{Code: 'u', Text: "u"})
	if cmd != nil || !strings.Contains(next.View().Content, "Wait until") {
		t.Error("a second piece of work started before the first ended")
	}
}

func TestQuit(t *testing.T) {
	s := open(t)
	s.press("q")
	if !s.quit {
		t.Error("q did not end the program")
	}
}

func TestTheScreenIsFilledExactly(t *testing.T) {
	s := open(t)
	s.press("enter", "/bad", "enter")
	for _, size := range []tea.WindowSizeMsg{{Width: 160, Height: 50}, {Width: 80, Height: 24}, {Width: 69, Height: 24}, {Width: 40, Height: 20}} {
		s.send(size)
		lines := strings.Split(s.text(), "\n")
		if len(lines) != size.Height {
			t.Errorf("%dx%d: %d rows\n%s", size.Width, size.Height, len(lines), s.text())
		}
		for _, l := range lines {
			if ansi.StringWidth(l) > size.Width {
				t.Errorf("%dx%d: %q is too wide", size.Width, size.Height, l)
			}
		}
		if flat := strings.Join(strings.Fields(s.text()), " "); !strings.Contains(flat, app.Notice) || !strings.Contains(flat, "q quit") {
			t.Errorf("%dx%d: the notice or the help is cut\n%s", size.Width, size.Height, s.text())
		}
	}
	for _, size := range []tea.WindowSizeMsg{{Width: 1, Height: 1}, {}, {Width: 20, Height: 8}} {
		s.send(size)
		_ = s.model.View() // must not panic
	}
}
