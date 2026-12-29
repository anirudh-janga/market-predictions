package tui

import (
	"slices"
	"strings"

	"github.com/anirudh-janga/market-predictions/internal/outline"
	"github.com/anirudh-janga/market-predictions/internal/tree"
)

// tab is a view of its own. What is open and selected in it stays while another one shows.
type tab struct {
	id, title string
	badge     outline.Badge
	filter    string // what its items must contain
	empty     string // why it holds nothing, if so
	tree      tree.Model
}

// tabs is all views, of which one shows. Methods return a changed copy.
type tabs struct {
	all     []tab
	current int
}

// set replaces what the tabs hold and how it looks.
func (t tabs) set(views []outline.View, look tree.Styles) tabs {
	next := tabs{current: t.current}
	for _, v := range views {
		one := tab{id: v.ID, title: v.Title, badge: v.Badge, empty: v.Empty}
		if i := t.index(v.ID); i >= 0 {
			one.tree, one.filter = t.all[i].tree, t.all[i].filter
		}
		one.tree = one.tree.Styled(look).SetNodes(v.Nodes...)
		next.all = append(next.all, one)
	}
	return next
}

func (t tabs) index(id string) int {
	return slices.IndexFunc(t.all, func(one tab) bool { return one.id == id })
}

func (t tabs) tree() tree.Model { return t.all[t.current].tree }

func (t tabs) with(changed tree.Model) tabs {
	t.all = slices.Clone(t.all)
	t.all[t.current].tree = changed
	return t
}

func (t tabs) filter() string { return t.all[t.current].filter }

// filtered shows only the items of this tab that match a text, or all if it is empty.
func (t tabs) filtered(text string) tabs {
	t = t.with(t.tree().Filter(text))
	t.all[t.current].filter = strings.TrimSpace(text)
	return t
}

// selected returns the path of the selected item, which begins with the tab.
func (t tabs) selected() tree.Path {
	return append(tree.Path{t.all[t.current].id}, t.tree().Selected()...)
}

// turn shows the tab that is so many further on, going round at the ends.
func (t tabs) turn(by int) tabs {
	t.current = (t.current + by + len(t.all)) % len(t.all)
	return t
}

// reveal shows the tab that a path begins with, and selects the item it leads to.
func (t tabs) reveal(path tree.Path) tabs {
	i := t.index(path[0])
	if i < 0 {
		return t
	}
	t.current = i
	if len(path) == 1 {
		return t
	}
	t = t.with(t.tree().Reveal(path[1:]))
	t.all[t.current].filter = ""
	return t
}
