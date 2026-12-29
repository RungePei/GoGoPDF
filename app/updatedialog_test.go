package main

import (
	"testing"

	"github.com/RungePei/GoGoPDF/locales"
	"github.com/egoist/mygo/ui"
)

// The tab strip's update button shows while a check found a newer version
// and becomes the install button once the package is downloaded.
func TestUpdateButtonShowsUpgradeThenInstall(t *testing.T) {
	d := newDemo()
	tt := ui.NewTester(func() { d.updateButton() }, 120, 60)
	defer tt.Close()
	if _, ok := tt.AccessByRole(ui.RoleButton, locales.UpdateUpgrade()); ok {
		t.Error("the update button shows before a check found a version")
	}

	d.updateLatest.Set("0.2.0")
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, locales.UpdateUpgrade()); !ok {
		t.Fatalf("no upgrade button in %q", tt.Texts())
	}

	d.updatePhase.Set(updatePhaseDownloaded)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, locales.UpdateInstall()); !ok {
		t.Fatalf("no install button in %q after the download", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, locales.UpdateUpgrade()); ok {
		t.Error("the upgrade button stays after the download")
	}
}

// The update window shows the versions and the release's notes, and its
// buttons follow the phase of the download.
func TestUpdateWindowShowsVersionsAndActions(t *testing.T) {
	d := newDemo()
	previousVersion := currentVersion
	currentVersion = func() string { return "0.1.0" }
	defer func() { currentVersion = previousVersion }()

	d.updateLatest.Set("0.2.0")
	d.updateNotes.Set("- Fixes\n- Features")
	d.updateAsset.Set(releaseAsset{Name: "gogopdf-setup-0.2.0-amd64.exe", URL: "https://example.com/setup.exe"})
	d.updateOpen.Set(true)
	tt := ui.NewTester(func() { d.updateDialog() }, 560, 480)
	defer tt.Close()
	for _, text := range []string{
		locales.SoftwareUpdate(),
		locales.UpdateCurrentVersion(),
		"0.1.0",
		locales.UpdateLatestVersion(),
		"0.2.0",
		locales.UpdateChangelog(),
		"- Fixes",
		locales.UpdateDownload(),
		locales.UpdateDownloadBackground(),
		locales.UpdateLater(),
	} {
		if !tt.HasText(text) {
			t.Errorf("update window texts %q, want %q", tt.Texts(), text)
		}
	}

	d.updatePhase.Set(updatePhaseDownloaded)
	d.updateNote.Set(locales.UpdateDownloaded())
	tt.Frame()
	if !tt.HasText(locales.UpdateInstall()) {
		t.Errorf("no install button after the download: %q", tt.Texts())
	}
	if tt.HasText(locales.UpdateDownload()) {
		t.Errorf("the download button stays after the download: %q", tt.Texts())
	}
	if !tt.HasText(locales.UpdateDownloaded()) {
		t.Errorf("no ready note after the download: %q", tt.Texts())
	}
}
