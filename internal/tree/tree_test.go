package tree_test

import (
	"slices"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/anirudh-janga/market-predictions/internal/tree"
)

func sample() []tree.Node {
	return []tree.Node{
		tree.Branch("fruit", "Fruit",
			tree.Branch("citrus", "Citrus", tree.Leaf("lemon", "Lemon"), tree.Leaf("lime", "Lime")).With(tree.Working, "sour · yellow or green"),
			tree.Leaf("fig", "Fig").With(tree.Ready),
		),
		tree.Leaf("salt", "Salt").With(tree.Failed, "one", "two"),
	}
}

func build() tree.Model { return tree.Model{}.SetSize(40, 20).SetNodes(sample()...) }

func lines(m tree.Model) []string { return strings.Split(ansi.Strip(m.View()), "\n") }

func open(t *testing.T, m tree.Model) tree.Model {
	t.Helper()
	next, ok := m.Toggle()
	if !ok {
		t.Fatalf("%v did not open", m.Selected())
	}
	return next
}

func TestOpeningAndClosing(t *testing.T) {
	m := open(t, build())
	m = open(t, m.Move(1))
	want := []string{
		"  ▾ Fruit",
		"▌ ├─ ▾ ◐ Citrus",
		"▌ │    sour · yellow or green",
		"  │  ├─ • Lemon",
		"  │  └─ • Lime",
		"  └─ ● Fig",
		"",
		"  ✗ Salt",
		"    one",
		"    two",
	}
	if got := lines(m); !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	m = m.Move(1).Out() // from a leaf to its parent
	if got := m.Selected(); !slices.Equal(got, tree.Path{"fruit", "citrus"}) {
		t.Errorf("Out selected %v", got)
	}
	if got := lines(m.Out()); len(got) != 8 { // closes the branch
		t.Errorf("after closing: %q", got)
	}
	if _, ok := m.Move(9).Toggle(); ok {
		t.Error("a leaf opened")
	}
}

func TestEarlierValuesDoNotChange(t *testing.T) {
	before := build()
	_ = open(t, before)
	if got := lines(before); len(got) != 5 {
		t.Errorf("opening a copy changed the original: %q", got)
	}
}

func TestNewNodesKeepThePlace(t *testing.T) {
	m := build().Reveal(tree.Path{"fruit", "citrus", "lime"})
	nodes := append([]tree.Node{tree.Leaf("first", "First")}, sample()...)
	if got := m.SetNodes(nodes...).Selected(); !slices.Equal(got, tree.Path{"fruit", "citrus", "lime"}) {
		t.Errorf("selected %v after an item was added above", got)
	}
	fewer := tree.Branch("fruit", "Fruit", tree.Leaf("fig", "Fig"))
	if got := m.SetNodes(fewer).Selected(); !slices.Equal(got, tree.Path{"fruit"}) {
		t.Errorf("selected %v after the item went away; want the parent", got)
	}
	if got := m.SetNodes().Selected(); len(got) != 0 {
		t.Errorf("selected %v in an empty tree", got)
	}
}

func TestScrollingShowsTheWholeItem(t *testing.T) {
	m := build().SetSize(40, 3)
	for _, step := range []struct {
		by   int
		want []string
	}{
		{1, []string{"▌ ✗ Salt", "▌   one", "▌   two"}},
		{-1, []string{"▌ ▸ Fruit", "", "  ✗ Salt"}},
	} {
		m = m.Move(step.by)
		if got := lines(m); !slices.Equal(got, step.want) {
			t.Errorf("after moving %d: %q, want %q", step.by, got, step.want)
		}
	}
	if got := lines(build().SetSize(40, 1).Move(1)); !slices.Equal(got, []string{"▌ ✗ Salt"}) {
		t.Errorf("an item taller than the screen shows %q, want its start", got)
	}
}

func TestTheScreenFillsWhenThereIsRoom(t *testing.T) {
	m := open(t, build()).Move(9).SetSize(40, 2).SetSize(40, 20)
	if got := lines(m); len(got) != 8 {
		t.Errorf("a taller screen still hides items: %q", got)
	}
	m = open(t, build()).SetSize(40, 3).Move(9).SetNodes(tree.Leaf("a", "A"), tree.Leaf("b", "B"))
	if got := lines(m); len(got) != 2 {
		t.Errorf("a shorter list still hides items: %q", got)
	}
}

func TestLineBreaksInText(t *testing.T) {
	m := tree.Model{}.SetSize(40, 9).SetNodes(tree.Leaf("a", "two\nlines").With(tree.Failed, "first\nsecond\tpart"))
	if got, want := lines(m), []string{"▌ ✗ two lines", "▌   first", "▌   second part"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestOutOfABranchThatLostItsChildren(t *testing.T) {
	m := open(t, open(t, build()).Move(1))
	m = m.SetNodes(tree.Branch("fruit", "Fruit", tree.Leaf("citrus", "Citrus"))).Out()
	if got := m.Selected(); !slices.Equal(got, tree.Path{"fruit"}) {
		t.Errorf("Out selected %v, want the parent", got)
	}
}

func TestLongLinesAreCut(t *testing.T) {
	m := build().SetSize(6, 5)
	for _, line := range lines(m) {
		if ansi.StringWidth(line) > 6 {
			t.Errorf("%q is wider than 6", line)
		}
	}
}

func TestEmptyTree(t *testing.T) {
	var m tree.Model
	m, ok := m.Move(3).Move(-1).Out().Toggle()
	if ok || m.View() != "" || len(m.Selected()) != 0 {
		t.Errorf("an empty tree shows %q", m.View())
	}
}

func TestWorkingItemsMove(t *testing.T) {
	m := tree.Model{}.SetSize(20, 5).SetNodes(tree.Leaf("a", "a").With(tree.Working), tree.Leaf("b", "b").With(tree.Ready))
	seen := map[string]bool{}
	for range 8 {
		seen[ansi.Strip(m.View())] = true
		m = m.Animate()
	}
	if len(seen) != 4 || !seen["▌ ◐ a\n  ● b"] || !seen["▌ ◑ a\n  ● b"] {
		t.Errorf("the frames are %v", seen)
	}
}

func TestText(t *testing.T) {
	m := tree.Model{}.SetSize(16, 20).SetNodes(
		tree.Branch("a", "A", tree.Leaf("b", "B")).With(tree.None, "note").Holding("one two three\n\n  four five six"), tree.Leaf("c", "C").Holding(""))
	if got := lines(m); !slices.Equal(got, []string{"▌ ▸ A", "▌   note", "", "  • C"}) {
		t.Errorf("closed it shows %q", got)
	}
	want := []string{"▌ ▾ A", "▌   note", "▌   one two", "▌   three", "▌   ", "▌     four five", "▌     six", "  └─ • B", "", "  • C"}
	if got := lines(open(t, m)); !slices.Equal(got, want) {
		t.Errorf("open it shows %q, want %q", got, want)
	}
	if got := lines(m.Open().Out()); len(got) != 4 {
		t.Errorf("closed again it shows %q", got)
	}
	if _, ok := m.Move(1).Toggle(); ok {
		t.Error("an item with empty text opened")
	}
}

func TestLongTextScrolls(t *testing.T) {
	m := tree.Model{}.SetSize(20, 3).SetNodes(tree.Leaf("a", "A").Holding("1\n2\n3\n4"), tree.Leaf("b", "B")).Open()
	for i, step := range []struct {
		by   int
		want string
	}{
		{0, "▾ A|1|2"}, {1, "1|2|3"}, {1, "2|3|4"}, {1, "4||• B"}, {-1, "2|3|4"}, {-1, "1|2|3"}, {-9, "▾ A|1|2"}, {9, "2|3|4"},
	} {
		if step.by != 0 {
			m = m.Move(step.by)
		}
		m = m.SetNodes(tree.Leaf("a", "A").Holding("1\n2\n3\n4"), tree.Leaf("b", "B")) // new results keep the place
		got := lines(m)
		for j := range got {
			got[j] = strings.Trim(got[j], "▌ ")
		}
		if text := strings.Join(got, "|"); text != step.want {
			t.Errorf("step %d shows %q, want %q", i, text, step.want)
		}
	}
}

func TestOnlyAPlainListHasNoBlankLines(t *testing.T) {
	a, b := tree.Branch("a", "A", tree.Leaf("x", "X")), tree.Leaf("b", "B")
	m := tree.Model{}.SetSize(20, 9).SetNodes(a, b)
	if got, want := lines(m), []string{"▌ ▸ A", "  • B"}; !slices.Equal(got, want) {
		t.Errorf("a plain list shows %q, want %q", got, want)
	}
	if got, want := lines(m.Open()), []string{"▌ ▾ A", "  └─ • X", "", "  • B"}; !slices.Equal(got, want) {
		t.Errorf("with an open item it shows %q, want %q", got, want)
	}
}

func TestStylesColourWithoutChangingTheText(t *testing.T) {
	bold := lipgloss.NewStyle().Bold(true)
	m := build().Styled(tree.Styles{Cursor: bold, Guide: bold, Title: bold, Note: bold, Signs: map[tree.Status]lipgloss.Style{tree.Failed: bold}})
	if m.View() == build().View() {
		t.Error("the styles change nothing")
	}
	if got, want := lines(m), lines(build()); !slices.Equal(got, want) {
		t.Errorf("styled text is %q, want %q", got, want)
	}
}

func TestFilter(t *testing.T) {
	for text, want := range map[string][]string{
		"LIME":  {"  ▾ Fruit", "  └─ ▾ ◐ Citrus", "       sour · yellow or green", "▌    └─ • Lime"},
		"sour":  {"  ▾ Fruit", "▌ └─ ▸ ◐ Citrus", "▌      sour · yellow or green"},
		"two":   {"▌ ✗ Salt", "▌   one", "▌   two"},
		"zebra": {""},
	} {
		if got := lines(build().Filter(text)); !slices.Equal(got, want) {
			t.Errorf("%q shows\n%s\nwant\n%s", text, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
	m := build().Filter("sour").Open() // all of what matches can be opened
	if got := len(lines(m)); got != 5 {
		t.Errorf("an open match shows %d lines, want 5", got)
	}
	if got := m.Filter("").Selected(); !slices.Equal(got, tree.Path{"fruit", "citrus"}) {
		t.Errorf("without the filter %v is selected", got)
	}
	m = build().Filter("lime").Out()
	if got := m.Selected(); !slices.Equal(got, tree.Path{"fruit", "citrus"}) {
		t.Errorf("Out selected %v", got)
	}
	if got := m.Out().Selected(); !slices.Equal(got, tree.Path{"fruit"}) { // what the filter opens stays open
		t.Errorf("Out selected %v", got)
	}
	if got := lines(build().Filter("zebra").Reveal(tree.Path{"salt"})); len(got) != 5 {
		t.Errorf("a revealed item is hidden: %q", got)
	}
}
