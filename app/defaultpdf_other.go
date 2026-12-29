//go:build !windows && !darwin && !linux

package main

import "errors"

var errDefaultPDFUnsupported = errors.New("default PDF app is not supported on this platform")

func checkDefaultPDF() defaultPDFState { return defaultPDFUnsupported }

func requestDefaultPDF() error { return errDefaultPDFUnsupported }
