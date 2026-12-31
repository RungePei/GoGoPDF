package main

import (
	"github.com/RungePei/GoGoPDF/locales"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The height the update window gives the release notes: as much text as
// fits, scrolled while there is more.
const updateNotesHeight = 180

// updateButton is the tab strip's update button. It shows once a check
// found a newer version and opens the update window; once the install
// package is downloaded it is the install button, which runs the package.
func (d *demo) updateButton() {
	ui.Show(func() bool { return d.updateLatest.Get() != "" }, func() {
		ui.Button("").
			Label(d.updateButtonLabel).Tooltip(d.updateButtonLabel).
			Style(s.Width(tabToggleSize), s.Height(tabToggleSize), s.Padding(0), s.Shrink(0), designTransition,
				s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Text))).
			Children(func() {
				ui.Show(func() bool { return d.updatePhase.Get() == updatePhaseDownloaded },
					func() { toolbarIcon(iconPackageCheck) },
					func() { toolbarIcon(iconDownload) })
			}).
			OnClick(func() {
				if d.updatePhase.Peek() == updatePhaseDownloaded {
					d.installUpdate()
					return
				}
				d.updateOpen.Set(true)
			})
	})
}

// updateButtonLabel names what the tab strip's update button does: open the
// update window, or run the downloaded install package.
func (d *demo) updateButtonLabel() string {
	if d.updatePhase.Get() == updatePhaseDownloaded {
		return locales.UpdateInstall()
	}
	return locales.UpdateUpgrade()
}

// updateDialog is the update window: what the app runs now, what the newest
// release is and its notes, with the controls of the download's phase.
func (d *demo) updateDialog() {
	ui.Dialog(d.updateOpen, func(panel ui.Element) {
		panel.Style(s.MinWidth(420), s.MaxWidth(560), s.Gap(14)).Material(overlayGlass)
		ui.Text(locales.SoftwareUpdate()).Style(s.FontWeight(s.Semibold))
		overlayDivider()
		ui.Show(func() bool { return d.updateLatest.Get() == "" }, func() {
			ui.Text(func() string {
				if d.updateChecking.Get() {
					return locales.UpdateChecking()
				}
				return d.updateNote.Get()
			})
		})
		ui.Show(func() bool { return d.updateLatest.Get() != "" }, func() {
			settingsRow(func() string { return locales.UpdateCurrentVersion() }, nil, func() {
				ui.Text(currentVersion)
			})
			settingsRow(func() string { return locales.UpdateLatestVersion() }, nil, func() {
				ui.Text(d.updateLatest)
			})
			ui.Text(locales.UpdateChangelog()).Style(s.FontWeight(s.Semibold))
			ui.ScrollView().Style(s.Width(s.Fill), s.Height(updateNotesHeight), s.Radius(radiusControl),
				s.Padding(space2), s.Background(s.Palette.Surface)).Children(func() {
				ui.Text(d.updateNotes).Style(s.Width(s.Fill))
			})
		})
		ui.Show(func() bool { return d.updatePhase.Get() == updatePhaseDownloading }, func() {
			ui.ProgressBar(d.updateProgress).Style(s.Width(s.Fill))
			ui.Text(locales.UpdateDownloading())
		})
		ui.Show(func() bool { return d.updateNote.Get() != "" && d.updateLatest.Get() != "" }, func() {
			ui.Text(d.updateNote)
		})
		d.updateActions()
	})
}

// updateActions are the window's buttons: the downloads before one is done,
// the install button after, and the button that closes the window in every
// phase. A release with no install package for this system opens its release
// page instead of downloading.
func (d *demo) updateActions() {
	ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(space1)).Children(func() {
		ui.Show(func() bool { return d.updateLatest.Get() == "" }, func() {
			d.updateCloseButton(true)
		})
		ui.Show(func() bool { return d.updateLatest.Get() != "" && d.updatePhase.Get() == updatePhaseDownloading }, func() {
			d.updateCloseButton(true)
		})
		ui.Show(func() bool { return d.updatePhase.Get() == updatePhaseDownloaded }, func() {
			d.updateCloseButton(false)
			ui.PrimaryButton(locales.UpdateInstall()).OnClick(d.installUpdate)
		})
		ui.Show(func() bool {
			phase := d.updatePhase.Get()
			return d.updateLatest.Get() != "" && (phase == updatePhaseIdle || phase == updatePhaseFailed)
		}, func() {
			d.updateCloseButton(false)
			ui.Show(func() bool { return d.updateAsset.Get().Name != "" }, func() {
				ui.Button(locales.UpdateDownloadBackground()).OnClick(func() { d.startUpdateDownload(true) })
				ui.PrimaryButton(locales.UpdateDownload()).OnClick(func() { d.startUpdateDownload(false) })
			}, func() {
				ui.Button(locales.UpdateOpenRelease()).OnClick(func() { d.startUpdateDownload(false) })
			})
		})
	})
}

// updateCloseButton closes the window. When it is the only action, Close is
// the accent primary button so it follows the app's accent configuration;
// beside a download or install action, Later stays a secondary button so the
// row keeps one primary action.
func (d *demo) updateCloseButton(primary bool) {
	close := func() { d.updateOpen.Set(false) }
	if primary {
		ui.PrimaryButton(locales.Close()).OnClick(close)
		return
	}
	ui.Button(locales.UpdateLater()).OnClick(close)
}
