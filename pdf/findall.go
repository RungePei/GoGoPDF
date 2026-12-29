package pdf

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"unicode/utf16"

	"github.com/RungePei/GoGoPDF/internal/pdfium"
)

// maxFindMatches bounds one full-document scan, so that a short query in a long
// document cannot grow the result list without end.
const maxFindMatches = 500

// FindMatch is one match of a full-document scan. Page is one-based. Before,
// Text and After hold the text around the match, or stay empty when the
// document does not permit copying.
type FindMatch struct {
	Page                int
	Before, Text, After string
	owner               *Viewer
	document            uint64
	page, index, count  int
	boxes               []pdfium.Rect
}

// FindOptions controls how a scan matches its query: the literal,
// case-insensitive default, or a Go regular expression.
type FindOptions struct {
	// MatchCase matches the case of the query as typed.
	MatchCase bool
	// Regex reads the query as a Go regular expression.
	Regex bool
}

// FindResults is a snapshot of a full-document scan. First is the index of
// Matches[0] in the whole scan, and Matches holds only the matches the scan
// added since the previous snapshot, so a caller appends each snapshot in
// turn. A finished snapshot carries no match. Done reports that the scan
// finished, and Truncated that it stopped at the match limit.
type FindResults struct {
	RequestGeneration   uint64
	DisplayedGeneration uint64
	Query               string
	Options             FindOptions
	First               int
	Matches             []FindMatch
	Done                bool
	Truncated           bool
	Err                 error
}

// findAllJob scans the displayed document one page per worker step.
type findAllJob struct {
	ctx       context.Context
	id        uint64
	document  uint64
	query     []uint16
	queryText string
	options   FindOptions
	re        *regexp.Regexp
	page      int
	matches   []FindMatch
	truncated bool
	err       error
	apply     func(FindResults)
}

// FindAll schedules a scan of the displayed document and calls onResult on the
// window thread with each snapshot, and once more when the scan is done. A
// newer scan, a load, Clear or Close retires the request. It returns zero if
// the viewer is closed, loading or without a document, the context is already
// canceled or the callback is nil. An invalid query or regular expression
// starts no scan: onResult receives one finished snapshot with the error
// instead.
func (v *Viewer) FindAll(ctx context.Context, query string, options FindOptions, onResult func(FindResults)) uint64 {
	if v.closed || v.cancelLoad != nil || v.document == 0 || ctx.Err() != nil || onResult == nil {
		return 0
	}
	invalid := FindResults{DisplayedGeneration: v.document, Query: query, Options: options, Done: true}
	if invalidFind(query, FindForward) {
		invalid.Err = fmt.Errorf("invalid find query")
		onResult(invalid)
		return 0
	}
	var re *regexp.Regexp
	if options.Regex {
		// PDFium matches literals only, so the expression runs over the page
		// text here instead (see FindAllPageRegex).
		pattern := query
		if !options.MatchCase {
			pattern = "(?i)" + pattern
		}
		compiled, err := regexp.Compile(pattern)
		if err != nil {
			invalid.Err = err
			onResult(invalid)
			return 0
		}
		re = compiled
	}
	v.cancelFindAllRequest()
	ctx, v.cancelFindAll = context.WithCancel(ctx)
	v.findAllID++
	job := &findAllJob{ctx: ctx, id: v.findAllID, document: v.document, apply: onResult,
		query: append(utf16.Encode([]rune(query)), 0), queryText: query, options: options, re: re}
	w := v.worker
	w.mu.Lock()
	w.findAll = job
	w.mu.Unlock()
	w.signal()
	return v.findAllID
}

func (v *Viewer) cancelFindAllRequest() {
	if v.cancelFindAll != nil {
		v.cancelFindAll()
		v.cancelFindAll = nil
	}
}

// CancelFindAll retires the active scan, so that no further snapshot arrives,
// and drops a queued one. The matches already delivered stay with the caller.
func (v *Viewer) CancelFindAll() {
	v.cancelFindAllRequest()
	v.findAllID++
	w := v.worker
	w.mu.Lock()
	w.findAll = nil
	w.mu.Unlock()
}

// GoToMatch navigates to a match from a scan and highlights it. It returns
// false for a match of another viewer or document, or a stale page number.
// Deferred navigation errors appear in State.Err.
func (v *Viewer) GoToMatch(m FindMatch) bool {
	if v.closed || m.owner != v || m.document != v.document || m.page < 0 || m.page >= len(v.pages) || len(m.boxes) == 0 || v.hiddenPage(m.page) {
		return false
	}
	match := &pdfium.Match{Page: m.page, Index: m.index, Count: m.count, Boxes: m.boxes}
	v.findMatch, v.findState.Page = match, m.Page
	v.navigateToWhenSized(m.page, func() { v.revealMatch(match) })
	return true
}

func (v *Viewer) readFindAllStep(e *engine, doc *document, job *findAllJob) {
	if job.ctx.Err() == nil && doc != nil && doc.ID == job.document && !v.advanceFindAll(e, doc, job) {
		return
	}
	w := v.worker
	w.mu.Lock()
	if w.findAll == job {
		w.findAll = nil
	}
	w.mu.Unlock()
	result := FindResults{RequestGeneration: job.id, DisplayedGeneration: job.document, Query: job.queryText,
		Options: job.options, First: len(job.matches), Done: true, Truncated: job.truncated, Err: job.err}
	if err := job.ctx.Err(); err != nil {
		// A retired scan still reports how it ended, so a caller holding the
		// context sees the cancellation instead of a scan that never finishes.
		result.Err = err
		v.publish(func() {
			if v.findAllID == job.id && v.document == job.document {
				job.apply(result)
			}
		})
		return
	}
	v.deliver(job.ctx, func() bool {
		if job.ctx.Err() != nil || v.findAllID != job.id || v.document != job.document {
			return false
		}
		v.cancelFindAllRequest()
		job.apply(result)
		return true
	})
}

// advanceFindAll scans one page and reports whether the scan is done. It waits
// for the window thread to take each snapshot, so a long scan cannot pile
// results up in its queue.
func (v *Viewer) advanceFindAll(e *engine, doc *document, job *findAllJob) bool {
	if job.page >= len(doc.Pages) || len(job.matches) >= maxFindMatches {
		job.truncated = job.truncated || len(job.matches) >= maxFindMatches && job.page < len(doc.Pages)
		return true
	}
	var matches []pdfium.Match
	var err error
	if job.re != nil {
		matches, err = e.FindAllPageRegex(job.ctx, doc, job.page, job.re, maxFindMatches-len(job.matches))
	} else {
		matches, err = e.FindAllPage(job.ctx, doc, job.page, job.query, job.options.MatchCase, maxFindMatches-len(job.matches))
	}
	if err != nil {
		if job.ctx.Err() == nil {
			job.err = err
		}
		return true
	}
	first := len(job.matches)
	for _, m := range matches {
		job.matches = append(job.matches, FindMatch{Page: m.Page + 1, Before: m.Before, Text: m.Text, After: m.After,
			owner: v, document: doc.ID, page: m.Page, index: m.Index, count: m.Count, boxes: m.Boxes})
	}
	job.page++
	if len(matches) > 0 {
		result := FindResults{RequestGeneration: job.id, DisplayedGeneration: job.document, Query: job.queryText,
			Options: job.options, First: first, Matches: slices.Clone(job.matches[first:])}
		if !v.deliver(job.ctx, func() bool {
			if v.findAllID != job.id || v.document != job.document {
				return false
			}
			job.apply(result)
			return true
		}) {
			return true
		}
	}
	return job.page >= len(doc.Pages) || len(job.matches) >= maxFindMatches
}
