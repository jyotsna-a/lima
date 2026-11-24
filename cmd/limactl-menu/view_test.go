// SPDX-FileCopyrightText: Copyright The Lima Authors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"gotest.tools/v3/assert"
)

// fakeView is a view with fixed rows that records the keys passed to it.
type fakeView struct {
	name    string
	names   []string
	loadErr error
	// next replaces names on the next load, like new data from limactl.
	next    []string
	loads   int
	keys    []rune
	keyRows []int
	// acted is the rows passed to the action of the Edit menu.
	acted []int
}

func (v *fakeView) title() string { return v.name }

func (v *fakeView) load(context.Context) error {
	v.loads++
	if v.next != nil {
		v.names, v.next = v.next, nil
	}
	return v.loadErr
}

func (*fakeView) header() string { return "NAME" }

func (v *fakeView) rows() []string { return v.names }

func (v *fakeView) rowKey(i int) string { return v.names[i] }

func (v *fakeView) emptyText() string { return "No " + v.name }

func (*fakeView) selectRow(int) {}

func (v *fakeView) actions(row int) []action {
	return []action{{v.name + "-action", func() { v.acted = append(v.acted, row) }}}
}

func (v *fakeView) handleKey(e *tcell.EventKey, row int) *tcell.EventKey {
	if e.Key() == tcell.KeyRune && e.Rune() == 'x' {
		v.keys = append(v.keys, e.Rune())
		v.keyRows = append(v.keyRows, row)
		return nil
	}
	return e
}

func (v *fakeView) footer() string { return v.name + "-footer" }

func (v *fakeView) help() string { return v.name + "-help" }

// newTestState returns a State with the UI built but not running, showing the first view.
func newTestState(t *testing.T, views ...view) *State {
	t.Helper()
	s := &State{ctx: t.Context(), app: tview.NewApplication()}
	s.setViews(views...)
	s.buildUI()
	s.loadView()
	s.app.SetFocus(s.list)
	return s
}

func pressRune(s *State, r rune) *tcell.EventKey {
	return s.handleGlobalKey(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone))
}

func pressKey(s *State, k tcell.Key) *tcell.EventKey {
	return s.handleGlobalKey(tcell.NewEventKey(k, 0, tcell.ModNone))
}

func listTexts(s *State) []string {
	var texts []string
	for i := range s.list.GetItemCount() {
		main, _ := s.list.GetItemText(i)
		texts = append(texts, main)
	}
	return texts
}

func threeViews() (a, b, c *fakeView) {
	return &fakeView{name: "A", names: []string{"a1", "a2", "a3"}},
		&fakeView{name: "B", names: []string{"b1", "b2"}},
		&fakeView{name: "C"}
}

// switchTo switches to the i-th view with the View menu
func switchTo(t *testing.T, s *State, i int) {
	t.Helper()
	s.openMenu(2)
	selectMenuItem(t, s, i)
}

// menuItems returns the items of the open dropdown
func menuItems(t *testing.T, s *State) []string {
	t.Helper()
	dropdown, ok := s.app.GetFocus().(*tview.List)
	assert.Assert(t, ok && dropdown != s.list, "no menu is open")
	var items []string
	for i := range dropdown.GetItemCount() {
		main, _ := dropdown.GetItemText(i)
		items = append(items, strings.TrimSpace(main))
	}
	return items
}

// selectMenuItem selects the i-th item of the open dropdown
func selectMenuItem(t *testing.T, s *State, i int) {
	t.Helper()
	dropdown, ok := s.app.GetFocus().(*tview.List)
	assert.Assert(t, ok && dropdown != s.list, "no menu is open")
	dropdown.SetCurrentItem(i)
	dropdown.InputHandler()(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone), func(p tview.Primitive) { s.app.SetFocus(p) })
}

// pressMenuKey sends the key to the open dropdown
func pressMenuKey(s *State, k tcell.Key) {
	e := tcell.NewEventKey(k, 0, tcell.ModNone)
	if s.handleGlobalKey(e) == nil {
		return
	}
	dropdown := s.app.GetFocus().(*tview.List)
	if e = dropdown.GetInputCapture()(e); e != nil {
		dropdown.InputHandler()(e, func(p tview.Primitive) { s.app.SetFocus(p) })
	}
}

func TestSwitchViewWithViewMenu(t *testing.T) {
	a, b, c := threeViews()
	s := newTestState(t, a, b, c)
	assert.DeepEqual(t, listTexts(s), []string{"a1", "a2", "a3"})

	s.openMenu(2)
	assert.DeepEqual(t, menuItems(t, s), []string{"• A", "B", "C", "Refresh"})
	selectMenuItem(t, s, 1)
	assert.Equal(t, s.cur, 1)
	assert.Equal(t, s.app.GetFocus(), s.list, "the menu is closed")
	assert.DeepEqual(t, listTexts(s), []string{"b1", "b2"})

	switchTo(t, s, 2)
	assert.Equal(t, s.cur, 2)
	assert.DeepEqual(t, listTexts(s), []string{"No C"})

	s.openMenu(2)
	assert.DeepEqual(t, menuItems(t, s), []string{"A", "B", "• C", "Refresh"})
}

func TestMenuBarKeys(t *testing.T) {
	a, b, c := threeViews()
	s := newTestState(t, a, b, c)

	assert.Assert(t, pressKey(s, tcell.KeyF9) == nil)
	assert.Equal(t, s.openedMenu, 0)
	assert.DeepEqual(t, menuItems(t, s), []string{"Open a template file...", "Exit"})

	pressMenuKey(s, tcell.KeyRight)
	assert.Equal(t, s.openedMenu, 1)
	pressMenuKey(s, tcell.KeyLeft)
	pressMenuKey(s, tcell.KeyLeft)
	assert.Equal(t, s.openedMenu, 3, "Left wraps around to the last menu")
	assert.DeepEqual(t, menuItems(t, s), []string{"Help", "About"})

	pressMenuKey(s, tcell.KeyEscape)
	assert.Equal(t, s.openedMenu, -1)
	assert.Equal(t, s.app.GetFocus(), s.list)

	// Alt+V opens the View menu, and F9 closes it
	assert.Assert(t, s.handleGlobalKey(tcell.NewEventKey(tcell.KeyRune, 'v', tcell.ModAlt)) == nil)
	assert.Equal(t, s.openedMenu, 2)
	pressMenuKey(s, tcell.KeyF9)
	assert.Equal(t, s.openedMenu, -1)
	assert.Equal(t, s.app.GetFocus(), s.list)

	// Without Alt, the key goes to the view
	assert.Assert(t, pressRune(s, 'v') != nil)
	assert.Equal(t, s.openedMenu, -1)
}

func TestEditMenuHasActionsOfCurrentView(t *testing.T) {
	a, b, c := threeViews()
	s := newTestState(t, a, b, c)
	s.list.SetCurrentItem(1)

	s.openMenu(1)
	assert.DeepEqual(t, menuItems(t, s), []string{"A-action"})
	selectMenuItem(t, s, 0)
	assert.DeepEqual(t, a.acted, []int{1})

	switchTo(t, s, 2)
	s.openMenu(1)
	assert.DeepEqual(t, menuItems(t, s), []string{"C-action"})
	selectMenuItem(t, s, 0)
	// The view without rows gets -1 as the selected row
	assert.DeepEqual(t, c.acted, []int{-1})
}

func TestEditMenuWithoutActions(t *testing.T) {
	s := newTestState(t, newDisksView(nil))
	s.openMenu(1)
	assert.DeepEqual(t, menuItems(t, s), []string{"(No actions)"})
	selectMenuItem(t, s, 0)
	assert.Equal(t, s.app.GetFocus(), s.list)
}

func TestMenuAt(t *testing.T) {
	menus := []menu{{name: "File"}, {name: "Edit"}}
	assert.Equal(t, fmtMenuBar(menus, -1), "  File  Edit ")
	assert.Equal(t, fmtMenuBar(menus, 1), "  File [::r] Edit [::-]")
	// " File " is at the columns 1-6, and " Edit " at 7-12
	for x, want := range map[int]int{0: -1, 1: 0, 6: 0, 7: 1, 12: 1, 13: -1} {
		assert.Equal(t, menuAt(menus, x), want, "x=%d", x)
	}
}

func TestExpandHome(t *testing.T) {
	home, err := os.UserHomeDir()
	assert.NilError(t, err)
	for in, want := range map[string]string{
		"~/a.yaml":        filepath.Join(home, "a.yaml"),
		"/tmp/a.yaml":     "/tmp/a.yaml",
		"template:alpine": "template:alpine",
	} {
		got, err := expandHome(in)
		assert.NilError(t, err)
		assert.Equal(t, got, want)
	}
}

func TestSwitchViewReloadsView(t *testing.T) {
	a, b, c := threeViews()
	s := newTestState(t, a, b, c)
	assert.Equal(t, a.loads, 1)
	assert.Equal(t, b.loads, 0)

	switchTo(t, s, 1)
	assert.Equal(t, b.loads, 1)
	switchTo(t, s, 0)
	assert.Equal(t, a.loads, 2)

	// Switching to the current view does nothing
	switchTo(t, s, 0)
	assert.Equal(t, a.loads, 2)
}

func TestSwitchViewKeepsSelection(t *testing.T) {
	a, b, c := threeViews()
	s := newTestState(t, a, b, c)
	s.list.SetCurrentItem(2)

	switchTo(t, s, 1)
	assert.Equal(t, s.list.GetCurrentItem(), 0)
	s.list.SetCurrentItem(1)

	switchTo(t, s, 0)
	assert.Equal(t, s.list.GetCurrentItem(), 2)
	assert.Equal(t, s.currentKey(), "a3")

	switchTo(t, s, 1)
	assert.Equal(t, s.currentKey(), "b2")
}

func TestRefreshKeepsSelectionByKey(t *testing.T) {
	a, b, c := threeViews()
	s := newTestState(t, a, b, c)
	s.list.SetCurrentItem(1)

	// A row is added before the selected one
	a.next = []string{"a0", "a1", "a2", "a3"}
	pressKey(s, tcell.KeyF5)
	assert.Equal(t, a.loads, 2)
	assert.Equal(t, s.currentKey(), "a2")
}

func TestKeysGoToCurrentView(t *testing.T) {
	a, b, c := threeViews()
	s := newTestState(t, a, b, c)
	s.list.SetCurrentItem(1)
	assert.Assert(t, pressRune(s, 'x') == nil)

	switchTo(t, s, 1)
	assert.Assert(t, pressRune(s, 'x') == nil)

	switchTo(t, s, 2)
	assert.Assert(t, pressRune(s, 'x') == nil)

	assert.DeepEqual(t, a.keys, []rune{'x'})
	assert.DeepEqual(t, a.keyRows, []int{1})
	assert.DeepEqual(t, b.keys, []rune{'x'})
	assert.DeepEqual(t, b.keyRows, []int{0})
	// The view without rows gets -1 as the selected row
	assert.DeepEqual(t, c.keyRows, []int{-1})
}

func TestShortcutsAreIgnoredOutsideList(t *testing.T) {
	a, b, c := threeViews()
	s := newTestState(t, a, b, c)
	s.app.SetFocus(tview.NewInputField())

	assert.Assert(t, pressKey(s, tcell.KeyF9) != nil)
	assert.Assert(t, s.handleGlobalKey(tcell.NewEventKey(tcell.KeyRune, 'v', tcell.ModAlt)) != nil)
	assert.Equal(t, s.openedMenu, -1)
	assert.Equal(t, len(a.keys), 0)
}

func TestLoadErrorIsShownInView(t *testing.T) {
	a, b, c := threeViews()
	b.loadErr = errors.New("boom [x]")
	s := newTestState(t, a, b, c)

	switchTo(t, s, 1)
	texts := listTexts(s)
	assert.Equal(t, len(texts), 1)
	assert.Assert(t, strings.Contains(texts[0], "boom"), texts[0])
	assert.Equal(t, s.currentRow(), -1)

	// Switching to a view that loads fine shows its rows again.
	switchTo(t, s, 0)
	assert.DeepEqual(t, listTexts(s), []string{"a1", "a2", "a3"})
}

func TestEmptyViewHasNoSelectedRow(t *testing.T) {
	a, b, c := threeViews()
	s := newTestState(t, a, b, c)
	switchTo(t, s, 2)
	assert.Equal(t, s.currentRow(), -1)
	assert.Equal(t, s.currentKey(), "")
}

func TestFmtFooter(t *testing.T) {
	a, _, _ := threeViews()
	footer := fmtFooter(a)
	assert.Assert(t, strings.Contains(footer, "A-footer"), footer)
	assert.Assert(t, strings.Contains(footer, "F9[::-] Menu"), footer)
	assert.Assert(t, !strings.Contains(footer, "B-footer"), footer)
	assert.Assert(t, !strings.Contains(footer, "Tab"), footer)
}

func TestPlaceholderViews(t *testing.T) {
	for _, v := range []view{newDisksView(nil), newNetworksView(nil)} {
		assert.NilError(t, v.load(t.Context()))
		assert.Equal(t, len(v.rows()), 0)
		assert.Assert(t, strings.Contains(v.emptyText(), "coming soon"), v.emptyText())
		e := tcell.NewEventKey(tcell.KeyRune, 'd', tcell.ModNone)
		assert.Equal(t, v.handleKey(e, -1), e, "placeholder views must not handle keys")
	}
}
