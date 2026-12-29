package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/RungePei/GoGoPDF/internal/pdfium"
	"github.com/RungePei/GoGoPDF/locales"
	"github.com/RungePei/GoGoPDF/pdf"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// passwordKey names the stored password of path. The absolute path is
// normalized so that the same file reached through different spellings shares
// one secret, then hashed: the key stays short and the file name does not
// travel in it.
func passwordKey(path string) string {
	clean := filepath.Clean(path)
	if abs, err := filepath.Abs(clean); err == nil {
		clean = abs
	}
	sum := sha256.Sum256([]byte(strings.ToLower(clean)))
	return "pdf-password:" + hex.EncodeToString(sum[:])
}

// rememberedPassword returns the password stored for path. A platform without
// a credential store, or an item that cannot be read, means the card asks: it
// does not stop the file from opening.
func rememberedPassword(path string) (string, bool) {
	if path == "" {
		return "", false
	}
	value, err := mygo.Secrets.Get(passwordKey(path))
	if err != nil || len(value) == 0 {
		return "", false
	}
	return string(value), true
}

// rememberPassword stores password for path. Errors are ignored: a platform
// without a credential store simply remembers nothing.
func rememberPassword(path, password string) {
	if path == "" || password == "" {
		return
	}
	_ = mygo.Secrets.Set(passwordKey(path), []byte(password))
}

// forgetPassword removes the password stored for path. Deleting a password
// that was never stored is not an error.
func forgetPassword(path string) {
	if path == "" {
		return
	}
	_ = mygo.Secrets.Delete(passwordKey(path))
}

// keepPassword stores the password that just unlocked the document at path, or
// forgets the one stored for it, as the card's check box asked. A document that
// opened with a remembered password carries no password here, so its secret
// stays as it was.
func (d *demo) keepPassword() {
	path, password := d.path.Peek(), d.password.Peek()
	if path == "" || password == "" {
		return
	}
	if d.rememberPass.Peek() {
		d.savedPasswords.Add(path)
		go rememberPassword(path, password)
		return
	}
	d.forgetSavedPassword(path)
}

// permissionSummary names what p forbids, in a fixed order, or returns "" when
// every action is allowed. Permission bits that only qualify another bit are
// folded into it, so a typical restriction names a handful of actions instead
// of every flag: a faithful digital copy says nothing once printing is denied
// outright, accessibility extraction is the assistive form of copying, and the
// spec makes annotations and form filling one permission group.
func permissionSummary(p pdf.Permissions) string {
	// An unprotected document, and a viewer without one, forbids nothing.
	if !p.Protected {
		return ""
	}
	var missing []string
	for _, permission := range []struct {
		allowed bool
		what    string
	}{
		{p.Print, locales.RestrictionPrinting()},
		{!p.Print || p.PrintHighQuality, locales.RestrictionHighQualityPrinting()},
		{p.Copy && p.AccessibleText, locales.RestrictionCopyingText()},
		{p.Annotate && p.FillForms, locales.RestrictionAnnotations()},
		{p.Assemble, locales.RestrictionPageAssembly()},
		{p.Modify, locales.RestrictionContentModification()},
	} {
		if !permission.allowed {
			missing = append(missing, permission.what)
		}
	}
	switch len(missing) {
	case 0:
		return ""
	case 1:
		return locales.PermissionsSummary(missing[0])
	default:
		joined := missing[0]
		for _, what := range missing[1 : len(missing)-1] {
			joined = locales.PermissionsJoin(joined, what)
		}
		return locales.PermissionsSummary(locales.PermissionsFinalJoin(joined, missing[len(missing)-1]))
	}
}

// permissionNotice is the bar above the reading area that names what the open
// document does not allow. It takes no room while every action is allowed and
// stays out of the way otherwise: it is muted rather than alarming and the
// user can close it. Closing covers the document on display; opening another
// one brings the bar back.
func (d *demo) permissionNotice() {
	ui.Show(func() bool {
		st := d.status.Get()
		return st.DisplayedGeneration != 0 && st.DisplayedGeneration != d.noticeClosed.Get() &&
			permissionSummary(st.Permissions) != ""
	}, func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Padding(4, chromeInset), s.Background(s.Palette.Surface)).
			Label(locales.DocumentPermissions()).
			Children(func() {
				ui.Text(func() string { return permissionSummary(d.status.Get().Permissions) }).
					Style(s.Grow(1), s.MinWidth(0), s.TextColor(s.Palette.TextMuted), s.FontSize(12))
				ui.Button("").Label(locales.Dismiss()).Tooltip(locales.Dismiss()).
					Style(s.Width(controlSize), s.Height(controlSize), s.Padding(0)).
					OnClick(func() { d.noticeClosed.Set(d.status.Peek().DisplayedGeneration) }).
					Children(func() { iconElement(iconX, iconAction) })
			})
		ui.Divider()
	})
}

// askRemovePassword opens the confirmation for rewriting a file without its
// security handler. The remembered password, if any, fills the field before
// the user types, so an already unlocked file asks for nothing.
func (d *demo) askRemovePassword(path string) {
	d.removeErr.Set("")
	d.removeBusy.Set(false)
	d.removePassword.Set("")
	d.removeAsk.Set(path)
	window := d.window
	go func() {
		password, ok := rememberedPassword(path)
		if !ok {
			return
		}
		window.Update(func() {
			if d.removeAsk.Peek() == path && d.removePassword.Peek() == "" {
				d.removePassword.Set(password)
			}
		})
	}()
}

// removeDialog asks for the password of a PDF and rewrites it without
// encryption when the user confirms.
func (d *demo) removeDialog() {
	ui.DialogFor(d.removeAsk, func(path string, panel ui.Element) {
		panel.Material(overlayGlass)
		ui.Text(locales.RemovePasswordTitle()).Style(s.FontWeight(s.Bold))
		ui.Text(locales.RemovePasswordExplanation()).
			Style(s.TextColor(s.Palette.TextMuted), s.FontSize(13))
		ui.Text(filepath.Base(path)).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontWeight(s.Semibold))
		ui.Text(locales.RemovePasswordHint()).
			Style(s.TextColor(s.Palette.TextMuted), s.FontSize(12))
		ui.TextInput(d.removePassword).Password(true).Placeholder(locales.PdfPassword()).
			OnSubmit(func() { d.startRemove(path) }).Label(locales.PdfPassword()).
			Style(s.Height(controlSize)).AutoFocus()
		ui.Show(func() bool { return d.removeErr.Get() != "" }, func() {
			ui.Text(func() string { return d.removeErr.Get() }).
				Style(s.TextColor(s.Palette.Danger), s.FontSize(12))
		})
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Button(locales.Cancel()).Style(s.Height(controlSize), s.PaddingX(12)).
				Disabled(func() bool { return d.removeBusy.Get() }).
				OnClick(func() { d.removeAsk.Set("") })
			ui.Button(locales.Remove()).Style(s.Height(controlSize), s.PaddingX(12), s.TextColor(s.Palette.Danger)).
				Disabled(func() bool { return d.removeBusy.Get() }).
				OnClick(func() { d.startRemove(path) })
		})
	})
}

// startRemove rewrites path without its security handler in the background,
// then reopens it when it is the displayed document.
func (d *demo) startRemove(path string) {
	if path == "" || d.removeBusy.Peek() {
		return
	}
	password := d.removePassword.Peek()
	d.removeBusy.Set(true)
	d.removeErr.Set("")
	ctx, window := d.ctx, d.window
	go func() {
		plain, err := decryptWithoutPassword(ctx, path, password)
		cleared := false
		if err == nil {
			// The displayed document borrows path through a reader handle, and
			// Windows will not let a rename replace a file held open without
			// delete sharing. With the new bytes in hand, release the document
			// first; the window thread then runs the replacement below.
			done := make(chan struct{})
			window.Update(func() {
				if d.path.Peek() == path {
					d.viewer.Clear()
					cleared = true
				}
				close(done)
			})
			<-done
			err = replaceFile(path, plain)
		}
		window.Update(func() {
			d.removeBusy.Set(false)
			if err != nil {
				d.removeErr.Set(removeMessage(err))
				if cleared {
					d.reloadPath(path)
				}
				return
			}
			d.removeAsk.Set("")
			d.removePassword.Set("")
			d.forgetSavedPassword(path)
			if d.path.Peek() == path {
				d.reloadPath(path)
			}
		})
	}()
}

// removeMessage translates a failed removal into what the dialog shows.
func removeMessage(err error) string {
	switch {
	case errors.Is(err, pdf.ErrPassword):
		return locales.PasswordIncorrect()
	case errors.Is(err, pdf.ErrNotProtected):
		return locales.PdfNotProtected()
	default:
		return err.Error()
	}
}

// decryptWithoutPassword reads path and returns the copy PDFium saves without
// its security handler. A wrong password fails here, before the file is
// touched.
func decryptWithoutPassword(ctx context.Context, path, password string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	engine, err := pdfium.LoadEngine(resourceDir())
	if err != nil {
		return nil, err
	}
	return engine.SaveWithoutSecurity(ctx, data, password)
}

// replaceFile writes plain to a temporary file in the same directory and
// replaces path by rename, so a failure leaves the original untouched. After
// the viewer releases a displayed document its reader goroutine closes the
// file a moment later, so a refused rename is retried briefly.
func replaceFile(path string, plain []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".gogopdf-*.pdf")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, writeErr := tmp.Write(plain)
	closeErr := tmp.Close()
	if writeErr == nil {
		writeErr = closeErr
	}
	if writeErr != nil {
		_ = os.Remove(name)
		return writeErr
	}
	for attempt := 0; ; attempt++ {
		err := os.Rename(name, path)
		if err == nil {
			return nil
		}
		if attempt == 100 {
			_ = os.Remove(name)
			return err
		}
		time.Sleep(10 * time.Millisecond)
	}
}
