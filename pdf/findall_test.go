package pdf

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
)

// collectFind returns a callback that accumulates the matches of a scan across
// its snapshots, so that a test can consult the whole list once it is done.
func collectFind(results *FindResults, matches *[]FindMatch) func(FindResults) {
	return func(r FindResults) {
		*results = r
		*matches = append(*matches, r.Matches...)
	}
}

// TestFindAllListsMatchesWithContext covers the whole scan: every match of the
// query in page order, the text around each one, and navigation to a row.
func TestFindAllListsMatchesWithContext(t *testing.T) {
	v, view, updates := newTestView(t, 900, 700)
	id := v.LoadBytes(t.Context(), readingToolPDF(), OpenDocument)
	await(t, updates, view, func() bool { return v.document == id })
	var results FindResults
	var matches []FindMatch
	request := v.FindAll(t.Context(), "needle", FindOptions{}, collectFind(&results, &matches))
	if request == 0 {
		t.Fatal("the scan was not started")
	}
	await(t, updates, view, func() bool { return results.Done })
	if results.Err != nil || results.Truncated || results.RequestGeneration != request || results.DisplayedGeneration != id {
		t.Fatalf("unexpected results: %+v", results)
	}
	if len(results.Matches) != 0 {
		t.Fatalf("the finished snapshot repeats matches: %+v", results.Matches)
	}
	if len(matches) != 3 {
		t.Fatalf("scan found %d matches, want 3: %+v", len(matches), matches)
	}
	pages, texts := []int{1, 1, 2}, []string{"Needle", "needle", "needle"}
	for i, match := range matches {
		if match.Page != pages[i] || match.Text != texts[i] || len(match.boxes) == 0 {
			t.Fatalf("match %d is wrong: %+v", i, match)
		}
	}
	// The text around a match separates it from its neighbours: the second match
	// follows the first on the same line and the line below it holds the third.
	if second := matches[1]; second.Before != "Needle " || !strings.Contains(second.After, "needle") {
		t.Fatalf("match context is wrong: %q %q", second.Before, second.After)
	}
	if !v.GoToMatch(matches[2]) || v.findState.Page != 2 || v.findMatch == nil || v.currentPage() != 1 {
		t.Fatalf("navigation to a match failed: %+v", v.State())
	}
	view.Frame()
	old := matches[0]
	id = v.LoadBytes(t.Context(), samplePDF(3), OpenDocument)
	await(t, updates, view, func() bool { return v.document == id })
	if v.GoToMatch(old) {
		t.Fatal("a match of the replaced document navigated")
	}
}

// TestFindAllRetiresOlderScan checks that a newer scan drops the snapshots of
// the one it replaced instead of mixing two result lists.
func TestFindAllRetiresOlderScan(t *testing.T) {
	v, view, updates := newTestView(t, 900, 700)
	id := v.LoadBytes(t.Context(), samplePDF(6), OpenDocument)
	await(t, updates, view, func() bool { return v.document == id })
	var older FindResults
	olderDone := 0
	var newer FindResults
	var newerMatches []FindMatch
	newerID := uint64(0)
	v.FindAll(t.Context(), "Hello", FindOptions{}, func(r FindResults) {
		older = r
		if r.Done {
			olderDone++
		}
		if newerID == 0 {
			newerID = v.FindAll(t.Context(), "Hello PDF", FindOptions{}, collectFind(&newer, &newerMatches))
		}
	})
	await(t, updates, view, func() bool { return newer.Done })
	if newerID == 0 || newer.RequestGeneration != newerID || newer.Err != nil {
		t.Fatalf("unexpected second scan: %+v", newer)
	}
	if len(newerMatches) != 6 {
		t.Fatalf("second scan found %d matches, want 6", len(newerMatches))
	}
	if olderDone != 0 || older.RequestGeneration == newerID {
		t.Fatalf("the replaced scan delivered again: %+v", older)
	}
}

// TestFindAllCancellation checks that a scan whose context is retired reports
// how it ended instead of never finishing.
func TestFindAllCancellation(t *testing.T) {
	v, view, updates := newTestView(t, 900, 700)
	id := v.LoadBytes(t.Context(), samplePDF(4), OpenDocument)
	await(t, updates, view, func() bool { return v.document == id })
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var results FindResults
	request := v.FindAll(ctx, "Hello", FindOptions{}, func(r FindResults) {
		if !r.Done {
			cancel()
		}
		results = r
	})
	await(t, updates, view, func() bool { return results.Done })
	if request == 0 || results.RequestGeneration != request {
		t.Fatalf("cancellation lost the request: %+v", results)
	}
	if !errors.Is(results.Err, context.Canceled) {
		t.Fatalf("cancellation was not reported: %+v", results)
	}
}

// TestFindAllLeavesContextEmptyWithoutCopyPermission checks that a document
// that forbids copying still lists its matches, but without their text.
func TestFindAllLeavesContextEmptyWithoutCopyPermission(t *testing.T) {
	v, view, updates := newTestView(t, 700, 600)
	data, err := os.ReadFile("testdata/restricted.pdf")
	if err != nil {
		t.Fatal(err)
	}
	id := v.LoadBytesWithOptions(t.Context(), data, LoadOptions{Password: "fixture-owner"})
	await(t, updates, view, func() bool { return v.document == id && v.metadata[0].data != nil })
	fields := strings.Fields(v.metadata[0].data.Text)
	if len(v.metadata[0].data.Chars) != 0 || len(fields) == 0 {
		t.Fatalf("fixture permissions changed: %d glyphs of text", len(v.metadata[0].data.Chars))
	}
	var results FindResults
	var matches []FindMatch
	v.FindAll(t.Context(), fields[0], FindOptions{}, collectFind(&results, &matches))
	await(t, updates, view, func() bool { return results.Done })
	if results.Err != nil || len(matches) == 0 {
		t.Fatalf("restricted document scan: %+v", results)
	}
	for _, match := range matches {
		if match.Text != "" || match.Before != "" || match.After != "" {
			t.Fatalf("copy-restricted text was exposed: %+v", match)
		}
	}
}

// TestFindAllMatchCase checks the Match case option: the literal scan matches
// the query's case only, while the default still ignores it.
func TestFindAllMatchCase(t *testing.T) {
	v, view, updates := newTestView(t, 900, 700)
	id := v.LoadBytes(t.Context(), readingToolPDF(), OpenDocument)
	await(t, updates, view, func() bool { return v.document == id })
	var results FindResults
	var matches []FindMatch
	v.FindAll(t.Context(), "needle", FindOptions{MatchCase: true}, collectFind(&results, &matches))
	await(t, updates, view, func() bool { return results.Done })
	if results.Err != nil || len(matches) != 2 {
		t.Fatalf("case-sensitive scan: %v, %d matches", results.Err, len(matches))
	}
	for _, match := range matches {
		if match.Text != "needle" {
			t.Fatalf("case-sensitive scan matched %q", match.Text)
		}
	}
	results, matches = FindResults{}, nil
	v.FindAll(t.Context(), "needle", FindOptions{}, collectFind(&results, &matches))
	await(t, updates, view, func() bool { return results.Done })
	if results.Err != nil || len(matches) != 3 {
		t.Fatalf("default scan: %v, %d matches", results.Err, len(matches))
	}
}

// TestFindAllRegex checks that the Regex option runs the query as a regular
// expression over the page text, ignores case unless MatchCase is set, and
// reports an expression that does not compile.
func TestFindAllRegex(t *testing.T) {
	v, view, updates := newTestView(t, 900, 700)
	id := v.LoadBytes(t.Context(), readingToolPDF(), OpenDocument)
	await(t, updates, view, func() bool { return v.document == id })
	var results FindResults
	var matches []FindMatch
	v.FindAll(t.Context(), "N[a-z]+dle", FindOptions{Regex: true, MatchCase: true}, collectFind(&results, &matches))
	await(t, updates, view, func() bool { return results.Done })
	if results.Err != nil || len(matches) != 1 {
		t.Fatalf("case-sensitive regex: %v, %d matches", results.Err, len(matches))
	}
	if m := matches[0]; m.Page != 1 || m.Text != "Needle" || len(m.boxes) == 0 || m.Before != "" || m.After == "" {
		t.Fatalf("regex match is wrong: %+v", m)
	}
	// Without MatchCase the expression ignores case, like the literal scan.
	results, matches = FindResults{}, nil
	v.FindAll(t.Context(), "N[a-z]+dle", FindOptions{Regex: true}, collectFind(&results, &matches))
	await(t, updates, view, func() bool { return results.Done })
	if results.Err != nil || len(matches) != 3 {
		t.Fatalf("case-insensitive regex: %v, %d matches", results.Err, len(matches))
	}
}

// TestFindAllRejectsInvalidRegex checks that a pattern that does not compile
// reports the error in one finished snapshot instead of starting a scan.
func TestFindAllRejectsInvalidRegex(t *testing.T) {
	v, view, updates := newTestView(t, 900, 700)
	id := v.LoadBytes(t.Context(), readingToolPDF(), OpenDocument)
	await(t, updates, view, func() bool { return v.document == id })
	var results FindResults
	calls := 0
	request := v.FindAll(t.Context(), "(", FindOptions{Regex: true}, func(r FindResults) {
		calls++
		results = r
	})
	if request != 0 || !results.Done || results.Err == nil || calls != 1 {
		t.Fatalf("an invalid expression was not reported: %d %+v %d", request, results, calls)
	}
	view.Frame()
	if calls != 1 {
		t.Fatalf("an invalid expression delivered again: %d calls", calls)
	}
}

// TestFindAllStreamsPagesInOrder checks that a scan reports one page per
// snapshot, in page order, with only the matches that page added.
func TestFindAllStreamsPagesInOrder(t *testing.T) {
	v, view, updates := newTestView(t, 900, 700)
	id := v.LoadBytes(t.Context(), samplePDF(6), OpenDocument)
	await(t, updates, view, func() bool { return v.document == id })
	var snapshots []FindResults
	v.FindAll(t.Context(), "Hello PDF", FindOptions{}, func(r FindResults) {
		snapshots = append(snapshots, r)
	})
	await(t, updates, view, func() bool {
		return len(snapshots) > 0 && snapshots[len(snapshots)-1].Done
	})
	if len(snapshots) != 7 {
		t.Fatalf("got %d snapshots, want six pages and one finish", len(snapshots))
	}
	collected := 0
	for i, snapshot := range snapshots[:6] {
		if snapshot.Done || snapshot.Truncated || snapshot.First != collected || len(snapshot.Matches) != 1 {
			t.Fatalf("snapshot %d is not one page: %+v", i, snapshot)
		}
		if match := snapshot.Matches[0]; match.Page != i+1 {
			t.Fatalf("snapshot %d is page %d, want %d", i, match.Page, i+1)
		}
		collected += len(snapshot.Matches)
	}
	last := snapshots[6]
	if !last.Done || len(last.Matches) != 0 || last.First != collected {
		t.Fatalf("the finish snapshot is wrong: %+v", last)
	}
}
