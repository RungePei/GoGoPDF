package pdfium

import (
	"context"

	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
)

type Bookmark struct {
	Title        string
	Page         int
	Target       Destination
	Child, Next  uintptr
	TitleOmitted bool
}

func (e *Engine) bookmarkHandle(ref references.FPDF_BOOKMARK) uintptr {
	if ref == "" {
		return 0
	}
	key := string(ref)
	if h, ok := e.bookmarkIDs[key]; ok {
		return h
	}
	e.nextHandle++
	h := e.nextHandle
	e.bookmarkIDs[key] = h
	e.bookmarkRefs[h] = key
	return h
}

// ReadBookmark reads one outline entry and returns the handle of the entry
// whose children/sibling should be visited next. A zero handle means no entry.
func (e *Engine) ReadBookmark(ctx context.Context, doc *Document, handle uintptr) (bookmark Bookmark, actual uintptr, err error) {
	if err := ctx.Err(); err != nil {
		return bookmark, 0, err
	}
	var ref references.FPDF_BOOKMARK
	if handle == 0 {
		resp, err := doc.inst.FPDFBookmark_GetFirstChild(&requests.FPDFBookmark_GetFirstChild{Document: doc.handle, Bookmark: nil})
		if err != nil || resp.Bookmark == nil {
			return bookmark, 0, nil
		}
		ref = *resp.Bookmark
	} else {
		key, ok := e.bookmarkRefs[handle]
		if !ok {
			return bookmark, 0, nil
		}
		ref = references.FPDF_BOOKMARK(key)
	}
	actual = e.bookmarkHandle(ref)
	bookmark.Page = -1

	if child, err := doc.inst.FPDFBookmark_GetFirstChild(&requests.FPDFBookmark_GetFirstChild{Document: doc.handle, Bookmark: &ref}); err == nil && child.Bookmark != nil {
		bookmark.Child = e.bookmarkHandle(*child.Bookmark)
	}
	if next, err := doc.inst.FPDFBookmark_GetNextSibling(&requests.FPDFBookmark_GetNextSibling{Document: doc.handle, Bookmark: ref}); err == nil && next.Bookmark != nil {
		bookmark.Next = e.bookmarkHandle(*next.Bookmark)
	}
	if title, err := doc.inst.FPDFBookmark_GetTitle(&requests.FPDFBookmark_GetTitle{Bookmark: ref}); err == nil {
		if len(title.Title) > 8192 {
			bookmark.TitleOmitted = true
		} else {
			bookmark.Title = title.Title
		}
	}

	var dest references.FPDF_DEST
	if actionResp, err := doc.inst.FPDFBookmark_GetAction(&requests.FPDFBookmark_GetAction{Bookmark: ref}); err == nil && actionResp.Action != nil {
		action := *actionResp.Action
		if typeResp, err := doc.inst.FPDFAction_GetType(&requests.FPDFAction_GetType{Action: action}); err == nil && int(typeResp.Type) == actionGoTo {
			if d, err := doc.inst.FPDFAction_GetDest(&requests.FPDFAction_GetDest{Document: doc.handle, Action: action}); err == nil && d.Dest != nil {
				dest = *d.Dest
			}
		}
	} else if destResp, err := doc.inst.FPDFBookmark_GetDest(&requests.FPDFBookmark_GetDest{Document: doc.handle, Bookmark: ref}); err == nil && destResp.Dest != nil {
		dest = *destResp.Dest
	}
	if dest != "" {
		if pageResp, err := doc.inst.FPDFDest_GetDestPageIndex(&requests.FPDFDest_GetDestPageIndex{Document: doc.handle, Dest: dest}); err == nil {
			page := pageResp.Index
			if page >= 0 && page < len(doc.Pages) {
				bookmark.Page = page
				bookmark.Target = e.destination(ctx, doc, page, dest)
			}
		}
	}
	return bookmark, actual, ctx.Err()
}
