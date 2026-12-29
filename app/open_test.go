package main

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/RungePei/GoGoPDF/pdf"
)

func TestLoadStatusSnapshot(t *testing.T) {
	readErr := errors.New("read failed")
	passwordErr := pdf.State{Err: pdf.ErrPassword}
	cases := []struct {
		name    string
		readErr error
		st      pdf.State
		path    string
		tried   bool
		want    loadStatusState
	}{
		{
			name:    "read error wins",
			readErr: readErr,
			st:      pdf.State{Loading: true},
			path:    "/a.pdf",
			want:    loadStatusState{readErr: "read failed"},
		},
		{
			name: "password prompt before the first attempt",
			st:   passwordErr,
			path: "/a.pdf",
			want: loadStatusState{showPassword: true},
		},
		{
			name:  "wrong password after an attempt",
			st:    passwordErr,
			path:  "/a.pdf",
			tried: true,
			want:  loadStatusState{showPassword: true, wrongPassword: true},
		},
		{
			name: "loading",
			st:   pdf.State{Loading: true},
			path: "/a.pdf",
			want: loadStatusState{loading: true},
		},
		{
			name: "load error",
			st:   pdf.State{Err: errors.New("broken")},
			path: "/a.pdf",
			want: loadStatusState{loadErr: "broken"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := loadStatusSnapshot(tc.readErr, tc.st, tc.path, tc.tried)
			if got != tc.want {
				t.Errorf("loadStatusSnapshot() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// Opening a document adds it to the Recent files panel's documents in the
// order opened; opening a document again moves its entry to the newest place
// instead of adding a duplicate. The Files panel lists a PDF opened on its own
// once, in opening order.
func TestOpenDocumentListsDocumentsInOpeningOrder(t *testing.T) {
	d := newDemo()
	paper, notes := nativePath("C:/docs/paper.pdf"), nativePath("C:/docs/notes.pdf")
	for _, path := range []string{paper, notes, paper} {
		d.openDocument(path)
	}
	wantDocs := []string{notes, paper}
	if got := d.documents.Peek(); !slices.Equal(got, wantDocs) {
		t.Errorf("documents = %q, want %q", got, wantDocs)
	}
	wantItems := []openedItem{{path: paper}, {path: notes}}
	if got := d.openedItems.Peek(); !slices.Equal(got, wantItems) {
		t.Errorf("opened items = %+v, want %+v", got, wantItems)
	}
}

// Opening a PDF on its own appends its row below the folders and PDFs already
// listed, without disturbing the earlier items or the expansion state.
func TestOpenDocumentAppendsBelowOpenedItems(t *testing.T) {
	d := newDemo()
	first, second := nativePath("C:/docs/paper.pdf"), nativePath("C:/docs/notes.pdf")
	d.openedItems.Set([]openedItem{
		{path: nativePath("C:/docs"), isDir: true},
		{path: first},
	})
	d.folderExpanded.Add(nativePath("C:/docs"))
	d.folderExpanded.Add(nativePath("C:/docs/sub"))
	d.openDocument(second)
	want := []openedItem{
		{path: nativePath("C:/docs"), isDir: true},
		{path: first},
		{path: second},
	}
	if got := d.openedItems.Peek(); !slices.Equal(got, want) {
		t.Errorf("opened items = %+v, want %+v", got, want)
	}
	if !d.folderExpanded.Has(nativePath("C:/docs")) || !d.folderExpanded.Has(nativePath("C:/docs/sub")) {
		t.Errorf("expanded = %v, want the earlier trees' expansion kept", d.folderExpanded.PeekKeys())
	}
}

// An item appends below the items already listed; the same path keeps its
// place and is not listed again, whether it is a folder or a PDF.
func TestAppendOpenedItemKeepsAListedPathInPlace(t *testing.T) {
	docs := openedItem{path: nativePath("C:/docs"), isDir: true}
	items := appendOpenedItem([]openedItem{docs}, openedItem{path: nativePath("C:/docs/paper.pdf")})
	items = appendOpenedItem(items, openedItem{path: nativePath("C:/papers"), isDir: true})
	again := appendOpenedItem(items, docs)
	if !slices.Equal(again, items) {
		t.Errorf("items = %+v after opening a listed folder again, want %+v in its original place", again, items)
	}
	if len(again) != 3 || again[0] != docs || again[1].path != nativePath("C:/docs/paper.pdf") || again[2].path != nativePath("C:/papers") {
		t.Errorf("items = %+v, want the opening order", again)
	}
}

func TestLoadMode(t *testing.T) {
	cases := []struct {
		name        string
		displayed   uint64
		currentPath string
		path        string
		want        pdf.LoadMode
	}{
		{name: "another file opens", displayed: 3, currentPath: "/a.pdf", path: "/b.pdf", want: pdf.OpenDocument},
		{name: "nothing displayed opens", currentPath: "/a.pdf", path: "/a.pdf", want: pdf.OpenDocument},
		{name: "the displayed file refreshes", displayed: 3, currentPath: "/a.pdf", path: "/a.pdf", want: pdf.RefreshDocument},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := loadMode(tc.displayed, tc.currentPath, tc.path); got != tc.want {
				t.Errorf("loadMode(%d, %q, %q) = %v, want %v", tc.displayed, tc.currentPath, tc.path, got, tc.want)
			}
		})
	}
}

// TestPasswordKey covers the key naming a remembered password: one file reached
// through different spellings shares it, other files do not, and the key stays
// inside the credential store's limit without naming the file.
func TestPasswordKey(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "Doc.pdf")
	same := passwordKey(filepath.Join(dir, ".", "doc.PDF"))
	if got := passwordKey(file); got != same {
		t.Errorf("passwordKey(%q) = %q, want %q", file, got, same)
	}
	if got := passwordKey(filepath.Join(dir, "Other.pdf")); got == same {
		t.Errorf("different files share the key %q", got)
	}
	if key := passwordKey(file); len(key) >= 256 || !strings.HasPrefix(key, "pdf-password:") {
		t.Errorf("passwordKey(%q) = %q, want a short prefixed key", file, key)
	}
}

// TestPermissionSummary covers the restriction bar: nothing without a security
// handler, nothing while every action is allowed, and the missing actions named
// in a fixed order otherwise.
func TestPermissionSummary(t *testing.T) {
	all := pdf.Permissions{Protected: true, Revision: 3,
		Print: true, PrintHighQuality: true, Copy: true, AccessibleText: true,
		Annotate: true, FillForms: true, Assemble: true, Modify: true}
	without := func(change func(*pdf.Permissions)) pdf.Permissions {
		p := all
		change(&p)
		return p
	}
	cases := []struct {
		name string
		p    pdf.Permissions
		want string
	}{
		{name: "no document", p: pdf.Permissions{}},
		{name: "unprotected", p: pdf.Permissions{Print: true, Copy: true}},
		{name: "every action allowed", p: all},
		{
			name: "one action missing",
			p:    without(func(p *pdf.Permissions) { p.Copy = false }),
			want: "This PDF restricts copying text.",
		},
		{
			name: "two actions missing in order",
			p:    without(func(p *pdf.Permissions) { p.Copy, p.Print = false, false }),
			want: "This PDF restricts printing and copying text.",
		},
		{
			name: "no faithful copy while printing another way",
			p:    without(func(p *pdf.Permissions) { p.PrintHighQuality = false }),
			want: "This PDF restricts high-quality printing.",
		},
		{
			name: "denied printing does not repeat the faithful copy",
			p:    without(func(p *pdf.Permissions) { p.Print, p.PrintHighQuality = false, false }),
			want: "This PDF restricts printing.",
		},
		{
			name: "accessibility missing restricts copying",
			p:    without(func(p *pdf.Permissions) { p.AccessibleText = false }),
			want: "This PDF restricts copying text.",
		},
		{
			name: "annotations and form filling are one group",
			p:    without(func(p *pdf.Permissions) { p.FillForms = false }),
			want: "This PDF restricts annotations and form filling.",
		},
		{
			name: "every action denied names the grouped actions",
			p:    pdf.Permissions{Protected: true, Revision: 3},
			want: "This PDF restricts printing, copying text, annotations and form filling, page assembly and content modification.",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := permissionSummary(tc.p); got != tc.want {
				t.Errorf("permissionSummary(%+v) = %q, want %q", tc.p, got, tc.want)
			}
		})
	}
}
