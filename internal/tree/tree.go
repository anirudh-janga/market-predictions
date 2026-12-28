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

var statusStyles = map[Status]lipgloss.Style{
	Ready:   lipgloss.NewStyle().Foreground(lipgloss.Green),
	Working: lipgloss.NewStyle().Foreground(lipgloss.Yellow),
	Empty:   lipgloss.NewStyle().Faint(true),
	Failed:  lipgloss.NewStyle().Foreground(lipgloss.Red),
}

var (
	selectedStyle = lipgloss.NewStyle().Reverse(true)
	noteStyle     = lipgloss.NewStyle().Faint(true)
)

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
	depth int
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
	frame    int // of the signs that move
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
	first, last := m.extent()
	switch end := last - m.height; {
	case by > 0 && m.top < end:
		m.top = min(m.top+by, end)
		return m
	case by < 0 && m.top > first:
		m.top = max(m.top+by, first)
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
	return m.setOpen(m.Selected(), !m.isOpen(m.rows[m.selected])), true
}

// Open opens the selected item.
func (m Model) Open() Model { return m.setOpen(m.Selected(), true) }

// Reveal opens the parents of an item and selects it.
func (m Model) Reveal(path Path) Model {
	for i := 1; i < len(path); i++ {
		m = m.setOpen(path[:i], true)
	}
	return m.arrange(path)
}

// Out closes the selected item, or selects the parent if there is nothing to close.
func (m Model) Out() Model {
	path := m.Selected()
	if len(path) > 0 && m.isOpen(m.rows[m.selected]) {
		return m.setOpen(path, false)
	}
	if len(path) < 2 {
		return m
	}
	return m.arrange(path[:len(path)-1])
}

// isOpen reports whether what a row holds shows. An item can lose that while open.
func (m Model) isOpen(r row) bool { return r.node.opens() && m.open[r.path.key()] }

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
	m.rows = m.visible(nil, m.roots, nil)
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

func (m Model) visible(rows []row, nodes []Node, parent Path) []row {
	for _, n := range nodes {
		path := append(slices.Clone(parent), n.id)
		rows = append(rows, row{n, path, len(parent)})
		if m.open[path.key()] {
			rows = m.visible(rows, n.children, path)
		}
	}
	return rows
}

// extent returns the lines that the selected item takes, from its first to before its last.
func (m Model) extent() (first, last int) {
	if len(m.rows) == 0 {
		return 0, 0
	}
	for _, r := range m.rows[:m.selected] {
		first += len(m.draw(r, false))
	}
	return first, first + len(m.draw(m.rows[m.selected], false))
}

// scroll moves the screen as little as needed to show the selected item in full, or to fill
// the screen with it if it is taller.
func (m Model) scroll() Model {
	first, last := m.extent()
	total := last
	for _, r := range m.rows[min(m.selected+1, len(m.rows)):] {
		total += len(m.draw(r, false))
	}
	end := last - m.height
	m.top = min(m.top, max(total-m.height, 0)) // no blank lines while items are hidden above
	m.top = min(max(m.top, min(first, end)), max(first, end))
	return m
}

// View draws the part of the tree that fits.
func (m Model) View() string {
	var lines []string
	for i, r := range m.rows {
		lines = append(lines, m.draw(r, i == m.selected)...)
	}
	lines = lines[min(m.top, len(lines)):]
	return strings.Join(lines[:min(m.height, len(lines))], "\n")
}

// draw returns the lines of an item: its title, its notes and, if it is open, its text.
func (m Model) draw(r row, selected bool) []string {
	indent := strings.Repeat("  ", r.depth)
	marker := "  "
	if r.node.opens() {
		marker = "▸ "
		if m.isOpen(r) {
			marker = "▾ "
		}
	}
	title := r.node.title
	if selected {
		title = selectedStyle.Render(title)
	}
	if r.node.status != None {
		title = statusStyles[r.node.status].Render(m.sign(r.node.status)) + " " + title
	}
	lines := []string{m.cut(indent + marker + title)}
	for _, note := range r.node.notes {
		lines = append(lines, m.cut(indent+"    "+noteStyle.Render(note)))
	}
	if !m.isOpen(r) {
		return lines
	}
	for _, line := range r.node.text {
		lines = append(lines, wrapped(indent+"    "+line, m.width)...)
	}
	return lines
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
	if s == Working {
		return turning[m.frame/framesPerSign%len(turning)]
	}
	return s.String()
}

func (m Model) cut(line string) string { return ansi.Truncate(line, m.width, "…") }
