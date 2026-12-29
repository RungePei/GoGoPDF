package main

import (
	"testing"

	"github.com/RungePei/GoGoPDF/locales"
	"github.com/egoist/mygo/ui"
)

func TestDefaultPDFStateForProgID(t *testing.T) {
	for _, tc := range []struct {
		progID string
		want   defaultPDFState
	}{
		{defaultPDFProgID, defaultPDFIsDefault},
		{"COM.GOGOPDF.VIEWER.PDF", defaultPDFIsDefault},
		{"Acrobat.Document.DC", defaultPDFIsNotDefault},
		{"", defaultPDFIsNotDefault},
	} {
		if got := defaultPDFStateForProgID(tc.progID); got != tc.want {
			t.Errorf("defaultPDFStateForProgID(%q) = %v, want %v", tc.progID, got, tc.want)
		}
	}
}

func TestSettingsDialogShowsDefaultPDFChoice(t *testing.T) {
	d := newDemo()
	d.defaultPDF.Set(defaultPDFIsNotDefault)
	tt := settingsTester(d)
	defer tt.Close()
	openSettingsSection(t, tt, locales.SettingsSystemIntegration())
	for _, text := range []string{
		locales.DefaultPDF(),
		locales.DefaultPDFIsNotDefault(),
		locales.DefaultPDFSet(),
	} {
		if !tt.HasExactText(text) {
			t.Errorf("settings dialog texts %q, want %q", tt.Texts(), text)
		}
	}
	if tt.HasExactText(locales.DefaultPDFIsDefault()) {
		t.Errorf("settings dialog shows the default status before GoGoPDF is default")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, locales.DefaultPDFSet()); !ok {
		t.Errorf("no %q button in %q", locales.DefaultPDFSet(), tt.Texts())
	}
}

func TestSettingsDialogShowsGoGoPDFAsDefaultPDF(t *testing.T) {
	d := newDemo()
	d.defaultPDF.Set(defaultPDFIsDefault)
	tt := settingsTester(d)
	defer tt.Close()
	openSettingsSection(t, tt, locales.SettingsSystemIntegration())
	if !tt.HasExactText(locales.DefaultPDFIsDefault()) {
		t.Errorf("settings dialog texts %q, want %q", tt.Texts(), locales.DefaultPDFIsDefault())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, locales.DefaultPDFSet()); ok {
		t.Errorf("settings dialog offers to set GoGoPDF as default while it is the default")
	}
}

func TestSettingsDialogHidesDefaultPDFRowWhenUnsupported(t *testing.T) {
	d := newDemo()
	tt := settingsTester(d)
	defer tt.Close()
	if tt.HasText(locales.SettingsSystemIntegration()) {
		t.Errorf("settings dialog lists the system integration section on an unsupported platform")
	}
	if tt.HasText(locales.DefaultPDF()) {
		t.Errorf("settings dialog shows the default PDF row on an unsupported platform")
	}
}
