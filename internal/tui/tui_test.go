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
	"github.com/anirudh-janga/market-predictions/internal/compute"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/tui"
)

// service follows two companies, of which only EXM can be analysed.
type service struct {
	companies  []app.Company
	calculated []app.Calculation
	notes      []app.Note
	opinions   []app.Opinion
	imported   string
	marks      domain.Changes
	kept       []string // what forecasts were kept of
	failure    string
	sources    []app.Refreshed
	status     app.Status
}

func newService() *service {
	return &service{marks: domain.Changes{Any: 1, Inputs: "first"}, companies: []app.Company{{Ticker: "BAD", Name: "Bad Corp"}, {Ticker: "EXM", Name: "Example Corp"}}}
}

func (s *service) Follow(_ context.Context, ticker, cik string) (app.Company, error) {
	c := app.Company{Ticker: strings.ToUpper(ticker), Name: "New Corp", CIK: cik}
	s.companies = append(s.companies, c)
	return c, nil
}
func (s *service) Companies(context.Context) ([]app.Company, error) { return s.companies, nil }
func (*service) Browse() ([]app.Sector, error) {
	return []app.Sector{{Name: "Technology", Groups: []app.Group{
		{Name: "Chips", Companies: []app.Candidate{{Company: app.Company{Ticker: "CHP", Name: "Chip Maker", CIK: "0000000042"}, About: "Makes chips"}}},
		{Name: "Software", Companies: []app.Candidate{{Company: app.Company{Ticker: "SFT", Name: "Soft Maker", CIK: "0000000043"}, About: "Writes software"}}},
	}}}, nil
}
func (s *service) Refresh(context.Context) ([]app.Refreshed, error) {
	return s.sources, nil
}
func (s *service) ImportPrices(_ context.Context, ticker string, csv io.Reader) (int, error) {
	text, err := io.ReadAll(csv)
	s.imported = ticker + " " + string(text)
	return 9, err
}
func (s *service) Changes(context.Context) (domain.Changes, error) { return s.marks, nil }
func (s *service) Compare(ctx context.Context, tickers ...string) (app.Comparison, error) {
	s.kept = append(s.kept, strings.Join(tickers, " "))
	return s.Preview(ctx, tickers...)
}
func (s *service) Preview(_ context.Context, tickers ...string) (app.Comparison, error) {
	var out app.Comparison
	if len(tickers) == 0 {
		for _, c := range s.companies {
			tickers = append(tickers, c.Ticker)
		}
	}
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
		return nil, []string{"all of them failed" + s.failure}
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
func (s *service) Opinions(_ context.Context, ticker string) ([]app.Opinion, error) {
	if ticker != "EXM" {
		return nil, nil
	}
	return s.opinions, nil
}
func (*service) Evidence() app.Evidence { return app.Evidence{Tested: 48, Summary: "0 of 48 tests"} }
func (*service) Review(context.Context) (app.Review, error) {
	return app.Review{Waiting: 3}, nil
}

func (s *service) Status(context.Context) (app.Status, error) { return s.status, nil }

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
	if _, key := msg.(tea.KeyPressMsg); key && strings.Contains(s.text(), "enter confirm") {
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
	s.shows("▾ Outlook", "↑↓ move")
	s.press("enter") // a leaf: its details show
	s.shows("↑↓ scroll", "Middle · +0.0%")
	s.press("esc", "left", "left")
	s.shows("▸ Outlook", "↑↓ move")
}

func TestTheReasonForAMissingForecastIsShown(t *testing.T) {
	s := open(t)
	s.press("/bad", "enter", "d")
	s.shows("No forecast", "no prices")
}

func TestDetailsReplaceTheTree(t *testing.T) {
	const inTree, inDetails = "US market", "u updates all data"
	s := open(t)
	s.press("/bad", "enter")
	s.shows(inTree, "d details")
	if strings.Contains(s.text(), inDetails) {
		t.Errorf("the details show before d is pressed:\n%s", s.text())
	}
	for _, back := range []string{"d", "esc"} {
		s.press("d")
		s.shows(inDetails, "d back")
		if strings.Contains(s.text(), inTree) {
			t.Errorf("the tree shows beside the details:\n%s", s.text())
		}
		s.press(back)
		s.shows(inTree, "d details")
	}
}

func TestFind(t *testing.T) {
	s := open(t)
	s.press("/corp", "enter", "d")
	s.shows("no prices") // the details of BAD
	s.press("n", "d")
	s.shows("bearish") // those of EXM
	s.press("/zebra", "enter")
	s.shows("Nothing found")
}

func TestFollow(t *testing.T) {
	s := open(t)
	s.press("a", "one two three", "enter")
	s.shows("Type a ticker", "one two three") // to be corrected
	s.press("esc", "a", "qed 42")             // q is a letter here, not quit
	s.shows("qed 42")
	s.press("enter")
	s.shows("Following New Corp", "Companies · 3")
	if s.quit {
		t.Error("typing q ended the program")
	}
}

func TestFollowFromTheListToChooseFrom(t *testing.T) {
	s := open(t)
	s.press("down", "enter", "down", "enter")
	s.shows("▾ Browse companies", "▾ Technology · 0 of 2 followed", "▸ Chips · 0 of 1 followed")
	s.press("a") // no company is selected
	s.shows("Ticker and SEC number")
	s.press("esc", "down", "enter", "down")
	s.shows("○ CHP · Chip Maker")
	s.press("d")
	s.shows("Makes chips", "Press a to follow")
	s.press("d", "a")
	s.shows("Following New Corp", "Companies · 3", "● CHP · Chip Maker", "Technology · 1 of 2 followed")
	s.press("d")
	s.shows("You follow this company")
	s.press("d")
	if got := s.service.companies[2]; got.Ticker != "CHP" || got.CIK != "0000000042" {
		t.Errorf("followed %+v", got)
	}
	s.press("a")
	s.shows("You already follow Chip Maker")
	if n := len(s.service.companies); n != 3 {
		t.Errorf("%d companies are followed, want 3", n)
	}
}

func TestUpdateKeepsForecastsOnlyFromNewData(t *testing.T) {
	s := open(t)
	s.service.sources = []app.Refreshed{
		{Dataset: "Shiller", Added: 1}, {Dataset: "BAD accounts", Ticker: "BAD"}, {Dataset: "EXM accounts", Ticker: "EXM"},
		{Dataset: "BAD prices", Ticker: "BAD", Error: "no answer"}, {Dataset: "EXM prices", Ticker: "EXM"},
	}
	s.press("u")
	s.shows("Updated · see Data")
	if len(s.service.kept) != 1 || s.service.kept[0] != "EXM" {
		t.Errorf("forecasts were kept of %q, want EXM only, and not on opening", s.service.kept)
	}
}

func TestChangesDuringOtherWorkAreAnalysed(t *testing.T) {
	s := open(t)
	s.service.companies = []app.Company{{Ticker: "EXM", Name: "Late Corp"}}
	s.service.marks.Inputs = "more" // by an agent, while the user's calculation runs
	s.press("/average", "enter", "r", "/late", "enter", "d")
	s.shows("bearish")
	if len(s.service.kept) != 0 {
		t.Errorf("forecasts were kept of %q", s.service.kept)
	}
}

func TestTheEndOfALongAnswerShows(t *testing.T) {
	s := open(t)
	s.send(tea.WindowSizeMsg{Width: 60, Height: 20})
	s.press("/EXM", "enter", "i", "~/"+strings.Repeat("folder/", 12)+"p.csv")
	s.shows("p.csv")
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

func TestRunAllCompanies(t *testing.T) {
	s := open(t)
	s.press("r") // on the list of companies, which is selected first
	if len(s.service.kept) != 1 || s.service.kept[0] != "BAD EXM" {
		t.Errorf("forecasts were kept of %q, want both companies", s.service.kept)
	}
	s.press("d")
	s.shows("BAD · no forecast", "no prices", "EXM · $12.50", "chance of a gain")
}

func TestRunACalculation(t *testing.T) {
	s := open(t)
	s.press("/evidence", "enter", "r")
	s.shows("Choose a company")
	s.press("/EXM", "enter", "r")
	s.shows("Problem: all of them failed")
	s.press("/average", "enter", "r")
	s.shows("Calculations · 1 of 2")
	s.press("/average", "enter", "d")
	for range 9 { // the US market has the same calculations
		if strings.Contains(s.text(), "Trust · describes the past") {
			return
		}
		s.press("n", "d")
	}
	s.shows("Trust · describes the past")
}

// watching returns an open screen and a function that lets the time to look pass.
func watching(t *testing.T) (s *screen, look func()) {
	t.Helper()
	fake := newService()
	s = &screen{t: t, service: fake, model: tui.New(context.Background(), fake, 1)}
	batch, ok := s.model.Init()().(tea.BatchMsg)
	if !ok || len(batch) != 3 {
		t.Fatal("opening does not start a timer")
	}
	s.finish(batch[0])
	tick := batch[2]() // the timer runs once, but its message can be sent again
	return s, func() {
		due, cmd := s.model.Update(tick)
		s.model, _ = due.Update(cmd())
	}
}

func TestWhatAgentsStoreAppears(t *testing.T) {
	s, look := watching(t)
	s.service.notes = []app.Note{{Text: "Rates rose.", Source: "https://example.com"}}
	s.service.marks.Any++
	look()
	s.press("/rates", "enter", "d")
	s.shows("Source · https://example.com")

	s.service.opinions = []app.Opinion{{Lean: "bearish", Author: "claude-code", Made: "2026-06-30", Text: "Debt is rising."}}
	s.service.marks.Any++
	look()
	s.press("/bearish", "enter", "d")
	s.shows("Debt is rising.", "Untested. No forecast uses it.")

	s.service.companies = []app.Company{{Ticker: "EXM", Name: "Late Corp"}}
	s.service.marks = domain.Changes{Any: 3, Inputs: "more"}
	look()
	s.press("/late", "enter", "d")
	s.shows("bearish") // it was analysed
	if len(s.service.kept) != 0 {
		t.Error("looking kept a forecast")
	}
}

func TestTheLastUpdateShowsAfterARestart(t *testing.T) {
	s := &screen{t: t, service: newService()}
	s.service.status = app.Status{Data: app.Freshness{Sources: 5, Failed: 1}}
	s.model = tui.New(context.Background(), s.service, 0)
	s.finish(s.model.Init())
	s.shows("✗ Data", "4 of 5 sources updated")
}

func TestTheStatusIsCurrentWithoutNewData(t *testing.T) {
	s, look := watching(t)
	s.shows("○ data not updated yet · ○ worker starts when needed")
	s.service.status = app.Status{Data: app.Freshness{Sources: 2, Known: true, Days: 3}, Worker: compute.Busy}
	look()
	s.shows("● data up to 3 days old · ◐ worker busy")
}

func TestAnOldLookDoesNotUndoNewerWork(t *testing.T) {
	fake := newService()
	s := &screen{t: t, service: fake, model: tui.New(context.Background(), fake, 1)}
	batch, ok := s.model.Init()().(tea.BatchMsg)
	if !ok {
		t.Fatal("no batch")
	}
	s.finish(batch[0])
	fake.marks.Any++
	due, cmd := s.model.Update(batch[2]())
	s.model = due
	old := cmd() // read before the company is followed, shown after
	s.press("a", "qed 42", "enter")
	s.model, _ = s.model.Update(old)
	s.shows("Companies · 3")
}

func TestOneWorkAtATime(t *testing.T) {
	fake := newService()
	s := &screen{t: t, service: fake, model: tui.New(context.Background(), fake, 0)} // still opening
	s.press("u")
	s.shows("Wait until")
	s.press("a", "qed 42", "enter")
	s.shows("Wait until", "qed 42") // the answer is not lost
	s.finish(s.model.Init())
	s.press("enter")
	s.shows("Following New Corp")
	if strings.Contains(s.text(), "Wait until") {
		t.Error("it still says to wait after the work ended")
	}
}

func TestALongProblem(t *testing.T) {
	s := open(t)
	s.service.failure = strings.Repeat("\ntraceback", 60) + "\nthe cause"
	s.press("/EXM", "enter", "r")
	s.shows("in full under Problem", "▸ ● EXM", "q quit")
	s.press("/problem", "enter", "enter")
	for range 60 {
		s.press("down")
	}
	s.shows("the cause")
	if len(s.service.kept) != 1 || s.service.kept[0] != "EXM" {
		t.Errorf("running a company kept forecasts of %q, want EXM", s.service.kept)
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
	fills(s)
	s.press("d")
	fills(s)
}

func fills(s *screen) {
	t := s.t
	t.Helper()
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
