//go:build darwin

package main

/*
#cgo LDFLAGS: -framework CoreServices

#include <CoreServices/CoreServices.h>

static int gogopdfIsDefaultPDFHandler(void) {
	CFStringRef handler = LSCopyDefaultRoleHandlerForContentType(CFSTR("com.adobe.pdf"), kLSRolesViewer);
	if (handler == NULL) {
		return 0;
	}
	Boolean equal = CFStringCompare(handler, CFSTR("com.gogopdf.viewer"), 0) == kCFCompareEqualTo;
	CFRelease(handler);
	return equal ? 1 : 0;
}

static OSStatus gogopdfSetDefaultPDFHandler(void) {
	return LSSetDefaultRoleHandlerForContentType(CFSTR("com.adobe.pdf"), kLSRolesViewer, CFSTR("com.gogopdf.viewer"));
}
*/
import "C"

import "fmt"

// checkDefaultPDF reports whether Launch Services names GoGoPDF as the
// handler for PDF files. The identifier is the bundle identifier mygo.json
// gives the app.
func checkDefaultPDF() defaultPDFState {
	if C.gogopdfIsDefaultPDFHandler() != 0 {
		return defaultPDFIsDefault
	}
	return defaultPDFIsNotDefault
}

// requestDefaultPDF makes GoGoPDF the default viewer for PDF files through
// Launch Services.
func requestDefaultPDF() error {
	if status := C.gogopdfSetDefaultPDFHandler(); status != 0 {
		return fmt.Errorf("set default PDF handler: Launch Services status %d", int(status))
	}
	return nil
}
