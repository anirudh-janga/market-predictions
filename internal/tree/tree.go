// Package tree is a Bubble Tea component that shows nested items. It knows nothing about
// what the items mean.
package tree

import (
	"slices"
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Status says how an item is doing. Each has its own sign, so it can be read without colour.
type Status int

// What a status can be. None has no sign.
const (
	None Status = iota
	Ready
	Working
	Empty
	Failed
)

// String returns the sign of the status.
func (s Status) String() string { return [...]string{"", "●", "◐", "○", "✗"}[s] }

// turning is the sign of Working, frame by frame.
var turning = [...]string{"◐", "◓", "◑", "◒"}

// Styles is how the tree looks. The zero value has no colours, and everything can still be read.
type Styles struct {
	Cursor lipgloss.Style // the bar beside the selected item
	Guide  lipgloss.Style // the lines between items, and the dots between facts
	Title  lipgloss.Style // the first fact about an item that opens
	Note   lipgloss.Style // what matters less
	Signs  map[Status]lipgloss.Style
}

// Node is an item. One with children is a branch, any other a leaf. Either can hold text.
type Node struct {
	id       string
	title    string
	status   Status
	notes    []string
	text     []string // shows while the item is open
	children []Node
}

func (n Node) opens() bool { return len(n.children)+len(n.text) > 0 }

// Leaf returns an item without children. The id must be unique among its siblings.
func Leaf(id, title string) Node { return Node{id: id, title: oneLine(title)} }

// Branch returns an item with children.
func Branch(id, title string, children ...Node) Node {
	return Node{id: id, title: oneLine(title), children: slices.Clone(children)}
}

// With returns the item with a status, and with notes on lines of their own.
func (n Node) With(s Status, notes ...string) Node {
	n.status, n.notes = s, nil
	for line := range strings.Lines(strings.Join(notes, "\n")) {
		n.notes = append(n.notes, oneLine(line))
	}
	return n
}

// Holding returns the item with text that shows below it while it is open. Lines that are
// too long wrap, and keep the indent they begin with.
func (n Node) Holding(text string) Node {
	n.text = nil
	if text == "" {
		return n
	}
	for line := range strings.SplitSeq(text, "\n") {
		n.text = append(n.text, strings.TrimRight(oneLine(line), " "))
	}
	return n
}

// oneLine replaces line breaks, tabs and the like, so that text takes the space it seems to.
func oneLine(text string) string {
	return strings.Join(strings.FieldsFunc(text, unicode.IsControl), " ")
}

// Path is the ids that lead to an item, from the top.
type Path []string

func (p Path) key() string { return strings.Join(p, "\x00") }

// row is an item on screen.
type row struct {
	node  Node
	path  Path
	first string // guide lines before its title
	rest  string // guide lines before what follows the title

	open    bool // what it holds shows
	matched bool // the filter matches it, or an item that it is in
	forced  bool // it is open because the filter matches something inside
}

// Model is the tree and what the user sees of it. The zero value is an empty tree.
type Model struct {
	roots    []Node
	open     map[string]bool
	rows     []row // the items whose parents are all open
	selected int
	top      int // first line on screen
	width    int
	height   int
	filter   string // in lower case; empty shows everything
	frame    int    // of the signs that move
	styles   Styles
}

// Styled returns the tree with another look.
func (m Model) Styled(s Styles) Model {
	m.styles = s
	return m
}

// SetNodes replaces the items. Branches stay open and the same item stays selected, as far
// as they still exist.
func (m Model) SetNodes(roots ...Node) Model {
	selected := m.Selected()
	m.roots = slices.Clone(roots)
	return m.arrange(selected)
}

// SetSize sets the space to draw in.
func (m Model) SetSize(width, height int) Model {
	m.width, m.height = max(width, 1), max(height, 1)
	return m.scroll()
}

// Selected returns the path of the selected item. It is empty if there are no items.
func (m Model) Selected() Path {
	if len(m.rows) == 0 {
		return nil
	}
	return slices.Clone(m.rows[m.selected].path)
}

// Move selects the item that is the given number of items further down, or up if negative.
// While part of the selected item is off the screen that way, it scrolls that many lines
// instead, so that long text can be read.
func (m Model) Move(by int) Model {
	at, _ := m.extent()
	switch end := at.last - m.height; {
	case by > 0 && m.top < end:
		m.top = min(m.top+by, end)
		return m
	case by < 0 && m.top > at.first:
		m.top = max(m.top+by, at.first)
		return m
	}
	m.selected = min(max(m.selected+by, 0), max(len(m.rows)-1, 0))
	return m.scroll()
}

// Toggle opens or closes the selected item. It reports false if there is nothing to open.
func (m Model) Toggle() (Model, bool) {
	if len(m.rows) == 0 || !m.rows[m.selected].node.opens() {
		return m, false
	}
	return m.setOpen(m.Selected(), !m.rows[m.selected].open), true
}

// Open opens the selected item.
func (m Model) Open() Model { return m.setOpen(m.Selected(), true) }

// Filter shows only the items whose title or notes contain a text, with those that they are in
// and those inside them. It selects the first match, unless the selected item is one. An empty text shows
// everything again, with the selected item still in sight.
func (m Model) Filter(text string) Model {
	selected := m.Selected()
	m.filter = strings.ToLower(strings.TrimSpace(text))
	if m.filter == "" {
		return m.Reveal(selected)
	}
	m = m.arrange(selected)
	if len(m.rows) == 0 || m.rows[m.selected].matched {
		return m
	}
	m.selected = max(slices.IndexFunc(m.rows, func(r row) bool { return r.matched }), 0)
	return m.scroll()
}

// Reveal opens the parents of an item and selects it. It ends a filter, which could hide it.
func (m Model) Reveal(path Path) Model {
	m.filter = ""
	for i := 1; i < len(path); i++ {
		m = m.setOpen(path[:i], true)
	}
	return m.arrange(path)
}

// Out closes the selected item, or selects the parent if there is nothing to close.
func (m Model) Out() Model {
	path := m.Selected()
	if len(path) > 0 && m.rows[m.selected].open && !m.rows[m.selected].forced {
		return m.setOpen(path, false)
	}
	if len(path) < 2 {
		return m
	}
	return m.arrange(path[:len(path)-1])
}

// setOpen copies the set, because earlier values of the model share it.
func (m Model) setOpen(path Path, open bool) Model {
	next := make(map[string]bool, len(m.open)+1)
	for k := range m.open {
		next[k] = true
	}
	if open {
		next[path.key()] = true
	} else {
		delete(next, path.key())
	}
	m.open = next
	return m.arrange(path)
}

// arrange lists the visible items again and selects the one at the path, or its nearest
// parent that is still there.
func (m Model) arrange(selected Path) Model {
	m.rows = m.visible(nil, m.roots, row{})
	m.selected = min(m.selected, max(len(m.rows)-1, 0))
	for n := len(selected); n > 0; n-- {
		same := func(r row) bool { return slices.Equal(r.path, selected[:n]) }
		if i := slices.IndexFunc(m.rows, same); i >= 0 {
			m.selected = i
			break
		}
	}
	return m.scroll()
}

// visible adds the rows of nodes that belong to a parent, and of all that shows below them.
func (m Model) visible(rows []row, nodes []Node, parent row) []row {
	if m.filter != "" && !parent.matched {
		nodes = slices.DeleteFunc(slices.Clone(nodes), func(n Node) bool { return !n.matches(m.filter) && !holds(n, m.filter) })
	}
	for i, n := range nodes {
		r := row{node: n, path: append(slices.Clone(parent.path), n.id)}
		if m.filter != "" {
			r.matched = parent.matched || n.matches(m.filter)
			r.forced = holds(n, m.filter)
		}
		r.open = n.opens() && (r.forced || m.open[r.path.key()])
		switch {
		case len(parent.path) == 0: // the top has no guide lines
		case i == len(nodes)-1:
			r.first, r.rest = parent.rest+"└─ ", parent.rest+"   "
		default:
			r.first, r.rest = parent.rest+"├─ ", parent.rest+"│  "
		}
		rows = append(rows, r)
		if r.open {
			rows = m.visible(rows, n.children, r)
		}
	}
	return rows
}

// matches reports whether the title or a note contains a text in lower case.
func (n Node) matches(text string) bool {
	has := func(line string) bool { return strings.Contains(strings.ToLower(line), text) }
	return has(n.title) || slices.ContainsFunc(n.notes, has)
}

// holds reports whether something inside an item matches.
func holds(n Node, text string) bool {
	return slices.ContainsFunc(n.children, func(c Node) bool { return c.matches(text) || holds(c, text) })
}

// span is the lines that a row takes, from its first to before its last.
type span struct{ first, last int }

// spans returns where each row is. A blank line sets items at the top apart, unless both take
// a single line, as in a plain list.
func (m Model) spans() []span {
	out := make([]span, len(m.rows))
	line, alone := 0, true // alone: the item before takes a single line
	for i, r := range m.rows {
		height := m.lines(r)
		top := len(r.path) == 1
		if i > 0 && top && (!alone || height > 1) {
			line++
		}
		alone = top && height == 1
		out[i] = span{line, line + height}
		line += height
	}
	return out
}

// lines returns how many lines draw returns.
func (m Model) lines(r row) int {
	n := 1 + len(r.node.notes)
	if r.open {
		for _, text := range r.node.text {
			n += len(wrapped(text, m.room(r)))
		}
	}
	return n
}

// room is the width that text has next to the guide lines.
func (m Model) room(r row) int { return max(m.width-4-ansi.StringWidth(r.rest), 1) }

// extent returns the lines that the selected item takes, and how many there are in all.
func (m Model) extent() (selected span, total int) {
	if len(m.rows) == 0 {
		return span{}, 0
	}
	all := m.spans()
	return all[m.selected], all[len(all)-1].last
}

// scroll moves the screen as little as needed to show the selected item in full, or to fill
// the screen with it if it is taller.
func (m Model) scroll() Model {
	at, total := m.extent()
	end := at.last - m.height
	m.top = min(m.top, max(total-m.height, 0)) // no blank lines while items are hidden above
	m.top = min(max(m.top, min(at.first, end)), max(at.first, end))
	return m
}

// View draws the part of the tree that fits.
func (m Model) View() string {
	_, total := m.extent()
	shown := make([]string, max(min(m.height, total-m.top), 0))
	for i, at := range m.spans() {
		if at.last <= m.top || at.first >= m.top+m.height {
			continue
		}
		for j, text := range m.draw(m.rows[i], i == m.selected) {
			if line := at.first + j - m.top; line >= 0 && line < len(shown) {
				shown[line] = text
			}
		}
	}
	return strings.Join(shown, "\n")
}

// draw returns the lines of an item: its title, its notes and, if it is open, its text.
func (m Model) draw(r row, selected bool) []string {
	gutter := "  "
	if selected {
		gutter = m.styles.Cursor.Render("▌") + " "
	}
	lines := []string{m.cut(gutter + m.styles.Guide.Render(r.first) + m.marker(r) + " " + m.title(r.node))}
	rest := gutter + m.styles.Guide.Render(r.rest) + "  "
	for i, note := range r.node.notes {
		style := m.styles.Note
		if i == 0 { // the one that matters most
			style = lipgloss.NewStyle()
		}
		lines = append(lines, m.cut(rest+dotted(note, style, m.styles.Guide)))
	}
	if !r.open {
		return lines
	}
	for _, text := range r.node.text {
		for _, part := range wrapped(text, m.room(r)) {
			lines = append(lines, m.cut(rest+dotted(part, lipgloss.NewStyle(), m.styles.Guide)))
		}
	}
	return lines
}

// marker says whether an item opens. The status of an item that does not takes its place.
func (m Model) marker(r row) string {
	switch {
	case r.open:
		return m.styles.Guide.Render("▾")
	case r.node.opens():
		return m.styles.Guide.Render("▸")
	case r.node.status != None:
		return m.sign(r.node.status)
	default:
		return m.styles.Guide.Render("•")
	}
}

func (m Model) title(n Node) string {
	if !n.opens() {
		return dotted(n.title, lipgloss.NewStyle(), m.styles.Guide)
	}
	name, facts, more := strings.Cut(n.title, dot)
	text := m.styles.Title.Render(name)
	if more {
		text += m.styles.Guide.Render(dot) + dotted(facts, lipgloss.NewStyle(), m.styles.Guide)
	}
	if n.status != None {
		text = m.sign(n.status) + " " + text
	}
	return text
}

const dot = " · "

// dotted draws facts with dots between them, each kind in a style of its own.
func dotted(text string, facts, dots lipgloss.Style) string {
	parts := strings.Split(text, dot)
	for i, part := range parts {
		parts[i] = facts.Render(part)
	}
	return strings.Join(parts, dots.Render(dot))
}

// wrapped breaks a line so that what follows stays below its start.
func wrapped(line string, width int) []string {
	rest := strings.TrimLeft(line, " ")
	indent := line[:len(line)-len(rest)]
	if len(indent) >= width {
		indent = ""
	}
	parts := strings.Split(ansi.Wrap(rest, width-len(indent), ""), "\n")
	for i, part := range parts {
		parts[i] = indent + part
	}
	return parts
}

// Animate moves the signs of items that are being worked on by one frame.
func (m Model) Animate() Model {
	m.frame++
	return m
}

func (m Model) sign(s Status) string {
	const framesPerSign = 2
	sign := s.String()
	if s == Working {
		sign = turning[m.frame/framesPerSign%len(turning)]
	}
	return m.styles.Signs[s].Render(sign)
}

func (m Model) cut(line string) string { return ansi.Truncate(line, m.width, "…") }
