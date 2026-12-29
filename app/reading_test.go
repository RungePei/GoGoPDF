package main

import (
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/RungePei/GoGoPDF/pdf"
)

// A file is remembered under its absolute cleaned path, so opening it through
// different spellings finds the one entry.
func TestReadingKeyIsTheAbsoluteCleanPath(t *testing.T) {
	dir := t.TempDir()
	want := filepath.Join(dir, "paper.pdf")
	for _, path := range []string{
		want,
		filepath.Join(dir, "sub", "..", "paper.pdf"),
	} {
		if key := readingKey(path); key != want {
			t.Errorf("readingKey(%q) = %q, want %q", path, key, want)
		}
	}
}

// A file no run has read yet opens at its top.
func TestReadingPositionOfAnUnknownFileIsTheTop(t *testing.T) {
	path := filepath.Join(t.TempDir(), "paper.pdf")
	if got := readingPosition(map[string]savedReading{}, path); got != (pdf.Position{}) {
		t.Errorf("position = %+v, want the top", got)
	}
}

// A stored entry opens the file where it was left.
func TestReadingPositionReadsTheStoredEntry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "paper.pdf")
	readings := map[string]savedReading{readingKey(path): {Page: 4, Fraction: 0.25, Edge: -2}}
	want := pdf.Position{Page: 4, Fraction: 0.25, Edge: -2}
	if got := readingPosition(readings, path); got != want {
		t.Errorf("position = %+v, want %+v", got, want)
	}
}

// The store retires the least recently read files once it holds more than its
// limit, so the preferences file does not grow without end.
func TestTrimReadingsRetiresTheLeastRecentlyRead(t *testing.T) {
	readings := map[string]savedReading{}
	base := time.Unix(0, 0)
	for i := range readingPositionLimit + 2 {
		readings[strconv.Itoa(i)] = savedReading{SavedAt: base.Add(time.Duration(i) * time.Minute)}
	}
	trimReadings(readings)
	if len(readings) != readingPositionLimit {
		t.Fatalf("store holds %d files, want %d", len(readings), readingPositionLimit)
	}
	for _, key := range []string{"0", "1"} {
		if _, ok := readings[key]; ok {
			t.Errorf("retired entry %q is still stored", key)
		}
	}
	if _, ok := readings["2"]; !ok {
		t.Error("trimming retired a file that was read after the oldest ones")
	}
}
