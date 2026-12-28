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

// Node is an item. One with children is a branch, any other a leaf.
type Node struct {
	id       string
	title    string
	status   Status
	notes    []string
	children []Node
}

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
func (m Model) Move(by int) Model {
	m.selected = min(max(m.selected+by, 0), max(len(m.rows)-1, 0))
	return m.scroll()
}

// Toggle opens or closes the selected branch. It reports false on a leaf.
func (m Model) Toggle() (Model, bool) {
	if len(m.rows) == 0 || len(m.rows[m.selected].node.children) == 0 {
		return m, false
	}
	return m.setOpen(m.Selected(), !m.isOpen(m.rows[m.selected])), true
}

// Reveal opens the parents of an item and selects it.
func (m Model) Reveal(path Path) Model {
	for i := 1; i < len(path); i++ {
		m = m.setOpen(path[:i], true)
	}
	return m.arrange(path)
}

// Out closes the selected branch, or selects the parent if there is nothing to close.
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

// isOpen reports whether a row's children show. An item can lose its children while open.
func (m Model) isOpen(r row) bool { return len(r.node.children) > 0 && m.open[r.path.key()] }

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

// scroll moves the screen as little as needed to show the selected item in full, or its
// start if it is taller than the screen.
func (m Model) scroll() Model {
	first, last, total := 0, 0, 0
	for i, r := range m.rows {
		if i == m.selected {
			first, last = total, total+r.height()
		}
		total += r.height()
	}
	m.top = min(m.top, max(total-m.height, 0)) // no blank lines while items are hidden above
	m.top = min(max(m.top, last-m.height), first)
	return m
}

func (r row) height() int { return 1 + len(r.node.notes) }

// View draws the part of the tree that fits.
func (m Model) View() string {
	var lines []string
	for i, r := range m.rows {
		lines = append(lines, m.draw(r, i == m.selected)...)
	}
	lines = lines[min(m.top, len(lines)):]
	return strings.Join(lines[:min(m.height, len(lines))], "\n")
}

// draw returns the lines of an item: its title and then its notes.
func (m Model) draw(r row, selected bool) []string {
	indent := strings.Repeat("  ", r.depth)
	marker := "  "
	if len(r.node.children) > 0 {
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
	return lines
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
