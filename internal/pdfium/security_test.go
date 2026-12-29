package pdfium

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// testEngine returns the process-wide engine, skipping when the worker has not
// been built: the security tests need PDFium itself, not just adapter logic.
func testEngine(t *testing.T) *Engine {
	t.Helper()
	path := os.Getenv("GOGOPDF_PDFIUM_WORKER")
	if path == "" {
		abs, err := filepath.Abs(filepath.Join("..", "..", "build", workerName(runtime.GOOS)))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(abs); err != nil {
			if os.Getenv("GOGOPDF_REQUIRE_INTEGRATION") == "1" {
				t.Fatalf("PDFium integration requires %s", abs)
			}
			t.Skip("pdfium-worker has not been built")
		}
		path = abs
	}
	engine, err := LoadEngine(path)
	if err != nil {
		t.Fatal(err)
	}
	return engine
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "pdf", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestSaveWithoutSecurity covers the rewrite behind the Files panel's Remove
// password action: the copy PDFium saves must open without a password and allow
// every action, and an unprotected or wrongly opened source must be reported.
func TestSaveWithoutSecurity(t *testing.T) {
	engine := testEngine(t)
	encrypted := fixture(t, "restricted.pdf")
	plain, err := engine.SaveWithoutSecurity(t.Context(), encrypted, "café")
	if err != nil {
		t.Fatalf("SaveWithoutSecurity: %v", err)
	}
	if bytes.Equal(plain, encrypted) {
		t.Fatal("the saved copy is the encrypted input")
	}
	doc, err := engine.OpenBytes(t.Context(), 0, plain, "")
	if err != nil {
		t.Fatalf("the saved copy does not open without a password: %v", err)
	}
	defer engine.Close(doc)
	p := doc.Permissions
	if p.Revision != -1 || p.Protected || p.Restricted() {
		t.Fatalf("the saved copy is still protected: %+v", p)
	}
	if !(p.Print && p.PrintHighQuality && p.Copy && p.AccessibleText &&
		p.Annotate && p.FillForms && p.Assemble && p.Modify) {
		t.Fatalf("the saved copy does not allow every action: %+v", p)
	}
	if _, err := engine.SaveWithoutSecurity(t.Context(), plain, ""); !errors.Is(err, ErrNotProtected) {
		t.Fatalf("saving an unprotected document: %v, want ErrNotProtected", err)
	}
	if _, err := engine.SaveWithoutSecurity(t.Context(), encrypted, "wrong"); !errors.Is(err, ErrPassword) {
		t.Fatalf("saving with a wrong password: %v, want ErrPassword", err)
	}
}
