package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
)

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
