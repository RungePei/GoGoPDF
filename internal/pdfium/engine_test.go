package pdfium

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestWorkerName covers the platform executable name: os.Stat does not add the
// .exe suffix Windows needs, so a worker next to the app is missed without it.
func TestWorkerName(t *testing.T) {
	if got := workerName("windows"); got != "pdfium-worker.exe" {
		t.Fatalf("workerName(windows) = %q, want pdfium-worker.exe", got)
	}
	if got := workerName("linux"); got != "pdfium-worker" {
		t.Fatalf("workerName(linux) = %q, want pdfium-worker", got)
	}
}

// TestResolveWorkerDirectory checks that a directory override is searched for
// the worker under this platform's file name.
func TestResolveWorkerDirectory(t *testing.T) {
	dir := t.TempDir()
	want := filepath.Join(dir, workerName(runtime.GOOS))
	if err := os.WriteFile(want, []byte("worker"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := resolveWorker(dir)
	if err != nil {
		t.Fatalf("resolveWorker(%q): %v", dir, err)
	}
	if got != want {
		t.Fatalf("resolveWorker(%q) = %q, want %q", dir, got, want)
	}
}

// TestMain closes the shared pool after the tests so the pdfium-worker
// processes they started exit with the test binary instead of lingering.
func TestMain(m *testing.M) {
	code := m.Run()
	Shutdown()
	os.Exit(code)
}

// TestShutdownIdempotent covers the exit path calling Shutdown without a
// started engine and more than once: both must be safe no-ops.
func TestShutdownIdempotent(t *testing.T) {
	if err := Shutdown(); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if err := Shutdown(); err != nil {
		t.Fatalf("second Shutdown: %v", err)
	}
}

// TestShutdownRestartsPool covers the documented contract that a load after
// Shutdown starts a fresh pool instead of returning the closed one.
func TestShutdownRestartsPool(t *testing.T) {
	testEngine(t) // skips without a built worker
	if err := Shutdown(); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	testEngine(t)
	if err := Shutdown(); err != nil {
		t.Fatalf("Shutdown after restart: %v", err)
	}
}
