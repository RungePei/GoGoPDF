package pdf

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// writeTestPDF writes data under dir, creating dir first.
func writeTestPDF(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// A path load sends only the path to the worker, so a non-ASCII directory and
// file name must survive the trip and the document must paint like a
// reader-backed one. A refresh from the same path keeps the document.
func TestLoadFileOpensPathBackedDocument(t *testing.T) {
	v, view, updates := newTestView(t, 700, 600)
	path := writeTestPDF(t, filepath.Join(t.TempDir(), "中文 目录"), "样例 文档.pdf", samplePDF(3))
	id := v.LoadFile(t.Context(), path, LoadOptions{})
	await(t, updates, view, func() bool { return v.loadErr != nil || v.cache[0].frame != nil })
	if v.loadErr != nil || v.document != id || len(v.pages) != 3 {
		t.Fatalf("path open failed: %+v", v.State())
	}
	if v.cache[0].frame == nil {
		t.Fatal("the path-backed document painted no page")
	}
	refresh := v.LoadFile(t.Context(), path, LoadOptions{Mode: RefreshDocument})
	await(t, updates, view, func() bool { return v.loadErr != nil || (v.document == refresh && !v.State().Loading) })
	if v.loadErr != nil || v.document != refresh || v.State().Page != 1 || len(v.pages) != 3 {
		t.Fatalf("refresh lost the path-backed document: %+v", v.State())
	}
	// PDFium holds the file through the document; close it before the temporary
	// directory is removed, or Windows refuses the unlink.
	closeTestViewer(v, updates)
}

// A canceled request is rejected before the worker sees it, and a path that is
// not a readable PDF fails without replacing the displayed document.
func TestLoadFileCancellationAndFailures(t *testing.T) {
	v, view, updates := newTestView(t, 700, 600)
	dir := t.TempDir()
	path := writeTestPDF(t, dir, "sample.pdf", samplePDF(2))
	id := v.LoadFile(t.Context(), path, LoadOptions{})
	await(t, updates, view, func() bool { return !v.State().Loading })
	if v.document != id {
		t.Fatalf("path open failed: %+v", v.State())
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if generation := v.LoadFile(ctx, path, LoadOptions{Mode: RefreshDocument}); generation != 0 {
		t.Fatalf("canceled request returned generation %d", generation)
	}
	for _, tc := range []struct {
		name string
		path string
		want error
	}{
		{"missing", filepath.Join(dir, "missing.pdf"), ErrInvalidPDF},
		{"directory", dir, ErrInvalidPDF},
	} {
		t.Run(tc.name, func(t *testing.T) {
			generation := v.LoadFile(t.Context(), tc.path, LoadOptions{Mode: RefreshDocument})
			await(t, updates, view, func() bool { return !v.State().Loading })
			if generation == 0 || !errors.Is(v.loadErr, tc.want) || v.document != id {
				t.Fatalf("failed path refresh changed document or lost error: %+v", v.State())
			}
		})
	}
	closeTestViewer(v, updates)
}

// A path larger than MaxPDFBytes is rejected from the file size alone, before
// PDFium opens it. The file is sparse, so the test costs no data.
func TestLoadFileRejectsOversizePath(t *testing.T) {
	v, view, updates := newTestView(t, 700, 600)
	path := filepath.Join(t.TempDir(), "oversize.pdf")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	err = file.Truncate(MaxPDFBytes + 1)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		t.Skipf("cannot create a sparse over-limit file: %v", err)
	}
	id := v.LoadFile(t.Context(), path, LoadOptions{})
	await(t, updates, view, func() bool { return !v.State().Loading })
	if id == 0 || !errors.Is(v.loadErr, ErrLimit) || v.document != 0 {
		t.Fatalf("oversize path returned %+v", v.State())
	}
}

// PDFium reports a missing password for a path document the same way it does
// for bytes, so the application's retry shows the password error first and
// then opens the document once a password arrives.
func TestLoadFilePathPasswordRetry(t *testing.T) {
	v, view, updates := newTestView(t, 700, 600)
	data, err := os.ReadFile("testdata/restricted.pdf")
	if err != nil {
		t.Fatal(err)
	}
	path := writeTestPDF(t, t.TempDir(), "restricted.pdf", data)
	if id := v.LoadFile(t.Context(), path, LoadOptions{}); id == 0 {
		t.Fatal("path load was rejected")
	}
	await(t, updates, view, func() bool { return !v.State().Loading })
	if !errors.Is(v.loadErr, ErrPassword) || v.document != 0 {
		t.Fatalf("missing password was not reported: %+v", v.State())
	}
	id := v.LoadFile(t.Context(), path, LoadOptions{Password: "fixture-owner"})
	await(t, updates, view, func() bool { return v.loadErr != nil || v.document == id })
	if v.loadErr != nil || v.document != id || v.State().PageCount == 0 {
		t.Fatalf("password retry did not open the document: %+v", v.State())
	}
	closeTestViewer(v, updates)
}
