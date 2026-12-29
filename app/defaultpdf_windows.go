//go:build windows

package main

import (
	"fmt"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	// Windows keeps the user's choice for a file extension under FileExts.
	// Recent versions also mirror it in UserChoiceLatest, whose ProgId is a
	// subkey.
	defaultPDFUserChoice       = `Software\Microsoft\Windows\CurrentVersion\Explorer\FileExts\.pdf\UserChoice`
	defaultPDFUserChoiceLatest = `Software\Microsoft\Windows\CurrentVersion\Explorer\FileExts\.pdf\UserChoiceLatest\ProgId`
)

// defaultPDFProgIDAt reads the ProgId value under path. Both layouts put
// the value under the name ProgId; an empty name catches the default value.
func defaultPDFProgIDAt(path string) string {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	for _, name := range []string{"ProgId", ""} {
		if value, _, err := k.GetStringValue(name); err == nil && value != "" {
			return value
		}
	}
	return ""
}

// checkDefaultPDF reports whether GoGoPDF is the user's default PDF app.
// No choice is "not default": the question is whether the user chose
// GoGoPDF, not whether some handler exists.
func checkDefaultPDF() defaultPDFState {
	for _, path := range []string{defaultPDFUserChoiceLatest, defaultPDFUserChoice} {
		if defaultPDFStateForProgID(defaultPDFProgIDAt(path)) == defaultPDFIsDefault {
			return defaultPDFIsDefault
		}
	}
	return defaultPDFIsNotDefault
}

// defaultPDFSettingsPage opens Windows Settings at GoGoPDF's entry in
// Default apps. Windows does not let an application make itself the default
// handler, so the user confirms the choice on this page.
const defaultPDFSettingsPage = "ms-settings:defaultapps?registeredAppUser=GoGoPDF"

// requestDefaultPDF opens Windows Settings at GoGoPDF's default-app entry.
func requestDefaultPDF() error {
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	page, err := windows.UTF16PtrFromString(defaultPDFSettingsPage)
	if err != nil {
		return err
	}
	if err := windows.ShellExecute(0, verb, page, nil, nil, windows.SW_SHOWNORMAL); err != nil {
		return fmt.Errorf("open default apps settings: %w", err)
	}
	return nil
}
