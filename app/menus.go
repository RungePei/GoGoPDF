package main

import (
	"github.com/RungePei/GoGoPDF/locales"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// menuAction is one row of a context menu. An action with no run is left out,
// so a caller can build a menu out of entries that only apply in some states.
// The icon comes from the Lucide registry, and danger marks a destructive
// action in the theme's danger colour.
type menuAction struct {
	label    string
	icon     iconName
	run      func()
	disabled bool
	danger   bool
}

// addMenu fills m from groups, separating the groups with a line. Every menu
// of the shell goes through here, so their order, icons, disabled and danger
// states and separators look the same everywhere.
func addMenu(m *ui.Menu, groups ...[]menuAction) {
	first := true
	for _, group := range groups {
		var added bool
		for _, a := range group {
			if a.run == nil {
				continue
			}
			if !first && !added {
				m.Separator()
			}
			item := m.Item(a.label).Icon(menuIcon(a.icon)).Disabled(a.disabled).OnClick(a.run)
			if a.danger {
				item.Danger().IconColor(s.Palette.Danger)
			}
			added = true
			first = false
		}
	}
}

// showInFolderAction reveals path in the file manager. It is left out of a
// menu while the application has no window, as in a view test.
func (d *demo) showInFolderAction(path string) menuAction {
	if path == "" || d.window == nil {
		return menuAction{}
	}
	return menuAction{
		label: locales.ShowInFolder(),
		icon:  iconFolderOpen,
		run:   func() { mygo.Shell.ShowItemInFolder(path) },
	}
}

// checkSavedPassword starts one asynchronous read of the credential store for
// path. The window thread must never wait on the store: the menu reads
// savedPasswords and rebuilds itself as the answer lands.
func (d *demo) checkSavedPassword(path string) {
	if path == "" || d.window == nil {
		return
	}
	if d.passwordChecks == nil {
		d.passwordChecks = make(map[string]bool)
	}
	if d.passwordChecks[path] {
		return
	}
	d.passwordChecks[path] = true
	window := d.window
	go func() {
		_, ok := rememberedPassword(path)
		window.Update(func() {
			if d.ctx.Err() != nil {
				return
			}
			d.savedPasswords.Set(path, ok)
		})
	}()
}

// primeSavedPasswords checks the files the session lists before a context menu
// first opens. A system menu cannot rebuild while it shows, so the answer has
// to be in savedPasswords by then; one check per path is all it takes.
func (d *demo) primeSavedPasswords() {
	seen := make(map[string]bool)
	check := func(path string) {
		if path == "" || seen[path] {
			return
		}
		seen[path] = true
		d.checkSavedPassword(path)
	}
	for _, path := range d.documents.Peek() {
		check(path)
	}
	for _, item := range d.openedItems.Peek() {
		if !item.isDir {
			check(item.path)
		}
	}
}

// forgetSavedPassword drops the password stored for path and lets the next
// menu check the store again.
func (d *demo) forgetSavedPassword(path string) {
	d.savedPasswords.Delete(path)
	delete(d.passwordChecks, path)
	if d.window != nil {
		go forgetPassword(path)
	}
}
