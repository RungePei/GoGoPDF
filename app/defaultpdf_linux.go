//go:build linux

package main

import (
	"fmt"
	"os/exec"
	"strings"
)

// defaultPDFDesktopFile is the desktop entry MyGo installs for GoGoPDF:
// the lowercased identifier is the desktop file name it gives the app.
const defaultPDFDesktopFile = "gogopdf.desktop"

// checkDefaultPDF asks xdg-mime which desktop entry opens application/pdf.
func checkDefaultPDF() defaultPDFState {
	out, err := exec.Command("xdg-mime", "query", "default", "application/pdf").Output()
	if err != nil {
		return defaultPDFUnsupported
	}
	if strings.EqualFold(strings.TrimSpace(string(out)), defaultPDFDesktopFile) {
		return defaultPDFIsDefault
	}
	return defaultPDFIsNotDefault
}

// requestDefaultPDF makes GoGoPDF the default PDF handler with xdg-mime.
func requestDefaultPDF() error {
	if err := exec.Command("xdg-mime", "default", defaultPDFDesktopFile, "application/pdf").Run(); err != nil {
		return fmt.Errorf("xdg-mime default: %w", err)
	}
	return nil
}
