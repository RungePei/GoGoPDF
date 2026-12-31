package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
)

// secondInstance brings the window forward when the user launches GoGoPDF
// again, for example by double-clicking a PDF while it runs. MyGo hands the
// launch's file to openFromSystem after this callback. The new process passed
// its right to the foreground on before forwarding the arguments, so the
// window can take it; without this the document opens in a tab of a window
// that stays behind the others or minimized, as if nothing happened.
func (d *demo) secondInstance(_ []string, _ string) {
	if d.window == nil {
		return
	}
	d.window.Restore()
	d.window.Focus()
}

// openFromSystem opens a file the operating system handed to this instance:
// the initial command line, a second launch with a path, or a file
// association. MyGo delivers it on the window thread after start, so the
// window and viewer exist unless the application is shutting down. The
// document joins the Files and Recent files panels below the items already
// listed; the folder trees opened there stay as they are.
func (d *demo) openFromSystem(path string) {
	if d.window == nil {
		return
	}
	d.openDocument(path)
}

// fileDropped opens the first PDF dropped onto the window. Folders, other file
// types and unreadable paths are ignored rather than reported: a drop is a
// request for one document, not for a file browser.
func (d *demo) fileDropped(e *mygo.FileDropEvent) {
	for _, path := range e.Paths {
		if !strings.EqualFold(filepath.Ext(path), ".pdf") {
			continue
		}
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			continue
		}
		d.openDocument(path)
		return
	}
}
