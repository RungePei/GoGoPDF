package pdf

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// measureInput is one document for the opt-in workload: the bytes the viewer
// receives plus how long acquiring them took, so an open log can separate
// acquisition from PDFium work.
type measureInput struct {
	data []byte
	path string
	read time.Duration
}

// Opt-in headless workload. Run each subtest in a fresh process to measure RSS.
func TestViewerPerformance(t *testing.T) {
	mode := os.Getenv("GOGOPDF_MEASURE")
	if mode != "open" && mode != "gesture" && mode != "burst" && mode != "native" {
		t.Skip("set GOGOPDF_MEASURE to open, gesture, burst, or native")
	}
	// GOGOPDF_MEASURE_PDF selects a real document instead of the built-in
	// fixtures, for opens of large files that are too expensive to generate.
	// It replaces the fixture list entirely.
	if path := os.Getenv("GOGOPDF_MEASURE_PDF"); path != "" {
		t.Run("external", func(t *testing.T) { measureViewer(t, measureExternal(t, path), mode) })
		return
	}
	for _, fixture := range []struct {
		name string
		pdf  func() []byte
	}{
		{"ordinary", func() []byte { return samplePDF(15) }},
		{"mixed", func() []byte {
			data := bytes.Replace(samplePDF(8), []byte("300 430"), []byte("430 300"), 1)
			return bytes.Replace(data, []byte("300 430"), []byte("300 740"), 1)
		}},
		{"scan", performanceScan},
		{"long", func() []byte { return samplePDF(10_000) }},
		{"long-mixed", longMixedPDF},
	} {
		t.Run(fixture.name, func(t *testing.T) { measureViewer(t, measureInput{data: fixture.pdf()}, mode) })
	}
}

// measureExternal prepares a real document instead of a generated fixture.
// Byte sources read the file up front; other sources leave the disk read
// inside the measured load.
func measureExternal(t *testing.T, path string) measureInput {
	t.Helper()
	in := measureInput{path: path}
	source := os.Getenv("GOGOPDF_MEASURE_SOURCE")
	if source != "" && source != "reader" {
		return in
	}
	start := time.Now()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	in.data, in.read = data, time.Since(start)
	return in
}

func measureViewer(t *testing.T, in measureInput, mode string) {
	if mode == "native" {
		measureNativeOpen(t, in.data)
		return
	}
	updates := make(chan func(), 12)
	v := newViewer(func(fn func()) { updates <- fn }, testEngine(t))
	var sourceFile *os.File
	t.Cleanup(func() {
		v.Close()
		<-v.Done()
		if sourceFile != nil {
			sourceFile.Close()
		}
	})
	view := ui.NewTester(func() { v.View() }, 900, 700)
	view.SetScale(2)
	reader := &measuredReader{Reader: bytes.NewReader(in.data)}
	start := time.Now()
	switch os.Getenv("GOGOPDF_MEASURE_SOURCE") {
	case "osfile":
		// Mirrors the application's open path: a real file handed to the
		// viewer as an io.ReaderAt.
		file, err := os.Open(in.path)
		if err != nil {
			t.Fatal(err)
		}
		info, err := file.Stat()
		if err != nil {
			t.Fatal(err)
		}
		sourceFile = file
		v.LoadReaderAt(t.Context(), file, info.Size(), LoadOptions{})
	case "path":
		// The path-backed open: PDFium reads the file in the worker process.
		v.LoadFile(t.Context(), in.path, LoadOptions{})
	case "reader":
		v.LoadReaderAt(t.Context(), reader, int64(len(in.data)), LoadOptions{})
	default:
		v.LoadBytes(t.Context(), in.data, OpenDocument)
	}
	var firstBitmap, complete time.Duration
	await(t, updates, view, func() bool {
		if v.document == 0 {
			return false
		}
		first, last := v.visiblePages()
		allVisible := true
		for page := first; page <= last; page++ {
			if v.cache[page].frame == nil {
				allVisible = false
			} else if firstBitmap == 0 {
				firstBitmap = time.Since(start)
			}
		}
		if !allVisible {
			return false
		}
		complete = time.Since(start)
		if g := v.layout.Geometry; g.Incremental() {
			t.Logf("measure source probes=%d reads=%d bytes=%d", g.Measured(), reader.calls.Load(), reader.total.Load())
		}
		return true
	})
	await(t, updates, view, func() bool { return v.State().Render == RenderReady })
	t.Logf("measure open read=%d first=%d viewport=%d sharp=%d", in.read.Nanoseconds(), firstBitmap.Nanoseconds(), complete.Nanoseconds(), time.Since(start).Nanoseconds())
	clock := time.Now()
	if mode == "gesture" {
		for step := range 12 {
			start = time.Now()
			switch step % 4 {
			case 0:
				view.Pinch(ui.Point{X: 450, Y: 350}, 1.25)
			case 1:
				view.Scroll(ui.Point{X: 450, Y: 350}, 64, 120)
			case 2:
				view.Scroll(ui.Point{X: 450, Y: 350}, -64, -120)
			case 3:
				view.Pinch(ui.Point{X: 450, Y: 350}, 0.8)
			}
			frame := time.Since(start)
			measureGestureFrames(t, updates, view, &clock, func() bool { return v.State().Render == RenderReady })
			t.Logf("measure gesture frame=%d sharp=%d", frame.Nanoseconds(), time.Since(start).Nanoseconds())
		}
	}
	if mode == "burst" {
		var last time.Time
		for step := range 12 {
			if step > 0 {
				measureGestureFrames(t, updates, view, &clock, func() bool { return time.Since(last) >= 8*time.Millisecond })
			}
			last = time.Now()
			view.Pinch(ui.Point{X: 630, Y: 460}, 1.12)
			t.Logf("measure burst frame=%d", time.Since(last).Nanoseconds())
		}
		measureGestureFrames(t, updates, view, &clock, func() bool { return v.State().Render == RenderReady })
		t.Logf("measure burst sharp=%d zoom=%g", time.Since(last).Nanoseconds(), v.zoom)
	}
}

func measureGestureFrames(t *testing.T, updates <-chan func(), view *ui.Tester, clock *time.Time, done func() bool) {
	t.Helper()
	ticker := time.NewTicker(2 * time.Millisecond)
	defer ticker.Stop()
	timeout := time.After(10 * time.Second)
	for {
		now := time.Now()
		view.Advance(now.Sub(*clock))
		*clock = now
		if done() {
			return
		}
		select {
		case update := <-updates:
			update()
			view.Frame()
		case <-ticker.C:
		case <-timeout:
			t.Fatal("PDFium gesture results did not arrive")
		}
	}
}

func TestMeasureGestureFramesAdvancesClockBeforeEarlyReturn(t *testing.T) {
	var c *ui.Context
	view := ui.NewTester(func() { c = ui.Current() }, 20, 20)
	before := c.Now()
	clock := time.Now().Add(-23 * time.Millisecond)
	measureGestureFrames(t, nil, view, &clock, func() bool { return true })
	if elapsed := c.Now().Sub(before); elapsed < 23*time.Millisecond {
		t.Fatalf("tester clock advanced by %v after a slow frame", elapsed)
	}
}

func measureNativeOpen(t *testing.T, data []byte) {
	e, err := testEngine(t)()
	if err != nil {
		t.Fatal(err)
	}
	reader := &measuredReader{Reader: bytes.NewReader(data)}
	// Time the custom open and page count separately from viewer and raster work.
	start := time.Now()
	doc, err := e.OpenReader(t.Context(), 1, reader, int64(len(data)), "", func() {})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("measure native=%d reads=%d bytes=%d", time.Since(start).Nanoseconds(), reader.calls.Load(), reader.total.Load())
	e.Close(doc)
}

type measuredReader struct {
	*bytes.Reader
	calls, total atomic.Int64
}

func (reader *measuredReader) ReadAt(p []byte, off int64) (int, error) {
	n, err := reader.Reader.ReadAt(p, off)
	reader.calls.Add(1)
	reader.total.Add(int64(n))
	return n, err
}

func performanceScan() []byte {
	const width, height = 1400, 1900
	var compressed bytes.Buffer
	writer := zlib.NewWriter(&compressed)
	row := make([]byte, width)
	for y := range height {
		for x := range row {
			value := 234 + (x*17+y*7+x*y%13)%16
			if y > 80 && y < height-80 && y%36 < 8 && x > 60 && x < width-60 && (x/11+y/36)%9 < 6 {
				value -= 170
			}
			row[x] = byte(value)
		}
		_, _ = writer.Write(row)
	}
	_ = writer.Close()
	stream := "q 595 0 0 842 0 0 cm /Scan Do Q\n"
	return encodePDF([]string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Count 1 /Kids [3 0 R] >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /XObject << /Scan 5 0 R >> >> /Contents 4 0 R >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(stream), stream),
		fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceGray /BitsPerComponent 8 /Filter /FlateDecode /Length %d >>\nstream\n%s\nendstream", width, height, compressed.Len(), compressed.Bytes()),
	})
}
