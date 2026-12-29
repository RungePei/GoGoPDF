package main

import (
	"context"
	"errors"
	"os"
	"slices"
	"sync/atomic"

	"github.com/RungePei/GoGoPDF/locales"
	"github.com/RungePei/GoGoPDF/pdf"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// openAttempt is the path open in flight. The generation it answered with
// identifies the failure that belongs to it, and triedReader keeps the reader
// fallback to one attempt per request.
type openAttempt struct {
	path, password string
	generation     uint64
	triedReader    bool
}

// loadMode reports how to load path. A request for the document already on
// screen refreshes it, so a failed password attempt leaves its pages
// displayed; any other request opens a document and replaces what shows.
func loadMode(displayedGeneration uint64, currentPath, path string) pdf.LoadMode {
	if displayedGeneration != 0 && currentPath == path {
		return pdf.RefreshDocument
	}
	return pdf.OpenDocument
}

// openDocument opens a document the user asked for on its own: it lists the
// path as a top-level row in the Files panel, lists it in the Recent files
// panel, and shows it in its tab, as every open of a PDF does.
func (d *demo) openDocument(path string) {
	d.rememberDocument(path)
	d.rememberOpenedPDF(path)
	d.openPath(path, "")
}

// openTreeDocument opens a PDF chosen inside an opened folder's tree. It lists
// the document in the Recent files panel and shows its tab, but adds no
// top-level row to the Files panel, which already lists it in the tree.
func (d *demo) openTreeDocument(path string) {
	d.rememberDocument(path)
	d.openPath(path, "")
}

// openPath shows the PDF at path in the tab that holds it, or in a new tab
// when no tab does. PDFium opens the file in the worker process, so no copy
// of it enters the application heap or the worker RPC; a path the worker
// cannot open falls back to the reader-based load once (see retryOpen). A
// password retries an open that failed for one: its tab is already there.
// Showing a document again is not an open of it: only openDocument and
// openTreeDocument list it, so a password retry, a reload after removing a
// password and the embedded sample leave the Recent files and Files panels as
// they were.
func (d *demo) openPath(path, password string) {
	if i := d.pathIndex(path); i >= 0 {
		if password == "" {
			d.active.Set(i)
			return
		}
		d.loadTab(d.tabs.Peek()[i], password)
		return
	}
	d.tabSeq++
	t := newTab(d.tabSeq, path)
	d.tabs.Set(append(slices.Clone(d.tabs.Peek()), t))
	d.active.Set(len(d.tabs.Peek()) - 1)
}

// rememberDocument records path in the Recent files panel's opened documents,
// in the order the user opened it. Every open calls it, including one that
// finds the document's tab already there. Opening a document again drops its
// earlier entry and moves it to the newest position, so the panel lists each
// document once. Closing a tab does not remove the document from that list.
func (d *demo) rememberDocument(path string) {
	d.documents.Set(uniqueDocuments(append(slices.Clone(d.documents.Peek()), path)))
}

// retryOpen falls back to the reader-based open when PDFium cannot open the
// file by path. The worker resolves the path in its own process, so a path it
// cannot represent fails before a document exists; copying the bytes is slower
// but reaches the same document. It reports whether it started the fallback, so
// the caller can withhold the failed state and keep the status reading as
// loading.
func (d *demo) retryOpen(state pdf.State) bool {
	attempt := d.openAttempt
	if attempt.path == "" || attempt.triedReader || attempt.generation == 0 || state.Loading ||
		state.RequestGeneration != attempt.generation || state.DisplayedGeneration == attempt.generation {
		return false
	}
	// A password prompt or a damaged document is not a path problem.
	if state.Err == nil || errors.Is(state.Err, pdf.ErrPassword) {
		return false
	}
	d.openAttempt.triedReader = true
	d.viewAttempts[d.openTab] = d.openAttempt
	d.openReader(attempt.path, attempt.password)
	return true
}

// openReader loads path through the reader-based API, which copies the file
// into memory before PDFium sees it. Only the fallback uses it, so the copy
// applies when PDFium cannot open the file itself.
func (d *demo) openReader(path, password string) {
	tabID, viewer := d.openTab, d.viewer
	if d.openCancel != nil {
		d.openCancel()
	}
	ctx, cancel := context.WithCancel(d.ctx)
	d.openCancel = cancel
	// Keep what the user typed while the same file is retried. A different
	// file starts with an empty field and without a failed attempt behind it.
	if path != d.path.Peek() {
		d.password.Set("")
		d.rememberPass.Set(false)
	}
	d.passwordTried.Set(password != "")
	d.autoPassword = false
	mode := loadMode(d.status.Peek().DisplayedGeneration, d.path.Peek(), path)
	d.path.Set(path)
	d.readErr.Set(nil)
	d.readID++
	window := d.window
	go func() {
		// A remembered password opens the file without asking. A stale one is
		// dropped when PDFium refuses it (see changed), so the card appears again
		// without blaming the user for an attempt they did not make.
		fromStore := false
		if password == "" {
			if remembered, ok := rememberedPassword(path); ok {
				password, fromStore = remembered, true
			}
		}
		file, err := os.Open(path)
		var info os.FileInfo
		if err == nil {
			defer file.Close()
			info, err = file.Stat()
		}
		if err != nil {
			window.Update(func() {
				if ctx.Err() == nil && d.openTab == tabID {
					d.readErr.Set(err)
				}
			})
			return
		}
		// A lock-free handoff lets cancellation close an unclaimed file even if
		// the window shuts down before it can run the queued update.
		lease := make(chan (<-chan struct{}), 1)
		var claimed atomic.Bool
		window.Update(func() {
			if ctx.Err() != nil || claimed.Swap(true) {
				return
			}
			if d.openTab == tabID {
				d.autoPassword = fromStore
				// A password read from the store is a saved one, so the Files
				// panel's menu can offer to forget it right away.
				if fromStore {
					d.savedPasswords.Add(path)
				}
			}
			options := pdf.LoadOptions{Mode: mode, Password: password, Start: readingPosition(d.readings(), path)}
			generation, released := viewer.LoadReaderAt(ctx, file, info.Size(), options)
			if d.openTab == tabID {
				d.openGeneration = generation
				d.openAttempt.generation = generation
			}
			attempt := d.viewAttempts[tabID]
			attempt.generation = generation
			d.viewAttempts[tabID] = attempt
			lease <- released
		})
		select {
		case released := <-lease:
			<-released
		case <-ctx.Done():
			// After the UI claims the file, wait for PDFium before closing it.
			if claimed.Swap(true) {
				released := <-lease
				<-released
			}
		}
	}()
}

type loadStatusState struct {
	readErr       string
	showPassword  bool
	wrongPassword bool
	loading       bool
	loadErr       string
}

// loadStatusSnapshot derives what the status line shows: a file that could not
// be read, a password prompt that reports a failed attempt, a load in progress
// or a reported error.
func loadStatusSnapshot(readErr error, st pdf.State, path string, tried bool) loadStatusState {
	if readErr != nil {
		return loadStatusState{readErr: readErr.Error()}
	}
	if path != "" && !st.Loading && errors.Is(st.Err, pdf.ErrPassword) {
		return loadStatusState{showPassword: true, wrongPassword: tried}
	}
	if st.Loading {
		return loadStatusState{loading: true}
	}
	if st.Err != nil {
		return loadStatusState{loadErr: st.Err.Error()}
	}
	return loadStatusState{}
}

func (d *demo) loadStatus() {
	// DynamicOn remakes the row only when the shown state changes. Dynamic
	// would also remake it for every keystroke the field writes, which loses
	// the focus and the caret.
	ui.DynamicOn(d.loadState.Get, func(st loadStatusState) {
		switch {
		case st.readErr != "":
			ui.Text(st.readErr).Style(s.Padding(6, chromeInset), s.TextColor(s.Palette.Danger))
		case st.loadErr != "":
			ui.Text(st.loadErr).Style(s.Padding(6, chromeInset), s.TextColor(s.Palette.Danger))
		}
	})
}

// loadingOverlay shows the opening message in the reading area while a
// document loads. It takes no room, so the sidebar and page below do not
// move, and it disappears as soon as the viewer has the document.
func (d *demo) loadingOverlay() {
	ui.Show(func() bool { return d.loadState.Get().loading }, func() {
		ui.Text(locales.OpeningPDF()).Style(
			s.Padding(8, 16), s.Radius(8), s.Background(s.Palette.Surface),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.TextColor(s.Palette.TextMuted))
	})
}

// passwordOverlay centers the password card over the reading area while a
// document waits for its password. It makes no element otherwise, so the pages
// below keep their pointer input.
func (d *demo) passwordOverlay() {
	ui.Show(func() bool { return d.loadState.Get().showPassword }, d.passwordCard)
}

// passwordCard asks for the password of the document being opened, offering to
// remember it for the next time.
func (d *demo) passwordCard() {
	retry := func() { d.openPath(d.path.Peek(), d.password.Peek()) }
	cancel := func() {
		if d.openCancel != nil {
			d.openCancel()
			d.openCancel = nil
		}
		d.path.Set("")
		d.password.Set("")
		d.passwordTried.Set(false)
		d.viewer.Clear()
	}
	ui.Column().Style(
		s.MinWidth(280), s.MaxWidth(360), s.Padding(16), s.Gap(10), s.Radius(12),
		s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Shadow(s.BoxShadow{Y: 12, Blur: 40, Color: s.RGBA(0, 0, 0, 0.25)}),
	).Material(overlayGlass).Label(locales.PasswordRequired()).Children(func() {
		ui.Text(locales.PasswordRequired()).Style(s.FontWeight(s.Semibold))
		ui.Text(locales.PasswordRequiredExplanation()).
			Style(s.TextColor(s.Palette.TextMuted), s.FontSize(13))
		ui.Show(func() bool { return d.loadState.Get().wrongPassword }, func() {
			ui.Text(locales.IncorrectPassword()).Style(s.TextColor(s.Palette.Danger), s.FontSize(12))
		})
		ui.TextInput(d.password).Password(true).Placeholder(locales.PdfPassword()).OnSubmit(retry).
			Label(locales.PdfPassword()).Style(s.Width(s.Fill), s.Height(controlSize)).AutoFocus()
		ui.Checkbox(d.rememberPass, locales.RememberPassword())
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Button(locales.Cancel()).Style(s.Height(controlSize), s.PaddingX(12)).OnClick(cancel)
			ui.PrimaryButton(locales.Unlock()).Style(s.Height(controlSize), s.PaddingX(12)).OnClick(retry)
		})
	})
}
