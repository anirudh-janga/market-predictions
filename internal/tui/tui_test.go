package tui_test

import (
	"context"
	"errors"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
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
	research   func(ctx context.Context, watch func(string)) error // what an agent does
	midway     func()                                              // runs in the middle of an update
	refreshed  []string                                            // the companies that were updated alone
	down       string                                              // the ticker whose prices cannot be downloaded
	status     app.Status
	token      string // that prices need; without it they cannot be downloaded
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
func (s *service) Unfollow(_ context.Context, ticker string) error {
	s.companies = slices.DeleteFunc(slices.Clone(s.companies), func(c app.Company) bool { return c.Ticker == ticker })
	return nil
}
func (s *service) RefreshCompany(_ context.Context, ticker string, watch app.Watch) ([]app.Refreshed, error) {
	s.refreshed = append(s.refreshed, ticker)
	watch(ticker+" accounts", app.Failed)
	watch(ticker+" prices", app.Running)
	watch("Shiller", app.Waiting)
	if s.midway != nil {
		s.midway()
	}
	prices := app.Refreshed{Dataset: ticker + " prices", Ticker: ticker}
	if ticker == s.down {
		prices.Error = "no answer"
	}
	return []app.Refreshed{{Dataset: ticker + " accounts", Ticker: ticker}, prices}, nil
}
func (s *service) SetPriceToken(_ context.Context, token string) error {
	if token != "good" {
		return errors.New("invalid token")
	}
	s.token, s.status.Needs = token, ""
	return nil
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
			Company: app.Company{Ticker: t}, Price: 12.5, Direction: "No model can tell",
			Outlooks: []app.Outlook{{Horizon: "3 months", Gains: 0.55}},
		})
	}
	return out, nil
}
func (*service) Kinds() []app.Kind {
	return []app.Kind{{Name: "returns", Title: "Average return"}, {Name: "simulation", Title: "Simulated paths"}}
}
func (s *service) CalculateAll(_ context.Context, subject string, _ ...string) (done []app.Calculation, failed []string) {
	if s.failure != "" {
		return nil, []string{s.failure}
	}
	s.calculated = []app.Calculation{{Kind: "returns", Subject: subject, Evidence: "describes the past"}}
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

func (s *service) Research(ctx context.Context, _ string, watch func(string)) error {
	return s.research(ctx, watch)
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
	s := &screen{t: t, service: fake, model: tui.New(context.Background(), fake, fake, tui.Every{})}
	s.finish(s.model.Init())
	s.send(tea.WindowSizeMsg{Width: 100, Height: 30})
	return s
}

func (s *screen) send(msg tea.Msg) {
	var cmd tea.Cmd
	s.model, cmd = s.model.Update(msg)
	_, key := msg.(tea.KeyPressMsg)
	_, paste := msg.(tea.PasteMsg)
	if (key || paste) && strings.Contains(s.text(), "enter confirm") {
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
	special := map[string]rune{"enter": tea.KeyEnter, "esc": tea.KeyEscape, "down": tea.KeyDown, "left": tea.KeyLeft, "up": tea.KeyUp, "tab": tea.KeyTab}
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

var underlined = regexp.MustCompile(`\x1b\[[0-9;]*;4m([^\x1b]*)`)

// on checks which tab is marked as the current one.
func (s *screen) on(tab string) {
	s.t.Helper()
	var got string // the letters are styled one by one
	for _, part := range underlined.FindAllStringSubmatch(s.model.View().Content, -1) {
		got += part[1]
	}
	if got != tab {
		s.t.Errorf("the marked tab is %q, want %q", got, tab)
	}
}

// unboxed returns the words on the screen without the box around the notice.
func (s *screen) unboxed() string {
	return strings.Join(strings.Fields(strings.NewReplacer("╭", "", "─", "", "╮", "", "│", "", "╰", "", "╯", "").Replace(s.text())), " ")
}

func (s *screen) shows(wanted ...string) {
	s.t.Helper()
	text := s.text()
	if !strings.HasPrefix(s.unboxed(), app.Notice) {
		s.t.Errorf("the screen does not begin with the notice:\n%s", text)
	}
	for _, want := range wanted {
		if !strings.Contains(text, want) {
			s.t.Errorf("the screen lacks %q:\n%s", want, text)
		}
	}
}

func TestOpeningShowsTheStocksWithTheirPredictions(t *testing.T) {
	s := open(t)
	s.shows("market · ○ data not updated yet", "1 My stocks 2 · 2 Catalog · 3 Past forecasts · 4 Evidence · 5 Data", "✗ BAD · Bad Corp", "no prediction · enter shows why", "● EXM · Example Corp", "$12.50",
		"neutral · no agent has looked yet")
}

func TestAStockOpensInPlace(t *testing.T) {
	const inside = "Fair value"
	s := open(t)
	s.press("/EXM", "enter", "esc", "enter")
	s.shows("✗ BAD · Bad Corp", "▾ ● EXM · Example Corp", "55% chance of a gain", "No model can tell", inside)
	s.press("down", "down", "down", "down") // the keys for the stock also work on what is inside it
	s.shows("r analyse", "x remove")
	s.press("r")
	if !slices.Equal(s.service.refreshed, []string{"EXM"}) {
		t.Errorf("updated %q, want EXM", s.service.refreshed)
	}
	s.press("esc", "esc") // to the stock, and close it
	if strings.Contains(s.text(), inside) {
		t.Errorf("the stock stays open:\n%s", s.text())
	}
	s.press("/bad", "enter", "esc", "enter")
	s.shows("no prices", "i imports prices from a file")
}

func TestColoursFollowTheBackground(t *testing.T) {
	s := open(t)
	dark, words := s.model.View().Content, s.text()
	s.send(tea.BackgroundColorMsg{Color: color.White})
	if s.model.View().Content == dark {
		t.Error("a light terminal gets the colours for a dark one")
	}
	if s.text() != words {
		t.Error("the colours change the text")
	}
}

func TestTabs(t *testing.T) {
	s := open(t)
	s.press("down", "tab")
	s.on("2 Catalog")
	s.shows("▸ Chips")
	s.press("3")
	s.on("3 Past forecasts")
	s.shows("No forecasts yet")
	s.press("enter", "down", "left") // nothing to open or select
	s.on("3 Past forecasts")
	s.shows("No forecasts yet")
	s.press("4")
	s.on("4 Evidence")
	s.shows("US market", "Summary · 0 of 48")
	s.press("enter")
	s.shows("Nothing calculated yet")
	s.press("tab")
	s.on("5 Data")
	s.press("tab")
	s.on("1 My stocks")
	s.shows("1 My stocks 2")
	s.send(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	s.on("5 Data")
	s.press("1", "enter")
	s.shows("EXM · Example Corp", "Fair value") // still selected
}

func TestFilter(t *testing.T) {
	s := open(t)
	s.press("/exm")
	s.shows("Filter: exm", "EXM · Example Corp") // while typing
	if strings.Contains(s.text(), "BAD · Bad Corp") {
		t.Errorf("the filter leaves others:\n%s", s.text())
	}
	s.press("enter", "enter")
	s.shows("filter: exm · esc clears", "No model can tell") // what is inside a match can be read
	s.press("2")
	s.shows("Chips", "Software") // each tab has its own filter
	s.press("/chip maker", "enter")
	s.shows("▾ Chips", "CHP · Chip Maker", "enter add and analyse") // selected at once
	s.press("1")
	s.shows("filter: exm")
	s.press("esc")
	s.shows("BAD · Bad Corp", "No model can tell")
	s.press("/zebra")
	s.shows("Nothing here matches the filter")
	s.press("esc", "/ ", "enter")
	s.shows("BAD · Bad Corp")
	if strings.Contains(s.text(), "filter:") {
		t.Errorf("a blank is a filter:\n%s", s.text())
	}
}

func TestAddingUnderAFilter(t *testing.T) {
	s := open(t)
	s.press("/exm", "enter", "2", "/chp", "enter", "enter", "enter") // add it, then go to it
	s.on("1 My stocks")
	s.shows("CHP · New Corp", "EXM · Example Corp")
	if strings.Contains(s.text(), "filter:") {
		t.Errorf("a filter still hides stocks:\n%s", s.text())
	}
}

func TestAddingByTicker(t *testing.T) {
	s := open(t)
	s.press("a", "one two three", "enter")
	s.shows("Type a ticker", "one two three") // to be corrected
	s.press("esc", "a", "qed 42")             // q is a letter here, not quit
	s.shows("qed 42")
	s.press("enter")
	s.shows("QED · updated", "My stocks 3")
	if s.quit {
		t.Error("typing q ended the program")
	}
	s.press("a", "chp", "enter")
	if got := s.service.companies[3]; got.CIK != "0000000042" {
		t.Errorf("added %+v without the number that the catalog has", got)
	}
}

func TestAddingFromTheCatalogAnalyses(t *testing.T) {
	s := open(t)
	s.service.companies = nil
	s.model = tui.New(context.Background(), s.service, s.service, tui.Every{})
	s.finish(s.model.Init())
	s.on("2 Catalog")
	s.shows("▸ Chips · 0 of 1 added") // first, as there is no stock
	s.press("1")
	s.shows("No stocks yet")
	s.press("2")
	s.press("enter", "down")
	s.shows("○ CHP · Chip Maker · Makes chips", "enter add and analyse")
	s.press("r")
	s.shows("Press enter to add Chip Maker")
	s.press("enter")
	s.shows("CHP · updated", "My stocks 1", "● CHP · Chip Maker", "Chips · 1 of 1 added")
	if got := s.service.companies[0]; got.Ticker != "CHP" || got.CIK != "0000000042" {
		t.Errorf("added %+v", got)
	}
	if !slices.Equal(s.service.refreshed, []string{"CHP"}) || !slices.Equal(s.service.kept, []string{"CHP"}) {
		t.Errorf("updated %q and kept forecasts of %q, want CHP", s.service.refreshed, s.service.kept)
	}
	s.press("enter")
	s.on("1 My stocks")
	s.shows("1 My stocks 1", "▾ ✗ CHP · New Corp", "no prices") // open
	if n := len(s.service.companies); n != 1 {
		t.Errorf("%d companies are followed, want 1", n)
	}
}

func TestAStockFollowedByAnAgentIsAnalysed(t *testing.T) {
	s, look := watching(t)
	s.service.companies = append(s.service.companies, app.Company{Ticker: "NEW", Name: "New Corp"})
	s.service.status = app.Status{Sources: []app.Source{{Refreshed: app.Refreshed{Dataset: "NEW prices", Ticker: "NEW"}}}, Due: []string{"NEW"}}
	s.service.marks = domain.Changes{Any: 2, Inputs: "more"}
	look()
	look() // it stays due, as if it could not be downloaded, but once is enough
	if !slices.Equal(s.service.refreshed, []string{"NEW"}) || !slices.Equal(s.service.kept, []string{"NEW"}) {
		t.Errorf("updated %q and kept forecasts of %q, want NEW once", s.service.refreshed, s.service.kept)
	}
}

func TestWhatIsDueIsUpdatedWithoutAKeyPress(t *testing.T) {
	fake := newService()
	fake.status.Due = []string{"EXM"}
	s := &screen{t: t, service: fake, model: tui.New(context.Background(), fake, fake, tui.Every{Look: 1, Retry: 1})}
	batch, ok := s.model.Init()().(tea.BatchMsg)
	if !ok {
		t.Fatal("no batch")
	}
	s.finish(batch[0])
	if !slices.Equal(fake.refreshed, []string{"EXM"}) || !slices.Equal(fake.kept, []string{"EXM"}) {
		t.Errorf("updated %q and kept forecasts of %q, want EXM, which is due", fake.refreshed, fake.kept)
	}
	if len(fake.calculated) != 1 || fake.calculated[0].Subject != app.USMarket {
		t.Errorf("last calculated %+v, want the US market", fake.calculated)
	}
	s.press("/exm", "enter", "esc", "r")
	if n := len(fake.refreshed); n != 2 {
		t.Errorf("updated %d times, want once more, as asked", n)
	}
	var retry tea.Cmd
	s.model, retry = s.model.Update(batch[3]())
	follow, ok := retry().(tea.BatchMsg)
	if !ok || len(follow) != 2 {
		t.Fatal("nothing is tried again")
	}
	s.finish(follow[1])
	if n := len(fake.refreshed); n != 3 {
		t.Errorf("updated %d times, want another try for what is still due", n)
	}
}

func TestWhatTheUserAsksForGoesFirst(t *testing.T) {
	s := &screen{t: t, service: newService()}
	s.service.status.Due = []string{"BAD", "EXM"}
	s.service.midway = func() {
		s.service.midway = nil
		s.press("a", "chp", "enter")
	}
	s.model = tui.New(context.Background(), s.service, s.service, tui.Every{})
	s.finish(s.model.Init())
	if want := []string{"BAD", "CHP", "EXM"}; !slices.Equal(s.service.refreshed, want) {
		t.Errorf("updated %q, want %q", s.service.refreshed, want)
	}
}

func TestRemoving(t *testing.T) {
	s := open(t)
	s.press("2", "x")
	s.shows("Choose one of your stocks")
	s.press("r")
	s.shows("press R for all")
	s.press("1", "/bad", "enter", "esc", "enter", "down", "x") // from inside it
	s.on("1 My stocks")
	s.shows("1 My stocks 1", "Removed BAD", "● EXM")
	if len(s.service.companies) != 1 || s.service.companies[0].Ticker != "EXM" {
		t.Errorf("left with %v", s.service.companies)
	}
}

func TestUpdateKeepsForecastsOnlyFromNewData(t *testing.T) {
	s := open(t)
	s.service.down = "BAD"
	s.service.midway = func() {
		s.service.midway = nil
		s.model, _ = s.model.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
		s.shows("Analysing BAD · 2 waiting")
		s.press("R") // changes nothing
		s.shows("Analysing BAD · 2 waiting")
	}
	s.press("R")
	s.shows("US market · calculated")
	if !slices.Equal(s.service.refreshed, []string{"BAD", "EXM"}) {
		t.Errorf("updated %q, want each stock once", s.service.refreshed)
	}
	if len(s.service.kept) != 1 || s.service.kept[0] != "EXM" {
		t.Errorf("forecasts were kept of %q, want EXM only, and not on opening", s.service.kept)
	}
}

func TestChangesDuringOtherWorkAreAnalysed(t *testing.T) {
	s := open(t)
	s.service.companies = []app.Company{{Ticker: "EXM", Name: "Late Corp"}}
	s.service.marks.Inputs = "more" // by an agent, while the user's work runs
	s.press("/bad", "enter", "esc", "x", "/late", "enter", "esc", "enter")
	s.shows("No model can tell")
	if len(s.service.kept) != 0 {
		t.Errorf("forecasts were kept of %q", s.service.kept)
	}
}

func TestTheEndOfALongAnswerShows(t *testing.T) {
	s := open(t)
	s.send(tea.WindowSizeMsg{Width: 60, Height: 20})
	s.press("/EXM", "enter", "esc", "i", "~/"+strings.Repeat("folder/", 12)+"p.csv")
	s.shows("p.csv")
}

func TestImport(t *testing.T) {
	s := open(t)
	s.press("2", "i")
	s.shows("Choose one of your stocks first")
	file := filepath.Join(t.TempDir(), "p.csv")
	if err := os.WriteFile(file, []byte("prices"), 0o600); err != nil {
		t.Fatal(err)
	}
	s.press("1", "/EXM", "enter", "esc", "i", file, "enter")
	s.shows("EXM · 9 prices")
	if s.service.imported != "EXM prices" {
		t.Errorf("imported %q", s.service.imported)
	}
	s.press("i", file+"x", "enter")
	s.shows("Problem: ", "no such file")
}

func TestATokenForPricesIsAskedForOnce(t *testing.T) {
	s := open(t)
	s.service.status = app.Status{Needs: "Get a token at example.com.", Due: []string{"EXM"}}
	s.press("r")
	s.shows("prices need a token, press t")
	s.press("/EXM", "enter", "esc", "enter")
	s.shows("To do once", "example.com")
	s.service.refreshed = nil

	s.press("t")
	s.send(tea.PasteMsg{Content: "wrong"})
	s.shows("Get a token at example.com.", "*****")
	if strings.Contains(s.text(), "wrong") {
		t.Errorf("the token shows:\n%s", s.text())
	}
	s.press("enter")
	s.shows("invalid token", "prices need a token")
	if len(s.service.refreshed) != 0 {
		t.Errorf("updated %v without a token", s.service.refreshed)
	}

	s.press("t")
	s.send(tea.PasteMsg{Content: "good"})
	s.press("enter")
	if !slices.Contains(s.service.refreshed, "EXM") {
		t.Errorf("EXM was not updated with the new token, only %v", s.service.refreshed)
	}
	if text := s.text(); strings.Contains(text, "need a token") || strings.Contains(text, "To do once") {
		t.Errorf("still asks for a token:\n%s", text)
	}
}

func TestAnalysingAStockAgain(t *testing.T) {
	s := open(t)
	s.press("/EXM", "enter", "esc", "enter", "r", "/calculations", "enter", "esc", "enter", "down", "enter")
	s.shows("Average return", "trust · describes the past")
	if !slices.Equal(s.service.refreshed, []string{"EXM"}) || !slices.Equal(s.service.kept, []string{"EXM"}) {
		t.Errorf("updated %q and kept forecasts of %q, want EXM", s.service.refreshed, s.service.kept)
	}
}

// watching returns an open screen and a function that lets the time to look pass.
func watching(t *testing.T) (s *screen, look func()) {
	t.Helper()
	fake := newService()
	s = &screen{t: t, service: fake, model: tui.New(context.Background(), fake, fake, tui.Every{Look: 1, Retry: 1})}
	batch, ok := s.model.Init()().(tea.BatchMsg)
	if !ok || len(batch) != 5 {
		t.Fatal("opening does not start a timer")
	}
	s.finish(batch[0])
	tick := batch[2]() // the timer runs once, but its message can be sent again
	return s, func() {
		due, cmd := s.model.Update(tick)
		s.model, cmd = due.Update(cmd())
		if follow, ok := cmd().(tea.BatchMsg); ok {
			s.finish(follow[1]) // the first is the timer
		}
	}
}

func TestWhatAgentsStoreAppears(t *testing.T) {
	s, look := watching(t)
	s.service.notes = []app.Note{{Text: "Rates rose.", Source: "https://example.com"}}
	s.service.marks.Any++
	look()
	s.shows("New from an agent · note on the US market")
	s.press("4", "/us market", "enter", "esc", "enter", "down", "enter", "down", "enter")
	s.shows("Rates rose.", "source · https://example.com")

	s.service.opinions = []app.Opinion{{Lean: "bearish", Author: "claude-code", Made: "2026-06-30", Text: "Debt is rising.", Current: true}}
	s.service.marks.Any++
	look()
	s.shows("New from an agent · bearish opinion on EXM")
	s.press("1")
	s.shows("bearish · an agent's view of 2026-06-30, untested")

	s.service.companies = []app.Company{{Ticker: "EXM", Name: "Late Corp"}}
	s.service.marks = domain.Changes{Any: 3, Inputs: "more"}
	look()
	s.press("/late", "enter", "esc", "enter")
	s.shows("No model can tell") // it was analysed
	if len(s.service.kept) != 0 {
		t.Error("looking kept a forecast")
	}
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
	s := &screen{t: t, service: fake, model: tui.New(context.Background(), fake, fake, tui.Every{Look: 1, Retry: 1})}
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
	s.shows("My stocks 3")
}

func TestWorkWaitsItsTurn(t *testing.T) {
	fake := newService()
	s := &screen{t: t, service: fake, model: tui.New(context.Background(), fake, fake, tui.Every{})} // still opening
	s.press("a", "qed 42", "enter", "a", "chp", "enter", "a", "qed 42", "enter")
	s.shows("Opening", "2 waiting", "Already asked for")
	if len(fake.companies) != 2 {
		t.Error("work ran before what came first had finished")
	}
	s.finish(s.model.Init())
	s.shows("My stocks 4", "CHP · updated")
	if strings.Contains(s.text(), "waiting") || !slices.Equal(fake.refreshed, []string{"QED", "CHP"}) {
		t.Errorf("updated %q, want QED and then CHP\n%s", fake.refreshed, s.text())
	}
}

func TestWhyACalculationIsMissing(t *testing.T) {
	s := open(t)
	s.service.failure = strings.Repeat("traceback\n", 60) + "the cause"
	s.press("/EXM", "enter", "esc", "enter", "r", "/calculations", "enter", "esc", "enter", "/not possible", "enter", "esc", "enter")
	for range 200 {
		s.press("down")
	}
	s.shows("the cause")
}

func TestALongProblem(t *testing.T) {
	s := open(t)
	s.press("/EXM", "enter", "esc", "i", strings.Repeat("folder/", 60)+"p.csv", "enter")
	s.shows("in full under Problem in the Data tab", "● EXM", "q quit")
	s.press("5", "/problem", "enter", "esc", "enter")
	s.shows("no such file")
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
	s.press("/bad", "enter", "esc")
	fills(s)
	s.press("enter")
	fills(s)
}

func TestEveryKeyIsListed(t *testing.T) {
	s := open(t)
	s.press("?")
	s.shows("tab   next tab", "i import prices", "t token for prices", "R analyse all", "? fewer keys")
	fills(s)
	s.send(tea.WindowSizeMsg{Width: 100, Height: 30})
	s.press("?")
	if strings.Contains(s.text(), "token for prices") {
		t.Errorf("all keys stay:\n%s", s.text())
	}
	s.shows("? keys")
}

func TestTheNoticeFolds(t *testing.T) {
	s := open(t)
	s.shows("╭──", "n folds")
	s.press("n")
	first, _, _ := strings.Cut(s.text(), "\n")
	if !strings.HasPrefix(first, "▸ Not financial advice · n unfolds") || strings.Contains(s.text(), "╭") {
		t.Errorf("the folded notice shows\n%s", s.text())
	}
	s.press("n")
	s.shows("╭──")
	s.press("a", "n") // a letter here
	s.shows("╭──")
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
		if flat := s.unboxed(); !strings.Contains(flat, app.Notice) || !strings.Contains(flat, "q quit") {
			t.Errorf("%dx%d: the notice or the help is cut\n%s", size.Width, size.Height, s.text())
		}
	}
	for _, size := range []tea.WindowSizeMsg{{Width: 1, Height: 1}, {}, {Width: 20, Height: 8}} {
		s.send(size)
		_ = s.model.View() // must not panic
	}
}

func TestProgressShowsWhileWorkRuns(t *testing.T) {
	s := open(t)
	var seen string
	s.service.midway = func() {
		s.model, _ = s.model.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
		seen = s.text()
		fills(s)
		s.model, _ = s.model.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
		s.press("5")
		s.shows("✗ NEW accounts", "failed just now", "◐ NEW prices", "downloading", "○ Shiller", "waiting")
	}
	s.service.status = app.Status{Sources: []app.Source{
		{Refreshed: app.Refreshed{Dataset: "Shiller"}, Tried: "2026-06-30"},
		{Refreshed: app.Refreshed{Dataset: "NEW accounts"}}, {Refreshed: app.Refreshed{Dataset: "NEW prices"}},
	}}
	s = &screen{t: t, service: s.service, model: tui.New(context.Background(), s.service, s.service, tui.Every{})}
	s.finish(s.model.Init())
	s.send(tea.WindowSizeMsg{Width: 100, Height: 30})
	s.press("a", "new 7", "enter")
	for _, want := range []string{"Adding and analysing NEW", "Look up   ", " 1 of 1", "Download  ", " 1 of 3 · 1 failed · NEW prices", "Calculate ", " 0 of 2"} {
		if !strings.Contains(seen, want) {
			t.Errorf("midway the screen lacks %q:\n%s", want, seen)
		}
	}
	if text := s.text(); strings.Contains(text, "Download") {
		t.Errorf("the bars stay after the work has ended:\n%s", text)
	}
}

// begin starts an agent on EXM that reads until it is stopped or the test lets it end. It
// returns a function that waits for the next thing the agent does and shows it.
func begin(t *testing.T, end <-chan error) (s *screen, follow func()) {
	t.Helper()
	s = open(t)
	s.service.research = func(ctx context.Context, watch func(string)) error {
		watch("reading a web page")
		select {
		case err := <-end:
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	s.press("/exm", "enter", "esc")
	next, cmd := s.model.Update(tea.KeyPressMsg{Code: 'g', Text: "g"})
	s.model = next
	batch, ok := cmd().(tea.BatchMsg)
	if !ok {
		t.Fatal("g starts nothing")
	}
	cmd = batch[0]
	return s, func() { s.model, cmd = s.model.Update(cmd()) }
}

func TestAnAgentWorksInTheBackground(t *testing.T) {
	end := make(chan error, 1)
	s, follow := begin(t, end)
	s.shows("Agent on EXM: starting", "agent · starting", "g stop agent")
	follow()
	s.shows("Agent on EXM: reading a web page", "◐ EXM", "agent · reading a web page")
	fills(s)
	s.send(tea.WindowSizeMsg{Width: 100, Height: 30})
	s.press("enter")
	s.shows("agent · reading a web page", "Fair value")
	s.press("r") // other work does not wait for the agent
	if !slices.Equal(s.service.refreshed, []string{"EXM"}) {
		t.Errorf("updated %v while the agent worked", s.service.refreshed)
	}
	end <- nil
	follow()
	s.shows("The agent finished EXM", "g agent ·")
	if strings.Contains(s.text(), "agent · reading") {
		t.Errorf("the agent still shows:\n%s", s.text())
	}
}

func TestWhyAnAgentFailed(t *testing.T) {
	end := make(chan error, 1)
	s, follow := begin(t, end)
	follow()
	end <- errors.New("not signed in")
	follow()
	s.shows("The agent on EXM did not finish")
	s.press("enter")
	s.shows("The last agent did not finish · g tries again", "not signed in")
}

func TestStoppingAnAgent(t *testing.T) {
	for how, key := range map[string]string{"by its key": "g", "by removing the stock": "x"} {
		s, follow := begin(t, nil)
		follow()
		s.press(key)
		follow()
		s.press("2") // clears the outcome
		if strings.Contains(s.text(), "Agent on") {
			t.Errorf("%s: it still runs:\n%s", how, s.text())
		}
	}
}

func TestQuittingWhileAnAgentWorks(t *testing.T) {
	s, _ := begin(t, nil)
	s.press("q")
	s.shows("press q again")
	s.press("down", "q")
	if s.quit {
		t.Fatal("it ended although another key came between")
	}
	if s.press("q"); !s.quit {
		t.Error("a second q did not end the program")
	}
}

func TestAnAgentNeedsAStock(t *testing.T) {
	s := open(t)
	s.press("3", "g")
	s.shows("Choose one of your stocks first")
}
