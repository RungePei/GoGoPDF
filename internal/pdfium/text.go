package pdfium

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/RungePei/GoGoPDF/internal/render"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
)

const (
	maxPageChars = 50_000
	maxPageLinks = 1024
	maxURL       = 8192
)

type pdfRect struct{ left, top, right, bottom float32 }

type Rect struct{ X, Y, W, H float32 }

type Point struct{ X, Y float32 }

func (r Rect) Contains(x, y float32) bool {
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

type Link struct {
	Bounds Rect
	Page   int
	Target Destination
	URL    string
	Label  string
}

func (link Link) Bytes() int { return 96 + len(link.URL) + len(link.Label) }

// SelectionBox holds the font bounds and inline axis used for highlighting.
type SelectionBox struct {
	Rect
	Vertical bool
}

type Geometry struct {
	Chars     []Rect
	Selection []SelectionBox
	Links     []Link
	Text      string
}

const selectionBoxBytes = 20

func (g *Geometry) textBytes() int {
	return 16*cap(g.Chars) + selectionBoxBytes*cap(g.Selection) + len(g.Text)
}

func (g *Geometry) Bytes() int {
	bytes := g.textBytes()
	for _, link := range g.Links {
		bytes += link.Bytes()
	}
	return bytes
}

func (e *Engine) loadPage(doc *Document, index int) (references.FPDF_PAGE, error) {
	resp, err := doc.inst.FPDF_LoadPage(&requests.FPDF_LoadPage{Document: doc.handle, Index: index})
	if err != nil {
		return "", err
	}
	return resp.Page, nil
}

func (e *Engine) closePage(doc *Document, page references.FPDF_PAGE) {
	doc.inst.FPDF_ClosePage(&requests.FPDF_ClosePage{Page: page})
}

func (e *Engine) loadText(doc *Document, page references.FPDF_PAGE) (references.FPDF_TEXTPAGE, error) {
	resp, err := doc.inst.FPDFText_LoadPage(&requests.FPDFText_LoadPage{Page: requests.Page{ByReference: &page}})
	if err != nil {
		return "", err
	}
	return resp.TextPage, nil
}

func (e *Engine) closeText(doc *Document, text references.FPDF_TEXTPAGE) {
	doc.inst.FPDFText_ClosePage(&requests.FPDFText_ClosePage{TextPage: text})
}

func (e *Engine) charCount(doc *Document, text references.FPDF_TEXTPAGE) int {
	resp, err := doc.inst.FPDFText_CountChars(&requests.FPDFText_CountChars{TextPage: text})
	if err != nil {
		return 0
	}
	return resp.Count
}

func (e *Engine) ReadGeometry(ctx context.Context, doc *Document, index int) (geometry *Geometry, err error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	page, err := e.loadPage(doc, index)
	if err != nil {
		return nil, fmt.Errorf("cannot read PDF page %d: %v", index+1, err)
	}
	defer e.closePage(doc, page)
	f := &Geometry{}
	f.Links = e.annotations(ctx, doc, page)
	text, textErr := e.loadText(doc, page)
	if textErr == nil {
		defer e.closeText(doc, text)
		if doc.copyAllowed {
			f.Chars = e.characterBoxes(ctx, doc, page, text)
		}
		f.Links = e.webLinks(ctx, doc, page, text, f.Links)
		if doc.accessible {
			const semanticBytes = 8 << 10
			f.Text = e.readText(doc, text, 0, min(semanticBytes, e.charCount(doc, text)), semanticBytes)
			e.labelLinks(ctx, doc, text, f)
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	remaining := render.PageMetadata - f.textBytes()
	for i, link := range f.Links {
		if size := link.Bytes(); size <= remaining {
			remaining -= size
		} else {
			clear(f.Links[i:])
			f.Links = f.Links[:i]
			break
		}
	}
	if len(f.Chars) > 0 {
		f.Selection = e.selectionBoxes(ctx, doc, page, text, f.Chars[:min(len(f.Chars), remaining/selectionBoxBytes)])
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return f, nil
}

func (e *Engine) characterBoxes(ctx context.Context, doc *Document, page references.FPDF_PAGE, text references.FPDF_TEXTPAGE) []Rect {
	boxes := make([]Rect, max(0, min(e.charCount(doc, text), maxPageChars, render.PageMetadata/32)))
	for i := range boxes {
		if i%128 == 0 && ctx.Err() != nil {
			return nil
		}
		resp, err := doc.inst.FPDFText_GetCharBox(&requests.FPDFText_GetCharBox{TextPage: text, Index: i})
		if err == nil {
			boxes[i] = e.normalizedRect(doc, page, resp.Left, resp.Top, resp.Right, resp.Bottom)
		}
	}
	return boxes
}

func (e *Engine) selectionBoxes(ctx context.Context, doc *Document, page references.FPDF_PAGE, text references.FPDF_TEXTPAGE, chars []Rect) []SelectionBox {
	boxes := make([]SelectionBox, len(chars))
	var rotation float64
	if r, err := doc.inst.FPDFPage_GetRotation(&requests.FPDFPage_GetRotation{Page: requests.Page{ByReference: &page}}); err == nil {
		rotation = float64(int(r.PageRotation)) * math.Pi / 2
	}
	for i, tight := range chars {
		if i%128 == 0 && ctx.Err() != nil {
			return nil
		}
		boxes[i] = e.selectionBox(doc, page, text, i, tight, rotation)
	}
	return boxes
}

func (e *Engine) selectionBox(doc *Document, page references.FPDF_PAGE, text references.FPDF_TEXTPAGE, index int, tight Rect, rotation float64) SelectionBox {
	loose, err := doc.inst.FPDFText_GetLooseCharBox(&requests.FPDFText_GetLooseCharBox{TextPage: text, Index: index})
	if err == nil {
		r := e.normalizedRect(doc, page, float64(loose.Rect.Left), float64(loose.Rect.Top), float64(loose.Rect.Right), float64(loose.Rect.Bottom))
		if r.W > 0 && r.H > 0 {
			tight = r
		}
	}
	angle := rotation
	if a, err := doc.inst.FPDFText_GetCharAngle(&requests.FPDFText_GetCharAngle{TextPage: text, Index: index}); err == nil && a.CharAngle >= 0 {
		angle += float64(a.CharAngle)
	}
	return SelectionBox{Rect: tight, Vertical: math.Abs(math.Sin(angle)) > math.Abs(math.Cos(angle))}
}

func (e *Engine) pageToDevice(doc *Document, page references.FPDF_PAGE, x, y float64) (int, int, bool) {
	const extent = 1 << 16
	resp, err := doc.inst.FPDF_PageToDevice(&requests.FPDF_PageToDevice{
		Page:  requests.Page{ByReference: &page},
		SizeX: extent,
		SizeY: extent,
		PageX: x,
		PageY: y,
	})
	if err != nil {
		return 0, 0, false
	}
	return resp.DeviceX, resp.DeviceY, true
}

func (e *Engine) normalizedRect(doc *Document, page references.FPDF_PAGE, left, top, right, bottom float64) Rect {
	const extent = 1 << 16
	x1, y1, ok1 := e.pageToDevice(doc, page, left, top)
	x2, y2, ok2 := e.pageToDevice(doc, page, right, bottom)
	if !ok1 || !ok2 {
		return Rect{}
	}
	x, y := max(0, min(x1, x2)), max(0, min(y1, y2))
	rightEdge, bottomEdge := min(extent, max(x1, x2)), min(extent, max(y1, y2))
	return Rect{X: float32(x) / extent, Y: float32(y) / extent,
		W: float32(max(0, rightEdge-x)) / extent, H: float32(max(0, bottomEdge-y)) / extent}
}

func (e *Engine) annotations(ctx context.Context, doc *Document, page references.FPDF_PAGE) []Link {
	var links []Link
	cursor := 0
	for range maxPageLinks {
		if ctx.Err() != nil {
			break
		}
		resp, err := doc.inst.FPDFLink_Enumerate(&requests.FPDFLink_Enumerate{Page: requests.Page{ByReference: &page}, StartPos: cursor})
		if err != nil || resp.Link == nil {
			break
		}
		if resp.NextStartPos != nil {
			cursor = *resp.NextStartPos
		} else {
			cursor++
		}
		rectResp, err := doc.inst.FPDFLink_GetAnnotRect(&requests.FPDFLink_GetAnnotRect{Link: *resp.Link})
		if err != nil || rectResp.Rect == nil {
			continue
		}
		link := e.annotationTarget(ctx, doc, *resp.Link)
		if link.Page < 0 && link.URL == "" {
			continue
		}
		r := rectResp.Rect
		link.Bounds = e.normalizedRect(doc, page, float64(r.Left), float64(r.Top), float64(r.Right), float64(r.Bottom))
		links = append(links, link)
	}
	return links
}

const (
	actionGoTo = 1
	actionURI  = 3
)

func (e *Engine) annotationTarget(ctx context.Context, doc *Document, linkRef references.FPDF_LINK) Link {
	link := Link{Page: -1}
	var dest references.FPDF_DEST
	if actionResp, err := doc.inst.FPDFLink_GetAction(&requests.FPDFLink_GetAction{Link: linkRef}); err == nil && actionResp.Action != nil {
		action := *actionResp.Action
		if typeResp, err := doc.inst.FPDFAction_GetType(&requests.FPDFAction_GetType{Action: action}); err == nil {
			switch int(typeResp.Type) {
			case actionGoTo:
				if d, err := doc.inst.FPDFAction_GetDest(&requests.FPDFAction_GetDest{Document: doc.handle, Action: action}); err == nil && d.Dest != nil {
					dest = *d.Dest
				}
			case actionURI:
				if u, err := doc.inst.FPDFAction_GetURIPath(&requests.FPDFAction_GetURIPath{Document: doc.handle, Action: action}); err == nil && u.URIPath != nil {
					link.URL = allowedURL(*u.URIPath)
				}
			}
		}
	} else if destResp, err := doc.inst.FPDFLink_GetDest(&requests.FPDFLink_GetDest{Document: doc.handle, Link: linkRef}); err == nil && destResp.Dest != nil {
		dest = *destResp.Dest
	}
	if dest != "" {
		if pageResp, err := doc.inst.FPDFDest_GetDestPageIndex(&requests.FPDFDest_GetDestPageIndex{Document: doc.handle, Dest: dest}); err == nil {
			page := pageResp.Index
			if page >= 0 && page < len(doc.Pages) {
				link.Page = page
				link.Target = e.destination(ctx, doc, page, dest)
			}
		}
	}
	return link
}

func (e *Engine) webLinks(ctx context.Context, doc *Document, page references.FPDF_PAGE, text references.FPDF_TEXTPAGE, links []Link) []Link {
	resp, err := doc.inst.FPDFLink_LoadWebLinks(&requests.FPDFLink_LoadWebLinks{TextPage: text})
	if err != nil || resp.PageLink == "" {
		return links
	}
	web := resp.PageLink
	defer doc.inst.FPDFLink_CloseWebLinks(&requests.FPDFLink_CloseWebLinks{PageLink: web})
	countResp, err := doc.inst.FPDFLink_CountWebLinks(&requests.FPDFLink_CountWebLinks{PageLink: web})
	if err != nil {
		return links
	}
	for i := range min(countResp.Count, maxPageLinks) {
		if ctx.Err() != nil || len(links) >= maxPageLinks {
			break
		}
		urlResp, err := doc.inst.FPDFLink_GetURL(&requests.FPDFLink_GetURL{PageLink: web, Index: i})
		if err != nil || len(urlResp.URL) == 0 || len(urlResp.URL) > maxURL {
			continue
		}
		address := allowedURL(urlResp.URL)
		if address == "" {
			continue
		}
		rectCount, err := doc.inst.FPDFLink_CountRects(&requests.FPDFLink_CountRects{PageLink: web, Index: i})
		if err != nil {
			continue
		}
		for j := range min(rectCount.Count, maxPageLinks-len(links)) {
			rectResp, err := doc.inst.FPDFLink_GetRect(&requests.FPDFLink_GetRect{PageLink: web, Index: i, RectIndex: j})
			if err == nil {
				bounds := e.normalizedRect(doc, page, rectResp.Left, rectResp.Top, rectResp.Right, rectResp.Bottom)
				links = append(links, Link{Bounds: bounds, Page: -1, URL: address})
			}
		}
	}
	return links
}

func allowedURL(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.User != nil || !safeToOpen(address) {
		return ""
	}
	if !strings.EqualFold(u.Scheme, "mailto") && u.Hostname() == "" {
		return ""
	}
	return address
}

func safeToOpen(address string) bool {
	for i := 0; i < len(address); i++ {
		if c := address[i]; c < ' ' || c == 0x7f || c == '\\' {
			return false
		}
	}
	scheme, _, _ := strings.Cut(address, ":")
	switch strings.ToLower(scheme) {
	case "http", "https", "mailto":
		return true
	}
	return false
}

func utf16Text(units []uint16) string {
	runes := utf16.Decode(units)
	return strings.TrimRight(string(runes), "\x00")
}

type TextPoint struct{ Page, Index int }
type TextRange struct{ First, Last TextPoint }

func (e *Engine) CopyText(ctx context.Context, doc *Document, selection TextRange) (content string, err error) {
	if !doc.copyAllowed {
		return "", nil
	}
	var result strings.Builder
	for i := selection.First.Page; i <= selection.Last.Page && i < len(doc.Pages) && result.Len() < 1<<20; i++ {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		page, err := e.loadPage(doc, i)
		if err != nil {
			continue
		}
		text := e.pageSelection(doc, page, i, selection)
		e.closePage(doc, page)
		if text != "" {
			if result.Len() != 0 {
				result.WriteByte('\n')
			}
			result.WriteString(text)
		}
	}
	return result.String(), ctx.Err()
}

func (e *Engine) pageSelection(doc *Document, page references.FPDF_PAGE, index int, selection TextRange) string {
	text, err := e.loadText(doc, page)
	if err != nil {
		return ""
	}
	defer e.closeText(doc, text)
	start, end := 0, min(e.charCount(doc, text), maxPageChars)
	if index == selection.First.Page {
		start = selection.First.Index
	}
	if index == selection.Last.Page {
		end = min(end, selection.Last.Index+1)
	}
	return e.readText(doc, text, start, end-start, 0)
}

func (e *Engine) readText(doc *Document, text references.FPDF_TEXTPAGE, start, count, maxBytes int) string {
	if count <= 0 {
		return ""
	}
	resp, err := doc.inst.FPDFText_GetText(&requests.FPDFText_GetText{TextPage: text, StartIndex: start, Count: count})
	if err != nil {
		return ""
	}
	value := strings.TrimRight(resp.Text, "\x00")
	if maxBytes > 0 && len(value) > maxBytes {
		for !utf8.RuneStart(value[maxBytes]) {
			maxBytes--
		}
		value = strings.Clone(value[:maxBytes])
	}
	return value
}

func (e *Engine) labelLinks(ctx context.Context, doc *Document, text references.FPDF_TEXTPAGE, data *Geometry) {
	const maxChecks = 128_000
	checks, remaining := 0, 8<<10
	for i := range data.Links {
		if remaining == 0 || checks >= maxChecks || ctx.Err() != nil {
			break
		}
		link := &data.Links[i]
		first, count := -1, 0
		for index, box := range data.Chars {
			checks++
			if box.W > 0 && box.H > 0 && link.Bounds.Contains(box.X+box.W/2, box.Y+box.H/2) {
				if first < 0 {
					first = index
				}
				count = index - first + 1
			}
			if count >= 128 || checks >= maxChecks {
				break
			}
		}
		if first >= 0 {
			link.Label = strings.TrimSpace(e.readText(doc, text, first, count, min(remaining, 384)))
			remaining -= len(link.Label)
		}
	}
}
