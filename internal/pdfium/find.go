package pdfium

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
)

type Match struct {
	Page, Index, Count int
	Boxes              []Rect
	// Before, Text and After hold the text around the match, or stay empty
	// when the document does not permit copying.
	Before, Text, After string
}

// Context sizes bound the text read around a match: a few words before it and
// one line after it, so a result list stays cheap to build.
const (
	findContextBefore = 40
	findContextAfter  = 120
	maxContextBytes   = 512
)

// FindPage returns at most one match and releases all page and search handles.
// Start is a character index, or -1 to search backward from the end.
func (e *Engine) FindPage(ctx context.Context, doc *Document, index int, query []uint16, start int, backward bool) (match *Match, err error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	page, err := e.loadPage(doc, index)
	if err != nil {
		return nil, fmt.Errorf("cannot read PDF page %d: %v", index+1, err)
	}
	defer e.closePage(doc, page)
	text, err := e.loadText(doc, page)
	if err != nil {
		return nil, fmt.Errorf("cannot read text on PDF page %d: %v", index+1, err)
	}
	defer e.closeText(doc, text)

	charCount := e.charCount(doc, text)
	if charCount <= 0 || !backward && start >= charCount {
		return nil, ctx.Err()
	}
	if backward && start >= charCount {
		start = -1
	}
	needle := string(utf16.Decode(query))
	searchResp, err := doc.inst.FPDFText_FindStart(&requests.FPDFText_FindStart{TextPage: text, Find: needle, StartIndex: start})
	if err != nil || searchResp.Search == "" {
		return nil, ctx.Err()
	}
	search := searchResp.Search
	defer doc.inst.FPDFText_FindClose(&requests.FPDFText_FindClose{Search: search})
	for ctx.Err() == nil {
		var got bool
		if backward {
			r, err := doc.inst.FPDFText_FindPrev(&requests.FPDFText_FindPrev{Search: search})
			if err != nil {
				break
			}
			got = r.GotMatch
		} else {
			r, err := doc.inst.FPDFText_FindNext(&requests.FPDFText_FindNext{Search: search})
			if err != nil {
				break
			}
			got = r.GotMatch
		}
		if !got {
			break
		}
		idxResp, err := doc.inst.FPDFText_GetSchResultIndex(&requests.FPDFText_GetSchResultIndex{Search: search})
		if err != nil {
			break
		}
		cntResp, err := doc.inst.FPDFText_GetSchCount(&requests.FPDFText_GetSchCount{Search: search})
		if err != nil {
			break
		}
		boxes := e.matchBoxes(ctx, doc, page, text, idxResp.Index, cntResp.Count)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		// PDFium searches the full page, including text outside the crop box.
		if len(boxes) > 0 {
			return &Match{Page: index, Index: idxResp.Index, Count: cntResp.Count, Boxes: boxes}, nil
		}
	}
	return nil, ctx.Err()
}

// FindAllPage returns up to limit matches of query on one page, in page order,
// and fills the text around each where the document permits copying. It
// releases every page and search handle.
func (e *Engine) FindAllPage(ctx context.Context, doc *Document, index int, query []uint16, matchCase bool, limit int) (matches []Match, err error) {
	if limit <= 0 {
		return nil, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	page, err := e.loadPage(doc, index)
	if err != nil {
		return nil, fmt.Errorf("cannot read PDF page %d: %v", index+1, err)
	}
	defer e.closePage(doc, page)
	text, err := e.loadText(doc, page)
	if err != nil {
		return nil, fmt.Errorf("cannot read text on PDF page %d: %v", index+1, err)
	}
	defer e.closeText(doc, text)

	chars := e.charCount(doc, text)
	if chars <= 0 {
		return nil, nil
	}
	needle := string(utf16.Decode(query))
	var flags requests.FPDFText_FindStartFlag
	if matchCase {
		flags = requests.FPDFText_FindStartFlag_MATCHCASE
	}
	searchResp, err := doc.inst.FPDFText_FindStart(&requests.FPDFText_FindStart{TextPage: text, Find: needle, Flags: flags, StartIndex: 0})
	if err != nil || searchResp.Search == "" {
		return nil, ctx.Err()
	}
	search := searchResp.Search
	defer doc.inst.FPDFText_FindClose(&requests.FPDFText_FindClose{Search: search})
	for ctx.Err() == nil && len(matches) < limit {
		found, err := doc.inst.FPDFText_FindNext(&requests.FPDFText_FindNext{Search: search})
		if err != nil || !found.GotMatch {
			break
		}
		idxResp, err := doc.inst.FPDFText_GetSchResultIndex(&requests.FPDFText_GetSchResultIndex{Search: search})
		if err != nil {
			break
		}
		cntResp, err := doc.inst.FPDFText_GetSchCount(&requests.FPDFText_GetSchCount{Search: search})
		if err != nil {
			break
		}
		boxes := e.matchBoxes(ctx, doc, page, text, idxResp.Index, cntResp.Count)
		// PDFium searches the full page, including text outside the crop box.
		if len(boxes) == 0 {
			continue
		}
		match := Match{Page: index, Index: idxResp.Index, Count: cntResp.Count, Boxes: boxes}
		if doc.copyAllowed {
			match.Before, match.Text, match.After = e.contextText(doc, text, idxResp.Index, cntResp.Count, chars)
		}
		matches = append(matches, match)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return matches, nil
}

// FindAllPageRegex returns up to limit matches of pattern on one page, in page
// order, and fills the text around each where the document permits copying.
// PDFium searches literals only, so the expression runs over the page text that
// FPDFText_GetText returns, and every match maps back to the character indices
// that select its rectangles.
func (e *Engine) FindAllPageRegex(ctx context.Context, doc *Document, index int, pattern *regexp.Regexp, limit int) (matches []Match, err error) {
	if limit <= 0 {
		return nil, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	page, err := e.loadPage(doc, index)
	if err != nil {
		return nil, fmt.Errorf("cannot read PDF page %d: %v", index+1, err)
	}
	defer e.closePage(doc, page)
	text, err := e.loadText(doc, page)
	if err != nil {
		return nil, fmt.Errorf("cannot read text on PDF page %d: %v", index+1, err)
	}
	defer e.closeText(doc, text)

	chars := e.charCount(doc, text)
	if chars <= 0 {
		return nil, nil
	}
	pageText := e.readText(doc, text, 0, min(chars, maxPageChars), 0)
	if pageText == "" {
		return nil, nil
	}
	// The expression runs over the text index space FPDFText_GetText uses, and
	// the boxes need the character index space (see charIndex).
	units, at, offset := utf16Units(pageText), 0, 0
	for _, span := range pattern.FindAllStringIndex(pageText, limit) {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if span[0] < at {
			continue
		}
		first := offset + utf16Units(pageText[at:span[0]])
		at, offset = span[1], first+utf16Units(pageText[span[0]:span[1]])
		if offset == first {
			// An expression that matches no character has no box to show.
			continue
		}
		start, ok := e.charIndex(doc, text, first)
		if !ok {
			continue
		}
		end, ok := e.charIndex(doc, text, offset-1)
		if !ok || end < start {
			continue
		}
		boxes := e.matchBoxes(ctx, doc, page, text, start, end-start+1)
		// PDFium searches the full page, including text outside the crop box.
		if len(boxes) == 0 {
			continue
		}
		match := Match{Page: index, Index: start, Count: end - start + 1, Boxes: boxes}
		if doc.copyAllowed {
			match.Before, match.Text, match.After = e.contextText(doc, text, first, offset-first, units)
		}
		matches = append(matches, match)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return matches, nil
}

// contextText reads the text around one match: a few words before it and one
// line after it, so a result list shows where the match is. The parts keep the
// space that joins them to the match, and mark a cut with an ellipsis.
func (e *Engine) contextText(doc *Document, text references.FPDF_TEXTPAGE, index, count, chars int) (before, mid, after string) {
	if start := max(0, index-findContextBefore); start < index {
		before = strings.TrimLeft(collapseSpace(e.readText(doc, text, start, index-start, maxContextBytes)), " ")
		if before != "" && start > 0 {
			before = "…" + before
		}
	}
	mid = strings.TrimSpace(collapseSpace(e.readText(doc, text, index, count, maxContextBytes)))
	if end := min(chars, index+count+findContextAfter); index+count < end {
		after = strings.TrimRight(collapseSpace(e.readText(doc, text, index+count, end-index-count, maxContextBytes)), " ")
		if after != "" && end < chars {
			after += "…"
		}
	}
	return before, mid, after
}

// collapseSpace replaces every run of whitespace with one space, so page text
// reads as one line. A run at either end stays as one space: it separates the
// text from the match beside it.
func collapseSpace(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	space := false
	for _, r := range s {
		if unicode.IsSpace(r) {
			space = true
			continue
		}
		if space {
			b.WriteByte(' ')
			space = false
		}
		b.WriteRune(r)
	}
	if space {
		b.WriteByte(' ')
	}
	return b.String()
}

// utf16Units returns the length of s in UTF-16 code units, the index space of
// the text FPDFText_GetText returns.
func utf16Units(s string) int {
	units := 0
	for _, r := range s {
		units += utf16.RuneLen(r)
	}
	return units
}

// charIndex converts an index of the page text into the character index that
// selects rectangles, or reports that the text holds no such character.
func (e *Engine) charIndex(doc *Document, text references.FPDF_TEXTPAGE, textIndex int) (int, bool) {
	resp, err := doc.inst.FPDFText_GetCharIndexFromTextIndex(&requests.FPDFText_GetCharIndexFromTextIndex{TextPage: text, NTextIndex: textIndex})
	if err != nil || resp.CharIndex < 0 {
		return 0, false
	}
	return resp.CharIndex, true
}

func (e *Engine) matchBoxes(ctx context.Context, doc *Document, page references.FPDF_PAGE, text references.FPDF_TEXTPAGE, first, count int) []Rect {
	var boxes []Rect
	countResp, err := doc.inst.FPDFText_CountRects(&requests.FPDFText_CountRects{TextPage: text, StartIndex: first, Count: count})
	if err != nil {
		return nil
	}
	for i := range countResp.Count {
		if ctx.Err() != nil || len(boxes) == 256 {
			break
		}
		r, err := doc.inst.FPDFText_GetRect(&requests.FPDFText_GetRect{TextPage: text, Index: i})
		if err == nil {
			box := e.normalizedRect(doc, page, r.Left, r.Top, r.Right, r.Bottom)
			if box.W > 0 && box.H > 0 {
				boxes = append(boxes, box)
			}
		}
	}
	return boxes
}
