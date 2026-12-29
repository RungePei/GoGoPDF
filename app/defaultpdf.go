package main

import "strings"

// defaultPDFState is what the platform says about the application that
// opens PDF files: whether GoGoPDF is the default, another application is,
// or the platform has no such setting for the app to show.
type defaultPDFState uint8

const (
	defaultPDFUnsupported defaultPDFState = iota
	defaultPDFIsNotDefault
	defaultPDFIsDefault
)

// defaultPDFProgID is the class MyGo's installer writes for the .pdf file
// association in mygo.json: the identifier's letters and dots, a dot, and
// the lowercase extension.
const defaultPDFProgID = "com.gogopdf.viewer.pdf"

// defaultPDFStateForProgID tells whether a Windows file-extension ProgID
// names GoGoPDF's own class.
func defaultPDFStateForProgID(progID string) defaultPDFState {
	if strings.EqualFold(strings.TrimSpace(progID), defaultPDFProgID) {
		return defaultPDFIsDefault
	}
	return defaultPDFIsNotDefault
}
