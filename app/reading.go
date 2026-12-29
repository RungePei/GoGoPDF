package main

import (
	"path/filepath"
	"time"

	"github.com/RungePei/GoGoPDF/pdf"
	"github.com/egoist/mygo/plugins/preferences"
)

const (
	// readingPositionsPreference is the preferences key the positions are kept
	// under: one map from a file's path to where it was left.
	readingPositionsPreference = "reading-positions"
	// readingPositionLimit bounds the remembered files, so reading many
	// documents does not grow the preferences file without end.
	readingPositionLimit = 200
	// readingSaveDelay is how long a reported position waits before it is
	// written: scrolling reports one per state change while it lasts.
	readingSaveDelay = 400 * time.Millisecond
)

// savedReading is where one file was left: the viewer position, and the time
// it was reported, which retires the least recently read files first.
type savedReading struct {
	Page     int       `json:"page"`
	Fraction float32   `json:"fraction"`
	Edge     float32   `json:"edge"`
	SavedAt  time.Time `json:"savedAt"`
}

// pendingReading is a position that waits for the write that keeps it, with
// the key of the file it belongs to.
type pendingReading struct {
	key   string
	entry savedReading
}

// readingKey is the name a file is remembered under: its absolute path,
// cleaned, so the same file opened through different spellings shares one
// entry. A path that cannot be made absolute is kept as it is.
func readingKey(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return filepath.Clean(abs)
	}
	return filepath.Clean(path)
}

// loadReadings reads the stored positions. A preferences file that cannot be
// read leaves the store empty, which loses only the remembered positions.
func loadReadings() map[string]savedReading {
	readings := map[string]savedReading{}
	var stored map[string]savedReading
	if preferences.Get(readingPositionsPreference, &stored) {
		for key, entry := range stored {
			readings[key] = entry
		}
	}
	return readings
}

// readings is the in-memory store, read from the preferences once. The window
// thread owns it, because positions are recorded and written there.
func (d *demo) readings() map[string]savedReading {
	if d.positions == nil {
		d.positions = loadReadings()
	}
	return d.positions
}

// readingPosition is the place path was last left at, for the load that opens
// it. A file without a stored position opens at its top.
func readingPosition(readings map[string]savedReading, path string) pdf.Position {
	entry, ok := readings[readingKey(path)]
	if !ok {
		return pdf.Position{}
	}
	return pdf.Position{Page: entry.Page, Fraction: entry.Fraction, Edge: entry.Edge}
}

// samePosition reports whether entry holds position, which SavedAt does not
// affect.
func samePosition(entry savedReading, position pdf.Position) bool {
	return entry.Page == position.Page && entry.Fraction == position.Fraction &&
		entry.Edge == position.Edge
}

// trimReadings retires the least recently read files until the store holds its
// limit again.
func trimReadings(readings map[string]savedReading) {
	for len(readings) > readingPositionLimit {
		oldestKey, oldest := "", time.Time{}
		for key, entry := range readings {
			if oldestKey == "" || entry.SavedAt.Before(oldest) {
				oldestKey, oldest = key, entry.SavedAt
			}
		}
		delete(readings, oldestKey)
	}
}

// displayedByPath reports whether state shows the document a path open
// started: the sample the window opens with has no path, and a document that
// is still loading or failing keeps the previous one.
func (d *demo) displayedByPath(state pdf.State) bool {
	return d.readingFile != "" && d.viewer != nil && state.DisplayedGeneration != 0 &&
		state.DisplayedGeneration == d.openGeneration && !state.Loading && state.PageCount > 0
}

// rememberReading keeps where the displayed file was left when its state
// changes, so the next launch opens it there.
func (d *demo) rememberReading(state pdf.State) {
	if d.displayedByPath(state) {
		d.recordReading(d.viewer.Position())
	}
}

// captureReading records the position the displayed file holds now, for the
// moment it stops being displayed: the window is closing, or another document
// replaces it.
func (d *demo) captureReading() {
	if d.viewer != nil && d.displayedByPath(d.viewer.State()) {
		d.recordReading(d.viewer.Position())
	}
}

// recordReading keeps position as the place the displayed file was left,
// unless it is the place already remembered. The write waits for
// readingSaveDelay and re-enters the window thread, which owns the store.
func (d *demo) recordReading(position pdf.Position) {
	if pending := d.pending; pending != nil && pending.key == d.readingFile &&
		samePosition(pending.entry, position) {
		return
	}
	if entry, ok := d.readings()[d.readingFile]; ok && samePosition(entry, position) {
		return
	}
	d.pending = &pendingReading{key: d.readingFile, entry: savedReading{
		Page: position.Page, Fraction: position.Fraction, Edge: position.Edge, SavedAt: time.Now(),
	}}
	window := d.window
	if window == nil {
		return
	}
	if d.readingTimer == nil {
		d.readingTimer = time.AfterFunc(readingSaveDelay, func() {
			if d.ctx.Err() != nil {
				return
			}
			window.Update(d.flushReading)
		})
		return
	}
	d.readingTimer.Reset(readingSaveDelay)
}

// flushReading writes the position that waits, now rather than after the
// delay: the file it belongs to stops being displayed, or the window has
// closed. It runs on the window thread, or on the main goroutine once the
// window is gone.
func (d *demo) flushReading() {
	pending := d.pending
	if pending == nil {
		return
	}
	d.pending = nil
	readings := d.readings()
	readings[pending.key] = pending.entry
	trimReadings(readings)
	_ = preferences.Set(readingPositionsPreference, readings)
}

// closeReading keeps where the displayed file was left when the window closes:
// the viewer still shows it, because this runs before the viewer's own close,
// and the write is immediate because the window thread stops after it.
func (d *demo) closeReading() {
	d.captureReading()
	d.flushReading()
}
