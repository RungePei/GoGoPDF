package pdfium

import (
	"context"
	"fmt"
	"strings"

	"github.com/klippa-app/go-pdfium/requests"
)

// Permissions reports what the security handler of an open document allows
// this session. A document without one allows everything: Protected is false
// and every flag is true.
type Permissions struct {
	Protected bool // the document has a security handler
	Revision  int  // the handler's revision, -1 when the document is not protected

	Print            bool // print the document
	PrintHighQuality bool // print a faithful digital copy of it
	Copy             bool // copy or extract text and graphics
	AccessibleText   bool // extract them for accessibility
	Annotate         bool // add or modify text annotations
	FillForms        bool // fill in interactive form fields
	Assemble         bool // insert, rotate or delete pages
	Modify           bool // modify the contents in other ways
}

// Restricted reports whether the document is protected and forbids at least
// one action. An unprotected document is never restricted.
func (p Permissions) Restricted() bool {
	if !p.Protected {
		return false
	}
	return !(p.Print && p.PrintHighQuality && p.Copy && p.AccessibleText &&
		p.Annotate && p.FillForms && p.Assemble && p.Modify)
}

// readPermissions fills doc.Permissions from the open document and keeps the
// text flags the adapter enforces while reading. PDFium reports no permissions
// for a document it cannot inspect, which leaves them denied.
func readPermissions(doc *Document) {
	p := Permissions{Revision: -1}
	if rev, err := doc.inst.FPDF_GetSecurityHandlerRevision(&requests.FPDF_GetSecurityHandlerRevision{Document: doc.handle}); err == nil {
		p.Revision = rev.SecurityHandlerRevision
	}
	p.Protected = p.Revision >= 0
	if perms, err := doc.inst.FPDF_GetDocUserPermissions(&requests.FPDF_GetDocUserPermissions{Document: doc.handle}); err == nil {
		p.Print = perms.PrintDocument
		p.PrintHighQuality = perms.PrintDocumentAsFaithfulDigitalCopy
		p.Copy = perms.CopyOrExtractText
		p.AccessibleText = perms.ExtractTextAndGraphics
		p.Annotate = perms.AddOrModifyTextAnnotations
		p.FillForms = perms.FillInInteractiveFormFields || perms.FillInExistingInteractiveFormFields
		p.Assemble = perms.AssembleDocument
		p.Modify = perms.ModifyContents
		doc.copyAllowed = perms.CopyOrExtractText
		doc.accessible = perms.ExtractTextAndGraphics
	}
	doc.Permissions = p
}

// SaveWithoutSecurity returns data as a PDF without its security handler. It
// opens the bytes with password and writes a copy with PDFium's own save flags,
// so the caller owns the result and the source file is not touched. It returns
// ErrNotProtected for a document that has no security handler.
func (e *Engine) SaveWithoutSecurity(ctx context.Context, data []byte, password string) ([]byte, error) {
	if len(data) == 0 {
		return nil, ErrInvalidPDF
	}
	if len(data) > MaxPDFBytes {
		return nil, ErrLimit
	}
	if strings.ContainsRune(password, 0) {
		return nil, fmt.Errorf("%w: password contains NUL", ErrInvalidPDF)
	}
	doc, err := e.open(ctx, 0, &requests.OpenDocument{File: &data}, password, true)
	if err != nil {
		return nil, err
	}
	defer e.Close(doc)
	if !doc.Permissions.Protected {
		return nil, ErrNotProtected
	}
	// The multi-threaded worker returns the bytes it writes: it rejects a
	// FileWriter, and a FilePath is resolved in the worker process, not here.
	resp, err := doc.inst.FPDF_SaveAsCopy(&requests.FPDF_SaveAsCopy{
		Document: doc.handle,
		Flags:    requests.SaveFlagRemoveSecurity,
	})
	if err != nil {
		return nil, fmt.Errorf("%w: cannot save the document without its password: %v", ErrInvalidPDF, err)
	}
	if resp.FileBytes == nil || len(*resp.FileBytes) == 0 {
		return nil, fmt.Errorf("%w: cannot save the document without its password", ErrInvalidPDF)
	}
	return *resp.FileBytes, nil
}
