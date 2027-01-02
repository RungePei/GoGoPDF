package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/RungePei/GoGoPDF/internal/annot"
	"github.com/RungePei/GoGoPDF/locales"
	"github.com/RungePei/GoGoPDF/pdf"
	"github.com/egoist/mygo/ui"
)

// annotationTestDemo returns a demo with one active tab for path whose
// annotation session holds doc. The session has no path of its own, so tests
// that do not exercise the companion store never write files.
func annotationTestDemo(path string, doc *annot.Document) (*demo, *annotSession) {
	d := newDemo()
	d.tabs.Set([]tab{newTab(1, path)})
	d.active.Set(0)
	s := &annotSession{tab: 1, doc: doc, ready: doc != nil}
	d.annotSessions[1] = s
	return d, s
}

func testHighlight(id string, page int, content string) annot.Annotation {
	return annot.Annotation{
		ID: id, Page: page, Type: annot.Highlight, Content: content,
		Geometry: annot.Geometry{Rects: []annot.Rect{{Left: 30, Bottom: 300, Right: 160, Top: 318}}},
		Style:    annot.DefaultStyle(annot.Highlight),
	}
}

func testRectangle(id string, page int) annot.Annotation {
	return annot.Annotation{
		ID: id, Page: page, Type: annot.Rectangle,
		Geometry: annot.Geometry{Rects: []annot.Rect{{Left: 40, Bottom: 100, Right: 140, Top: 180}}},
		Style:    annot.Style{Color: annot.Palette[5], Opacity: 1, Width: 2},
	}
}

func testTextNote(id string, page int, content string) annot.Annotation {
	return annot.Annotation{
		ID: id, Page: page, Type: annot.TextNote, Content: content,
		Geometry: annot.Geometry{Anchor: &annot.Point{X: 200, Y: 260}},
		Style:    annot.DefaultStyle(annot.TextNote),
	}
}

func rowKeys(rows []annotRow) []string {
	out := make([]string, len(rows))
	for i, row := range rows {
		out[i] = row.key
	}
	return out
}

// The annotations panel lists annotations grouped under one heading per page,
// in insertion order, and its type, colour and search filters narrow the list.
func TestAnnotationRowsGroupByPageAndFilter(t *testing.T) {
	path := nativePath("C:/docs/paper.pdf")
	doc := annot.NewDocument([]annot.Annotation{
		testHighlight("hl", 0, "Important finding"),
		testRectangle("rc", 0),
		testTextNote("note", 1, "Remember this"),
	})
	d, _ := annotationTestDemo(path, doc)

	rows := d.buildAnnotRows()
	want := []string{"page:0", "annotation:hl", "annotation:rc", "page:1", "annotation:note"}
	if got := rowKeys(rows); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("rows = %v, want page-grouped %v", got, want)
	}
	if rows[0].kind != annotRowPage || rows[0].page != 0 || rows[3].kind != annotRowPage || rows[3].page != 1 {
		t.Fatalf("page rows are wrong: %+v", rows)
	}
	if rows[1].kind != annotRowAnnotation || rows[1].annot.ID != "hl" {
		t.Fatalf("first annotation row is wrong: %+v", rows[1])
	}

	// Type filter.
	d.annotFilterType.Set(string(annot.Highlight))
	if got := rowKeys(d.buildAnnotRows()); strings.Join(got, ",") != "page:0,annotation:hl" {
		t.Fatalf("type-filtered rows = %v, want only the highlight", got)
	}
	// A filter that matches nothing shows no rows, not even a page heading.
	d.annotFilterType.Set(string(annot.Ink))
	if got := d.buildAnnotRows(); len(got) != 0 {
		t.Fatalf("empty type filter rows = %v, want none", rowKeys(got))
	}

	// Colour filter, by exact hex of the palette colour.
	d.annotFilterType.Set("")
	d.annotFilterColor.Set(annot.Palette[5].Hex())
	if got := rowKeys(d.buildAnnotRows()); strings.Join(got, ",") != "page:0,annotation:rc" {
		t.Fatalf("colour-filtered rows = %v, want only the red rectangle", got)
	}

	// Search matches the comment regardless of case.
	d.annotFilterColor.Set("")
	d.annotSearch.Set("  REMEMBER ")
	if got := rowKeys(d.buildAnnotRows()); strings.Join(got, ",") != "page:1,annotation:note" {
		t.Fatalf("search rows = %v, want only the text note", got)
	}
	// Search also matches the annotation type's name.
	d.annotSearch.Set(strings.ToLower(annotationTypeName(annot.Rectangle)))
	if got := rowKeys(d.buildAnnotRows()); strings.Join(got, ",") != "page:0,annotation:rc" {
		t.Fatalf("type-name search rows = %v, want only the rectangle", got)
	}
	// Filters combine: type and colour of different annotations match nothing.
	d.annotSearch.Set("")
	d.annotFilterType.Set(string(annot.Highlight))
	d.annotFilterColor.Set(annot.Palette[5].Hex())
	if got := d.buildAnnotRows(); len(got) != 0 {
		t.Fatalf("combined filter rows = %v, want none", rowKeys(got))
	}

	// An annotation of an earlier page added after one of a later page still
	// groups under its own page: the rows sort by page before grouping, so
	// undo and redo or a late addition cannot scramble the headings.
	d.annotFilterType.Set("")
	d.annotFilterColor.Set("")
	d.annotationCreated(1, testHighlight("late", 1, "added for page two"))
	d.annotationCreated(1, testHighlight("early", 0, "added for page one"))
	want = []string{
		"page:0", "annotation:hl", "annotation:rc", "annotation:early",
		"page:1", "annotation:note", "annotation:late",
	}
	if got := rowKeys(d.buildAnnotRows()); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("rows after out-of-order adds = %v, want %v", got, want)
	}
}

// The annotations panel shows its empty hint with no annotations, a no-match
// hint when filters hide every annotation, and the rows with type and comment
// otherwise.
func TestAnnotationsPanelStatesAndContent(t *testing.T) {
	path := nativePath("C:/docs/paper.pdf")

	t.Run("empty", func(t *testing.T) {
		d, _ := annotationTestDemo(path, annot.NewDocument(nil))
		tt := ui.NewTester(func() { d.newAnnotRows(); d.annotationsPanel() }, 320, 640)
		defer tt.Close()
		for _, text := range []string{locales.Annotations(), locales.AnnotationEmpty(), locales.AnnotationExport()} {
			if !tt.HasText(text) {
				t.Errorf("panel texts %q, want %q", tt.Texts(), text)
			}
		}
	})

	t.Run("no matches", func(t *testing.T) {
		d, _ := annotationTestDemo(path, annot.NewDocument([]annot.Annotation{
			testHighlight("hl", 0, "Important finding"),
		}))
		d.annotSearch.Set("nothing matches this")
		tt := ui.NewTester(func() { d.newAnnotRows(); d.annotationsPanel() }, 320, 640)
		defer tt.Close()
		if !tt.HasText(locales.AnnotationNoMatches()) {
			t.Errorf("panel texts %q, want the no-match hint", tt.Texts())
		}
		if tt.HasText("Important finding") {
			t.Errorf("panel texts %q show a filtered annotation", tt.Texts())
		}
	})

	t.Run("rows", func(t *testing.T) {
		d, _ := annotationTestDemo(path, annot.NewDocument([]annot.Annotation{
			testHighlight("hl", 0, "Important finding"),
			testTextNote("note", 1, "Remember this"),
		}))
		tt := ui.NewTester(func() { d.newAnnotRows(); d.annotationsPanel() }, 320, 640)
		defer tt.Close()
		for _, text := range []string{
			locales.Page(1), locales.Page(2),
			annotationTypeName(annot.Highlight), "Important finding",
			annotationTypeName(annot.TextNote), "Remember this",
		} {
			if !tt.HasText(text) {
				t.Errorf("panel texts %q, want %q", tt.Texts(), text)
			}
		}
	})
}

// The annotation bar offers the select tool, every creation tool, undo and
// redo, the colour swatches and the overlay switch; choosing a tool turns
// annotation mode on and gives the controls that type's default style.
func TestAnnotationBarToolsColorsAndHiddenToggle(t *testing.T) {
	d := newDemo()
	d.annotStyles = savedAnnotationStyles()
	d.annotInit = true
	d.annotAppliedColor = d.annotColor.Peek()
	d.annotAppliedOpacity = d.annotOpacity.Peek()
	remembered := 0
	previous := rememberAnnotationStyles
	rememberAnnotationStyles = func(map[annot.Type]annot.Style) { remembered++ }
	defer func() { rememberAnnotationStyles = previous }()

	tt := ui.NewTester(func() { d.annotationBar() }, 1280, 64)
	defer tt.Close()

	for _, label := range []string{
		locales.AnnotationSelectTool(),
		locales.AnnotationHighlight(), locales.AnnotationUnderline(), locales.AnnotationStrikeout(),
		locales.AnnotationTextNote(), locales.AnnotationRectangle(), locales.AnnotationEllipse(),
		locales.AnnotationLine(), locales.AnnotationArrow(), locales.AnnotationInk(),
		locales.AnnotationUndo(), locales.AnnotationRedo(), locales.AnnotationHide(),
	} {
		if !tt.HasText(label) {
			t.Errorf("annotation bar texts %q, want %q", tt.Texts(), label)
		}
	}

	if d.annotOn.Peek() {
		t.Fatal("annotation mode is on before any tool is chosen")
	}
	if err := tt.Click(locales.AnnotationHighlight()); err != nil {
		t.Fatalf("choose highlight: %v", err)
	}
	if !d.annotOn.Peek() || d.annotTool.Peek() != string(annot.Highlight) {
		t.Fatalf("mode = %v tool = %q after choosing highlight, want active highlight", d.annotOn.Peek(), d.annotTool.Peek())
	}
	mode := d.annotMode()
	if mode.Tool != annot.Highlight || mode.Style != d.annotStyles[annot.Highlight] {
		t.Errorf("mode = %+v, want the highlight tool with its default style %+v", mode, d.annotStyles[annot.Highlight])
	}
	if got := d.annotColor.Peek(); got != annot.DefaultColor(annot.Highlight) {
		t.Errorf("colour control = %v, want the highlight default %v", got, annot.DefaultColor(annot.Highlight))
	}
	if got := d.annotOpacity.Peek(); got != annot.DefaultStyle(annot.Highlight).Opacity {
		t.Errorf("opacity control = %v, want %v", got, annot.DefaultStyle(annot.Highlight).Opacity)
	}

	// Choosing a swatch updates the chosen tool's default colour.
	blue := annot.Palette[2]
	if err := tt.Click(annotationSwatchLabel(blue)); err != nil {
		t.Fatalf("choose colour: %v", err)
	}
	if d.annotColor.Peek() != blue || d.annotStyles[annot.Highlight].Color != blue {
		t.Errorf("colour = %v, default = %v, want %v", d.annotColor.Peek(), d.annotStyles[annot.Highlight].Color, blue)
	}
	if remembered != 1 {
		t.Errorf("remembered default styles %d times, want 1", remembered)
	}

	// Choosing another tool switches the style controls to that type.
	if err := tt.Click(locales.AnnotationRectangle()); err != nil {
		t.Fatalf("choose rectangle: %v", err)
	}
	if d.annotTool.Peek() != string(annot.Rectangle) {
		t.Fatalf("tool = %q, want rectangle", d.annotTool.Peek())
	}
	if got := d.annotColor.Peek(); got != annot.DefaultColor(annot.Rectangle) {
		t.Errorf("colour control = %v, want the rectangle default %v", got, annot.DefaultColor(annot.Rectangle))
	}

	// The select tool leaves annotation mode on but clears the creation tool.
	if err := tt.Click(locales.AnnotationSelectTool()); err != nil {
		t.Fatalf("choose select: %v", err)
	}
	if !d.annotOn.Peek() || d.annotTool.Peek() != "" {
		t.Errorf("mode = %v tool = %q after choosing select, want active mode without a tool", d.annotOn.Peek(), d.annotTool.Peek())
	}

	// The eye switch hides the overlay and offers to show it again.
	if err := tt.Click(locales.AnnotationHide()); err != nil {
		t.Fatalf("hide annotations: %v", err)
	}
	if !d.annotHidden.Peek() || !tt.HasText(locales.AnnotationShow()) {
		t.Errorf("hidden = %v texts %q, want annotations hidden with a show action", d.annotHidden.Peek(), tt.Texts())
	}
	if err := tt.Click(locales.AnnotationShow()); err != nil {
		t.Fatalf("show annotations: %v", err)
	}
	if d.annotHidden.Peek() || !tt.HasText(locales.AnnotationHide()) {
		t.Errorf("hidden = %v texts %q, want annotations shown with a hide action", d.annotHidden.Peek(), tt.Texts())
	}
}

// Creating, undoing and redoing annotations follows the tab's history, and
// the undo and redo shortcuts leave a focused search field its own keys.
func TestAnnotationUndoRedoAndShortcuts(t *testing.T) {
	d, s := annotationTestDemo(nativePath("C:/docs/paper.pdf"), annot.NewDocument(nil))
	d.annotationCreated(1, annot.Annotation{
		Page: 0, Type: annot.Rectangle,
		Geometry: annot.Geometry{Rects: []annot.Rect{{Left: 40, Bottom: 40, Right: 120, Top: 100}}},
		Style:    annot.DefaultStyle(annot.Rectangle),
	})
	if s.doc.Count() != 1 || !s.doc.CanUndo() {
		t.Fatalf("after creating: count=%d canUndo=%v", s.doc.Count(), s.doc.CanUndo())
	}

	shortcuts := func() {
		ui.Shortcut(ui.Cmd, ui.KeyZ, d.annotationUndoShortcut)
		ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ, d.annotationRedoShortcut)
		ui.Shortcut(ui.Cmd, ui.KeyY, d.annotationRedoShortcut)
		d.newAnnotRows()
		d.annotationsPanel()
	}
	tt := ui.NewTester(shortcuts, 320, 640)
	if err := tt.Focus(locales.AnnotationSearch()); err != nil {
		t.Fatalf("focus search: %v", err)
	}
	if d.annotSearchField == nil || !d.annotSearchField.Focused() {
		t.Fatal("the search field did not take the focus")
	}
	d.annotationUndoShortcut()
	if s.doc.Count() != 1 {
		t.Fatal("the undo shortcut undid an annotation while the search field has the focus")
	}
	tt.Close()

	tt = ui.NewTester(shortcuts, 320, 640)
	defer tt.Close()
	tt.Key(ui.Cmd, ui.KeyZ)
	if s.doc.Count() != 0 {
		t.Fatalf("Ctrl+Z left %d annotations, want the created one undone", s.doc.Count())
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	if s.doc.Count() != 1 {
		t.Fatalf("Ctrl+Shift+Z left %d annotations, want the undone one redone", s.doc.Count())
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Key(ui.Cmd, ui.KeyY)
	if s.doc.Count() != 1 {
		t.Fatalf("Ctrl+Y left %d annotations, want the undone one redone", s.doc.Count())
	}
}

// Changing the colour and opacity of a selected annotation updates that
// annotation and its type's default style; consecutive opacity changes merge
// into one undo step.
func TestAnnotationStyleChangesSelectionAndDefaults(t *testing.T) {
	d, s := annotationTestDemo(nativePath("C:/docs/paper.pdf"), annot.NewDocument(nil))
	d.annotStyles = savedAnnotationStyles()
	d.annotInit = true
	d.annotAppliedColor = d.annotColor.Peek()
	d.annotAppliedOpacity = d.annotOpacity.Peek()
	remembered := 0
	previous := rememberAnnotationStyles
	rememberAnnotationStyles = func(map[annot.Type]annot.Style) { remembered++ }
	defer func() { rememberAnnotationStyles = previous }()

	d.annotationCreated(1, annot.Annotation{
		Page: 0, Type: annot.Highlight,
		Geometry: annot.Geometry{Rects: []annot.Rect{{Left: 30, Bottom: 300, Right: 160, Top: 318}}},
		Style:    annot.DefaultStyle(annot.Highlight),
	})
	id := s.doc.List()[0].ID
	selectHighlight := func() {
		d.annotSelected.Set(id)
		d.annotSyncStyleControls()
	}
	selectHighlight()

	blue := annot.Palette[2]
	d.annotationChooseColor(blue)
	got, ok := s.doc.Get(id)
	if !ok || got.Style.Color != blue {
		t.Fatalf("colour after choosing blue = %+v, want %v", got.Style.Color, blue)
	}
	if d.annotStyles[annot.Highlight].Color != blue || remembered == 0 {
		t.Errorf("highlight default = %+v, remembered=%d, want the new default remembered", d.annotStyles[annot.Highlight], remembered)
	}

	// Opacity changes of one annotation merge: the second replaces the first.
	selectHighlight()
	d.annotOpacityChanged(0.6)
	if got, _ := s.doc.Get(id); got.Style.Opacity != 0.6 {
		t.Fatalf("opacity = %v, want 0.6", got.Style.Opacity)
	}
	selectHighlight()
	d.annotOpacityChanged(0.7)
	if got, _ := s.doc.Get(id); got.Style.Opacity != 0.7 {
		t.Fatalf("opacity = %v, want 0.7", got.Style.Opacity)
	}
	d.annotationUndo()
	if got, _ := s.doc.Get(id); got.Style.Opacity != 0.4 || got.Style.Color != blue {
		t.Fatalf("after one undo: colour=%v opacity=%v, want blue at the initial 0.4", got.Style.Color, got.Style.Opacity)
	}
	d.annotationUndo()
	if got, _ := s.doc.Get(id); got.Style.Color != annot.DefaultColor(annot.Highlight) {
		t.Fatalf("after two undos: colour=%v, want the initial yellow", got.Style.Color)
	}
	// Undoing past the creation removes the annotation; redo brings it back.
	d.annotationUndo()
	if s.doc.Count() != 0 {
		t.Fatalf("after three undos: count=%d, want 0", s.doc.Count())
	}
	d.annotationRedo()
	d.annotationRedo()
	if got, ok := s.doc.Get(id); !ok || got.Style.Color != blue {
		t.Fatalf("after two redos: %+v ok=%v, want the blue highlight", got.Style, ok)
	}

	// The controls hold the type's remembered default rather than the
	// selected annotation's own style, so choosing a colour stays put while
	// other annotations of the type are selected.
	d.annotationCreated(1, annot.Annotation{
		Page: 0, Type: annot.Highlight,
		Geometry: annot.Geometry{Rects: []annot.Rect{{Left: 30, Bottom: 400, Right: 160, Top: 418}}},
		Style:    annot.DefaultStyle(annot.Highlight),
	})
	other := s.doc.List()[1].ID
	if other == id {
		t.Fatalf("second annotation reused the id %q", other)
	}
	d.annotSelected.Set(other)
	d.annotSyncStyleControls()
	if d.annotColor.Peek() != blue {
		t.Errorf("colour control after selecting another highlight = %v, want the remembered %v", d.annotColor.Peek(), blue)
	}
}

// The custom colour dialog validates the hex value, reports an invalid one and
// applies a valid colour to the style target.
func TestAnnotationColorDialogAppliesHex(t *testing.T) {
	d, s := annotationTestDemo(nativePath("C:/docs/paper.pdf"), annot.NewDocument(nil))
	d.annotStyles = savedAnnotationStyles()
	d.annotInit = true
	d.annotAppliedColor = d.annotColor.Peek()
	d.annotAppliedOpacity = d.annotOpacity.Peek()
	previous := rememberAnnotationStyles
	rememberAnnotationStyles = func(map[annot.Type]annot.Style) {}
	defer func() { rememberAnnotationStyles = previous }()

	d.annotationCreated(1, annot.Annotation{
		Page: 0, Type: annot.Highlight,
		Geometry: annot.Geometry{Rects: []annot.Rect{{Left: 30, Bottom: 300, Right: 160, Top: 318}}},
		Style:    annot.DefaultStyle(annot.Highlight),
	})
	id := s.doc.List()[0].ID
	d.annotSelected.Set(id)
	d.annotSyncStyleControls()

	d.annotationOpenColorDialog()
	if !d.annotColorOpen.Peek() || d.annotColorHex.Peek() != annot.DefaultColor(annot.Highlight).Hex() {
		t.Fatalf("dialog state = %v hex = %q", d.annotColorOpen.Peek(), d.annotColorHex.Peek())
	}
	tt := ui.NewTester(func() { d.annotationColorDialog() }, 480, 360)
	defer tt.Close()
	if !tt.HasText(locales.AnnotationCustomColorTitle()) {
		t.Fatalf("dialog texts %q, want the custom colour title", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleTextField, locales.AnnotationColorHex()); !ok {
		t.Errorf("dialog texts %q, want the hex field", tt.Texts())
	}

	d.annotColorHex.Set("#zzz")
	tt.Frame()
	if err := tt.Click(locales.AnnotationApply()); err != nil {
		t.Fatalf("apply invalid colour: %v", err)
	}
	tt.Frame()
	if !d.annotColorOpen.Peek() || d.annotColorErr.Peek() != locales.AnnotationInvalidColor() {
		t.Fatalf("invalid colour: open=%v err=%q", d.annotColorOpen.Peek(), d.annotColorErr.Peek())
	}
	if !tt.HasText(locales.AnnotationInvalidColor()) {
		t.Errorf("dialog texts %q, want the invalid colour message", tt.Texts())
	}

	d.annotColorHex.Set("#12ab34")
	tt.Frame()
	if err := tt.Click(locales.AnnotationApply()); err != nil {
		t.Fatalf("apply valid colour: %v", err)
	}
	tt.Frame()
	want := annot.Color{R: 0x12, G: 0xab, B: 0x34}
	if d.annotColorOpen.Peek() || d.annotColorErr.Peek() != "" {
		t.Fatalf("valid colour: open=%v err=%q, want the dialog closed", d.annotColorOpen.Peek(), d.annotColorErr.Peek())
	}
	if got, _ := s.doc.Get(id); got.Style.Color != want {
		t.Errorf("annotation colour = %v, want %v", got.Style.Color, want)
	}
	if d.annotStyles[annot.Highlight].Color != want {
		t.Errorf("highlight default = %v, want %v", d.annotStyles[annot.Highlight].Color, want)
	}
}

// The comment editor opens with the annotation's comment, saves what was
// typed, and Cancel leaves the annotation unchanged.
func TestAnnotationEditDialogSavesComment(t *testing.T) {
	d, s := annotationTestDemo(nativePath("C:/docs/paper.pdf"), annot.NewDocument([]annot.Annotation{
		testTextNote("note", 0, "first note"),
	}))
	d.openAnnotationEdit(1, "note")
	if d.annotEdit.Peek() != "note" || d.annotEditText.Peek() != "first note" {
		t.Fatalf("editor state = %q %q", d.annotEdit.Peek(), d.annotEditText.Peek())
	}
	tt := ui.NewTester(func() { d.annotationEditDialog() }, 600, 520)
	if !tt.HasText(locales.AnnotationEditTitle()) || !tt.HasText(locales.AnnotationSave()) {
		t.Fatalf("editor texts %q, want its title and save action", tt.Texts())
	}
	d.annotEditText.Set("updated note")
	tt.Frame()
	if err := tt.Click(locales.AnnotationSave()); err != nil {
		t.Fatalf("save comment: %v", err)
	}
	tt.Frame()
	if d.annotEdit.Peek() != "" {
		t.Errorf("editor stayed open after saving: %q", d.annotEdit.Peek())
	}
	if got, _ := s.doc.Get("note"); got.Content != "updated note" {
		t.Errorf("comment = %q, want %q", got.Content, "updated note")
	}
	tt.Close()

	// Cancel discards the typed text.
	d.openAnnotationEdit(1, "note")
	tt = ui.NewTester(func() { d.annotationEditDialog() }, 600, 520)
	defer tt.Close()
	d.annotEditText.Set("discarded")
	tt.Frame()
	if err := tt.Click(locales.Cancel()); err != nil {
		t.Fatalf("cancel comment: %v", err)
	}
	tt.Frame()
	if d.annotEdit.Peek() != "" {
		t.Errorf("editor stayed open after cancelling: %q", d.annotEdit.Peek())
	}
	if got, _ := s.doc.Get("note"); got.Content != "updated note" {
		t.Errorf("cancelled comment changed the annotation to %q", got.Content)
	}
}

// Clicking outside the comment dialog commits the typed comment like Save,
// closes the dialog and drops the annotation's outer selection frame, whereas
// Escape still closes the dialog without saving.
func TestAnnotationEditDialogOutsideClickSavesAndClearsSelection(t *testing.T) {
	d, s := annotationTestDemo(nativePath("C:/docs/paper.pdf"), annot.NewDocument([]annot.Annotation{
		testTextNote("note", 0, "first"),
	}))
	d.annotSelected.Set("note")
	// Build the tester before openAnnotationEdit runs, so the DialogFor
	// content closure is first made while annotEditTab is still zero.
	tt := ui.NewTester(func() { d.annotationEditDialog() }, 600, 520)
	d.openAnnotationEdit(1, "note")
	d.annotEditText.Set("typed comment")
	tt.Frame()
	tt.ClickAt(ui.Point{X: 4, Y: 4})
	tt.Frame()
	tt.Close()
	if d.annotEdit.Peek() != "" {
		t.Fatalf("editor stayed open after outside click: %q", d.annotEdit.Peek())
	}
	if got, _ := s.doc.Get("note"); got.Content != "typed comment" {
		t.Errorf("outside click comment = %q, want %q", got.Content, "typed comment")
	}
	if d.annotSelected.Peek() != "" {
		t.Errorf("selection kept after outside click: %q", d.annotSelected.Peek())
	}

	// Escape still cancels without saving.
	d.openAnnotationEdit(1, "note")
	tt2 := ui.NewTester(func() { d.annotationEditDialog() }, 600, 520)
	defer tt2.Close()
	d.annotEditText.Set("escape discard")
	tt2.Frame()
	tt2.Key(0, ui.KeyEscape)
	tt2.Frame()
	if d.annotEdit.Peek() != "" {
		t.Fatalf("editor stayed open after Escape: %q", d.annotEdit.Peek())
	}
	if got, _ := s.doc.Get("note"); got.Content != "typed comment" {
		t.Errorf("Escape changed comment to %q, want %q", got.Content, "typed comment")
	}
}

// Dropping an annotation selection on the viewer flushes the session's pending
// companion write immediately instead of waiting for the debounce timer.
func TestAnnotationDeselectFlushesPendingSave(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "paper.pdf")
	doc := annot.NewDocument([]annot.Annotation{testHighlight("hl", 0, "initial")})
	if _, ok := doc.SetContent("hl", "pending write"); !ok {
		t.Fatal("SetContent failed")
	}
	s := &annotSession{
		tab: 1, path: path, doc: doc, ready: true,
		ref: annot.DocumentRef{Fingerprint: "fp", Name: "paper.pdf"},
	}
	d := newDemo()
	d.tabs.Set([]tab{newTab(1, path)})
	d.annotSessions[1] = s
	d.annotationSelected(1, "")
	data, err := os.ReadFile(annot.CompanionPath(path))
	if err != nil {
		t.Fatalf("companion file not written on deselect: %v", err)
	}
	if !strings.Contains(string(data), "pending write") || doc.Dirty() {
		t.Errorf("flushed companion dirty=%v content=%s", doc.Dirty(), data)
	}
}

// The annotations panel's title-bar delete-all button asks for a second
// confirmation. Cancel, Escape and clicking outside close the prompt without
// deleting anything; confirming deletes all GoGoPDF annotations of that tab's
// session in one undoable step, leaves native PDF annotations alone, clears
// the selection and any open comment editor, and flushes the companion file
// immediately.
func TestAnnotationClearAllRequiresConfirmationAndFlushes(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "paper.pdf")
	doc := annot.NewDocument([]annot.Annotation{
		testHighlight("hl", 0, "first"),
		testTextNote("note", 1, "second"),
	})
	s := &annotSession{
		tab: 1, path: path, doc: doc, ready: true,
		ref:    annot.DocumentRef{Fingerprint: "fp", Name: "paper.pdf"},
		native: []annot.NativeAnnotation{{Subtype: "Highlight", Type: annot.Highlight, Importable: true}},
	}
	d, _ := annotationTestDemo(path, doc)
	d.annotSessions[1] = s
	initial := doc.File(s.ref)
	if err := annot.Save(path, &initial); err != nil {
		t.Fatalf("seed companion file: %v", err)
	}

	tt := ui.NewTester(func() {
		d.newAnnotRows()
		d.annotationsPanel()
		d.annotationClearAllDialog()
	}, 480, 820)
	defer tt.Close()
	tt.Frame()

	if d.annotationClearAllDisabled() {
		t.Fatal("delete-all button disabled with annotations present")
	}
	openPrompt := func() {
		t.Helper()
		if err := tt.Click(locales.AnnotationClearAll()); err != nil {
			t.Fatalf("click delete-all title button: %v", err)
		}
		tt.Frame()
		if d.annotClearAll.Peek() == nil {
			t.Fatal("delete-all button did not open the confirmation prompt")
		}
		if !tt.HasText(locales.AnnotationClearAllBody(2)) {
			t.Fatalf("prompt texts %q lack count explanation %q", tt.Texts(), locales.AnnotationClearAllBody(2))
		}
		if s.doc.Count() != 2 {
			t.Fatal("opening the prompt deleted annotations before confirmation")
		}
	}

	// Cancel closes the prompt and keeps every annotation.
	openPrompt()
	if err := tt.Click(locales.Cancel()); err != nil {
		t.Fatalf("click Cancel: %v", err)
	}
	tt.Frame()
	if d.annotClearAll.Peek() != nil || s.doc.Count() != 2 {
		t.Fatalf("Cancel: prompt=%v count=%d", d.annotClearAll.Peek(), s.doc.Count())
	}

	// Escape closes the prompt without deleting.
	openPrompt()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if d.annotClearAll.Peek() != nil || s.doc.Count() != 2 {
		t.Fatalf("Escape: prompt=%v count=%d", d.annotClearAll.Peek(), s.doc.Count())
	}

	// Pressing outside the prompt closes it without deleting.
	openPrompt()
	tt.ClickAt(ui.Point{X: 4, Y: 4})
	tt.Frame()
	if d.annotClearAll.Peek() != nil || s.doc.Count() != 2 {
		t.Fatalf("outside press: prompt=%v count=%d", d.annotClearAll.Peek(), s.doc.Count())
	}

	// Confirming deletes and persists at once, without waiting for the
	// debounce timer, and drops selection and any open comment editor.
	d.openAnnotationEdit(1, "hl")
	d.annotEditText.Set("draft that must not be saved")
	d.annotSelected.Set("hl")
	openPrompt()
	if err := tt.Click(locales.AnnotationClearAllConfirm()); err != nil {
		t.Fatalf("click confirm delete-all: %v", err)
	}
	tt.Frame()
	if d.annotClearAll.Peek() != nil {
		t.Error("confirmation prompt stayed open after confirming")
	}
	if s.doc.Count() != 0 || !d.annotationClearAllDisabled() {
		t.Errorf("after confirm: count=%d disabled=%v", s.doc.Count(), d.annotationClearAllDisabled())
	}
	if d.annotSelected.Peek() != "" {
		t.Errorf("selection kept after delete all: %q", d.annotSelected.Peek())
	}
	if d.annotEdit.Peek() != "" {
		t.Errorf("comment editor kept open after delete all: %q", d.annotEdit.Peek())
	}
	if len(s.native) != 1 {
		t.Errorf("native PDF annotations touched: %d", len(s.native))
	}
	saved, err := annot.Read(annot.CompanionPath(path))
	if err != nil {
		t.Fatalf("companion file not written immediately: %v", err)
	}
	if len(saved.Annotations) != 0 || doc.Dirty() {
		t.Errorf("flushed companion count=%d dirty=%v, want 0 and false", len(saved.Annotations), doc.Dirty())
	}

	// The whole deletion is one undo step.
	d.annotationUndo()
	if s.doc.Count() != 2 || d.annotationClearAllDisabled() {
		t.Fatalf("undo after delete all: count=%d disabled=%v, want 2 and enabled", s.doc.Count(), d.annotationClearAllDisabled())
	}
}

// Delete-all is disabled for an empty session, stays bound to the session
// whose button opened the prompt even if the followed tab changes, and its
// pending prompt closes if that tab is dropped.
func TestAnnotationClearAllTargetsAskedTabAndSkipsEmpty(t *testing.T) {
	onePath := nativePath("C:/docs/one.pdf")
	d, s1 := annotationTestDemo(onePath, annot.NewDocument(nil))
	doc2 := annot.NewDocument([]annot.Annotation{testHighlight("hl2", 0, "two")})
	s2 := &annotSession{tab: 2, doc: doc2, ready: true}
	d.tabs.Set([]tab{newTab(1, onePath), newTab(2, nativePath("C:/docs/two.pdf"))})
	d.annotSessions[2] = s2

	tt := ui.NewTester(func() { d.newAnnotRows(); d.annotationsPanel() }, 360, 640)
	defer tt.Close()
	tt.Frame()
	if !d.annotationClearAllDisabled() {
		t.Fatal("delete-all enabled for an empty document")
	}
	_ = tt.Click(locales.AnnotationClearAll())
	tt.Frame()
	if d.annotClearAll.Peek() != nil {
		t.Fatal("clicking the disabled delete-all button opened a prompt")
	}

	// While a prompt for tab 1 is open, switching the followed tab to tab 2
	// does not redirect the confirmation to tab 2.
	s1.doc = annot.NewDocument([]annot.Annotation{testHighlight("hl1", 0, "one")})
	d.askAnnotationClearAll()
	if ask := d.annotClearAll.Peek(); ask == nil || ask.tab != 1 || ask.count != 1 {
		t.Fatalf("ask = %+v, want tab 1 count 1", d.annotClearAll.Peek())
	}
	d.active.Set(1)
	d.confirmAnnotationClearAll()
	if s1.doc.Count() != 0 {
		t.Errorf("tab 1 count after confirm = %d, want 0", s1.doc.Count())
	}
	if doc2.Count() != 1 {
		t.Errorf("tab 2 annotations were deleted by tab 1's confirmation: count=%d", doc2.Count())
	}

	// Closing a tab with a pending prompt dismisses the prompt.
	d.active.Set(0)
	s1.doc = annot.NewDocument([]annot.Annotation{testHighlight("hl3", 0, "three")})
	d.askAnnotationClearAll()
	if d.annotClearAll.Peek() == nil {
		t.Fatal("expected prompt for refilled tab 1 before dropping it")
	}
	d.dropAnnotations(1)
	if d.annotClearAll.Peek() != nil {
		t.Fatal("dropping tab 1 left its delete-all prompt open")
	}
}

// The export report names the copy, counts the exported annotations and lists
// each skipped annotation with its localised reason; an error shows instead of
// the report.
func TestAnnotationExportDialogReportsOutcome(t *testing.T) {
	d := newDemo()
	dest := filepath.Join("C:", "docs", "paper-annotated.pdf")
	d.annotExport.Set(&annotExportState{
		Destination: dest,
		Report: pdf.NativeExportReport{
			Destination: dest,
			Exported:    []pdf.NativeExportItem{{ID: "hl", Page: 0, Type: annot.Highlight, Subtype: "Highlight"}},
			Skipped: []pdf.NativeExportSkip{
				{ID: "line", Page: 0, Type: annot.Line, Reason: "PDFium cannot create native Line annotations"},
				{ID: "arrow", Page: 1, Type: annot.Arrow, Reason: "Arrow annotations have no PDF annotation subtype"},
			},
			Warnings: []string{"hl: colour could not be applied"},
		},
	})
	tt := ui.NewTester(func() { d.annotationExportDialog() }, 600, 560)
	for _, text := range []string{
		locales.AnnotationExportTitle(),
		locales.AnnotationExportDone(1, filepath.Base(dest)),
		locales.AnnotationExportSkipped(),
		locales.AnnotationExportSkippedItem(annotationTypeName(annot.Line), 1, locales.AnnotationSkipLine()),
		locales.AnnotationExportSkippedItem(annotationTypeName(annot.Arrow), 2, locales.AnnotationSkipArrow()),
		locales.AnnotationExportWarnings(),
		"hl: colour could not be applied",
		locales.Close(),
	} {
		if !tt.HasText(text) {
			t.Errorf("report texts %q, want %q", tt.Texts(), text)
		}
	}
	if err := tt.Click(locales.Close()); err != nil {
		t.Fatalf("close report: %v", err)
	}
	tt.Frame()
	if d.annotExport.Peek() != nil {
		t.Errorf("report stayed open after Close: %+v", d.annotExport.Peek())
	}
	tt.Close()

	// A failed export shows the error.
	d.annotExport.Set(&annotExportState{Destination: dest, Err: "disk full"})
	tt = ui.NewTester(func() { d.annotationExportDialog() }, 600, 400)
	defer tt.Close()
	if !tt.HasText(locales.AnnotationExportFailed("disk full")) {
		t.Errorf("error dialog texts %q, want the failure message", tt.Texts())
	}
	if tt.HasText(locales.AnnotationExportSkipped()) {
		t.Errorf("error dialog texts %q show a skip list", tt.Texts())
	}
}

// The default export name adds -annotated to the document's name.
func TestExportDefaultName(t *testing.T) {
	for _, tc := range []struct{ path, want string }{
		{nativePath("C:/docs/paper.pdf"), "paper-annotated.pdf"},
		{nativePath("C:/docs/report.final.PDF"), "report.final-annotated.pdf"},
		{nativePath("C:/docs/.pdf"), "document-annotated.pdf"},
	} {
		if got := exportDefaultName(tc.path); got != tc.want {
			t.Errorf("exportDefaultName(%q) = %q, want %q", tc.path, got, tc.want)
		}
	}
}

// A tab's annotation session saves the companion file next to the PDF, loads
// it again for the same document, and restores it when the PDF is moved.
func TestAnnotationSessionSavesLoadsAndRecovers(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "paper.pdf")
	data := []byte("%PDF-1.7 annotation companion test v1\n")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	fp, err := annot.FingerprintFile(path)
	if err != nil {
		t.Fatal(err)
	}

	// A fresh tab starts with an empty session; creating an annotation saves
	// the companion file at once when the window is unavailable.
	d, s := annotationTestDemo(path, nil)
	s.path = path
	d.annotPrepare(s, s.epoch, fp, nil)
	if !s.ready || s.doc == nil || s.doc.Count() != 0 || s.storeErr != nil {
		t.Fatalf("prepared session: ready=%v storeErr=%v", s.ready, s.storeErr)
	}
	d.annotationCreated(1, testHighlight("", 0, "kept across opens"))
	companion := path + annot.CompanionSuffix
	if _, err := os.Stat(companion); err != nil {
		t.Fatalf("companion file was not written: %v", err)
	}
	file, err := annot.Load(path, fp)
	if err != nil {
		t.Fatalf("load companion: %v", err)
	}
	if file.Version != annot.StoreVersion || file.Document.Fingerprint != fp || len(file.Annotations) != 1 || file.Annotations[0].Content != "kept across opens" {
		t.Fatalf("companion content = %+v", file)
	}
	if s.doc.Dirty() {
		t.Error("the session stayed dirty after saving")
	}

	// Opening the same PDF again loads the saved annotations.
	d2, s2 := annotationTestDemo(path, nil)
	s2.path = path
	d2.annotPrepare(s2, s2.epoch, fp, nil)
	if !s2.ready || s2.doc.Count() != 1 || s2.doc.List()[0].Content != "kept across opens" {
		t.Fatalf("reloaded session: ready=%v count=%d", s2.ready, s2.doc.Count())
	}
	if s2.notice != "" || s2.storeErr != nil || s2.fingerprintFile != nil {
		t.Fatalf("reloaded session: notice=%q storeErr=%v fingerprint=%v", s2.notice, s2.storeErr, s2.fingerprintFile)
	}

	// Moving the PDF leaves the companion behind; the session finds it by
	// fingerprint and saves it at the PDF's new path.
	moved := filepath.Join(dir, "renamed.pdf")
	if err := os.Rename(path, moved); err != nil {
		t.Fatal(err)
	}
	d3, s3 := annotationTestDemo(moved, nil)
	s3.path = moved
	d3.annotPrepare(s3, s3.epoch, fp, nil)
	if s3.doc.Count() != 1 || s3.doc.List()[0].Content != "kept across opens" {
		t.Fatalf("moved session: count=%d notice=%q", s3.doc.Count(), s3.notice)
	}
	if !strings.Contains(s3.notice, filepath.Base(companion)) {
		t.Errorf("moved session notice = %q, want the recovered file name %q", s3.notice, filepath.Base(companion))
	}
	movedCompanion := moved + annot.CompanionSuffix
	if _, err := os.Stat(movedCompanion); err != nil {
		t.Fatalf("recovered companion was not saved at the new path: %v", err)
	}
	restored, err := annot.Load(moved, fp)
	if err != nil || len(restored.Annotations) != 1 {
		t.Fatalf("companion at new path: %v, %d annotations", err, len(restored.Annotations))
	}
}

// A companion file saved for another version of the PDF opens a keep-or-
// discard prompt: keeping loads its annotations under the current
// fingerprint, discarding leaves the file alone.
func TestAnnotationFingerprintPromptKeepAndDiscard(t *testing.T) {
	setup := func(t *testing.T) (dir, path, oldFP string) {
		t.Helper()
		dir = t.TempDir()
		path = filepath.Join(dir, "paper.pdf")
		if err := os.WriteFile(path, []byte("%PDF-1.7 version one\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		oldFP, err := annot.FingerprintFile(path)
		if err != nil {
			t.Fatal(err)
		}
		// Save annotations for version one.
		d, s := annotationTestDemo(path, nil)
		s.path = path
		d.annotPrepare(s, s.epoch, oldFP, nil)
		d.annotationCreated(1, testHighlight("", 0, "from version one"))
		// The PDF changes on disk.
		if err := os.WriteFile(path, []byte("%PDF-1.7 version two\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		newFP, err := annot.FingerprintFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if newFP == oldFP {
			t.Fatal("the fixture's two versions have the same fingerprint")
		}
		return dir, path, oldFP
	}

	t.Run("keep", func(t *testing.T) {
		_, path, oldFP := setup(t)
		newFP, err := annot.FingerprintFile(path)
		if err != nil {
			t.Fatal(err)
		}
		d, s := annotationTestDemo(path, nil)
		s.path = path
		d.annotPrepare(s, s.epoch, newFP, nil)
		if s.fingerprintFile == nil || s.doc.Count() != 0 {
			t.Fatalf("mismatch: fingerprintFile=%v count=%d", s.fingerprintFile != nil, s.doc.Count())
		}
		ask := d.annotFingerprint.Peek()
		if ask == nil || ask.tab != 1 || ask.resolved {
			t.Fatalf("fingerprint prompt = %+v, want an open prompt for tab 1", ask)
		}
		tt := ui.NewTester(func() { d.annotationFingerprintDialog() }, 600, 420)
		defer tt.Close()
		for _, text := range []string{locales.AnnotationFingerprintTitle(), locales.AnnotationFingerprintBody(), locales.AnnotationKeep(), locales.AnnotationDiscard()} {
			if !tt.HasText(text) {
				t.Errorf("prompt texts %q, want %q", tt.Texts(), text)
			}
		}
		if err := tt.Click(locales.AnnotationKeep()); err != nil {
			t.Fatalf("keep annotations: %v", err)
		}
		tt.Frame()
		if d.annotFingerprint.Peek() != nil || s.fingerprintFile != nil {
			t.Fatalf("prompt stayed open after keeping: %+v", d.annotFingerprint.Peek())
		}
		if s.doc.Count() != 1 || s.doc.List()[0].Content != "from version one" {
			t.Fatalf("kept annotations: count=%d", s.doc.Count())
		}
		file, err := annot.Load(path, newFP)
		if err != nil {
			t.Fatalf("companion was not rewritten under the new fingerprint: %v", err)
		}
		if file.Annotations[0].Content != "from version one" {
			t.Errorf("rewritten companion = %+v", file.Annotations)
		}
		// The old companion is replaced, not duplicated.
		if _, err := annot.Load(path, oldFP); !errors.Is(err, annot.ErrFingerprint) {
			t.Errorf("loading with the old fingerprint = %v, want a mismatch after keeping", err)
		}
	})

	t.Run("discard", func(t *testing.T) {
		_, path, oldFP := setup(t)
		companion := path + annot.CompanionSuffix
		before, err := os.ReadFile(companion)
		if err != nil {
			t.Fatal(err)
		}
		newFP, err := annot.FingerprintFile(path)
		if err != nil {
			t.Fatal(err)
		}
		d, s := annotationTestDemo(path, nil)
		s.path = path
		d.annotPrepare(s, s.epoch, newFP, nil)
		ask := d.annotFingerprint.Peek()
		if ask == nil {
			t.Fatal("no fingerprint prompt opened")
		}
		d.annotationResolveFingerprint(ask, false)
		if d.annotFingerprint.Peek() != nil || s.fingerprintFile != nil || s.doc.Count() != 0 {
			t.Fatalf("discarded: prompt=%v fingerprintFile=%v count=%d", d.annotFingerprint.Peek(), s.fingerprintFile != nil, s.doc.Count())
		}
		after, err := os.ReadFile(companion)
		if err != nil {
			t.Fatal(err)
		}
		if string(after) != string(before) {
			t.Error("discarding changed the companion file")
		}
		// Saving the empty session now replaces it under the current version.
		d.annotationCreated(1, testHighlight("", 0, "fresh start"))
		file, err := annot.Load(path, newFP)
		if err != nil || len(file.Annotations) != 1 || file.Annotations[0].Content != "fresh start" {
			t.Fatalf("fresh companion: %v %+v", err, file.Annotations)
		}
		if _, err := annot.Load(path, oldFP); !errors.Is(err, annot.ErrFingerprint) {
			t.Errorf("old fingerprint still loads: %v", err)
		}
	})
}

// An unreadable or newer companion file is reported in the panel and left
// untouched: annotations added in the session are not saved over it.
func TestAnnotationUnreadableCompanionIsLeftUntouched(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "paper.pdf")
	if err := os.WriteFile(path, []byte("%PDF-1.7 unreadable companion\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fp, err := annot.FingerprintFile(path)
	if err != nil {
		t.Fatal(err)
	}
	companion := path + annot.CompanionSuffix
	garbage := []byte("{ this is not json")
	if err := os.WriteFile(companion, garbage, 0o644); err != nil {
		t.Fatal(err)
	}

	d, s := annotationTestDemo(path, nil)
	s.path = path
	d.annotPrepare(s, s.epoch, fp, nil)
	if s.storeErr == nil || !s.ready || s.doc == nil || s.doc.Count() != 0 {
		t.Fatalf("corrupt load: storeErr=%v ready=%v", s.storeErr, s.ready)
	}
	d.annotationCreated(1, testHighlight("", 0, "must not be saved"))
	after, err := os.ReadFile(companion)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(garbage) {
		t.Fatal("an annotation change overwrote the unreadable companion file")
	}

	tt := ui.NewTester(func() { d.newAnnotRows(); d.annotationsPanel() }, 320, 640)
	defer tt.Close()
	if !tt.HasText(locales.AnnotationFileCorrupt()) {
		t.Errorf("panel texts %q, want the unreadable file message", tt.Texts())
	}

	// A companion written by a newer version gets its own message.
	s.storeErr = annot.ErrUnsupportedVersion
	d.annotBump()
	tt.Frame()
	if !tt.HasText(locales.AnnotationFileUnsupported()) {
		t.Errorf("panel texts %q, want the newer-version message", tt.Texts())
	}
}

// An unreadable companion file keeps its bytes; a valid JSON file from a newer
// store version is recognised as unsupported.
func TestAnnotationLoadRejectsNewerVersion(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "paper.pdf")
	if err := os.WriteFile(path, []byte("%PDF-1.7 newer store\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fp, err := annot.FingerprintFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(annot.File{
		Version:     annot.StoreVersion + 1,
		Document:    annot.DocumentRef{Fingerprint: fp, Name: "paper.pdf", Pages: 1},
		Annotations: []annot.Annotation{testHighlight("hl", 0, "future")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+annot.CompanionSuffix, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	d, s := annotationTestDemo(path, nil)
	s.path = path
	d.annotPrepare(s, s.epoch, fp, nil)
	if !errors.Is(s.storeErr, annot.ErrUnsupportedVersion) || s.doc.Count() != 0 {
		t.Fatalf("newer store: err=%v count=%d", s.storeErr, s.doc.Count())
	}
}

// Native PDF annotations listed for a tab import one at a time or all at once,
// and non-importable ones are refused with a notice of how many were imported.
func TestImportNativeAnnotations(t *testing.T) {
	path := nativePath("C:/docs/paper.pdf")
	d, s := annotationTestDemo(path, annot.NewDocument(nil))
	native := annot.NativeAnnotation{
		Page: 0, Index: 0, Subtype: "Highlight", Type: annot.Highlight, Importable: true,
		Geometry: annot.Geometry{Rects: []annot.Rect{{Left: 20, Bottom: 300, Right: 120, Top: 318}}},
		Style:    annot.Style{Color: annot.Palette[1], Opacity: 0.4},
		Content:  "marked in another reader",
	}
	link := annot.NativeAnnotation{Page: 0, Index: 1, Subtype: "Link", Importable: false, Reason: annot.NativeSkippedReason(annot.NativeAnnotation{Subtype: "Link"})}
	s.native = []annot.NativeAnnotation{native, link}

	d.importNativeAnnotation(1, link)
	if s.doc.Count() != 0 {
		t.Fatalf("importing a link added %d annotations", s.doc.Count())
	}
	d.importNativeAnnotation(1, native)
	if s.doc.Count() != 1 {
		t.Fatalf("importing one annotation left %d", s.doc.Count())
	}
	got := s.doc.List()[0]
	if got.Type != annot.Highlight || got.Content != native.Content || got.Style.Color != annot.Palette[1] {
		t.Errorf("imported annotation = %+v", got)
	}

	// Import all adds the remaining importable annotations and reports the count.
	d2, s2 := annotationTestDemo(path, annot.NewDocument(nil))
	s2.native = []annot.NativeAnnotation{native, link, {
		Page: 0, Index: 2, Subtype: "Square", Type: annot.Rectangle, Importable: true,
		Geometry: annot.Geometry{Rects: []annot.Rect{{Left: 30, Bottom: 40, Right: 120, Top: 100}}},
		Style:    annot.DefaultStyle(annot.Rectangle),
	}}
	d2.importAllNative(1)
	if s2.doc.Count() != 2 {
		t.Fatalf("import all added %d annotations, want 2", s2.doc.Count())
	}
	if s2.notice != locales.AnnotationImported(2) {
		t.Errorf("import all notice = %q, want %q", s2.notice, locales.AnnotationImported(2))
	}
}

// The native annotations section lists each annotation stored in the PDF with
// its page and either an import action or the reason it cannot be imported.
func TestAnnotationsPanelListsNativeAnnotations(t *testing.T) {
	d, s := annotationTestDemo(nativePath("C:/docs/paper.pdf"), annot.NewDocument(nil))
	link := annot.NativeAnnotation{Page: 0, Subtype: "Link", Importable: false}
	link.Reason = annot.NativeSkippedReason(link)
	s.native = []annot.NativeAnnotation{{
		Page: 1, Subtype: "Highlight", Type: annot.Highlight, Importable: true,
		Geometry: annot.Geometry{Rects: []annot.Rect{{Left: 20, Bottom: 300, Right: 120, Top: 318}}},
		Style:    annot.DefaultStyle(annot.Highlight),
		Content:  "pdf mark", Author: "Ada",
	}, link}

	tt := ui.NewTester(func() { d.newAnnotRows(); d.annotationsPanel() }, 320, 700)
	defer tt.Close()
	for _, text := range []string{
		locales.AnnotationNative(),
		locales.AnnotationImportAll(),
		annotationTypeName(annot.Highlight) + " · " + locales.Page(2),
		"Ada: pdf mark",
		"Link · " + locales.Page(1),
		locales.AnnotationNotImportable(locales.AnnotationReasonLink()),
	} {
		if !tt.HasText(text) {
			t.Errorf("panel texts %q, want %q", tt.Texts(), text)
		}
	}
}

// Non-note annotations edit a PDF comment (/Contents) that never paints into
// the page text: the dialog labels it and explains where it shows up. Text
// notes keep their own note wording without the comment-only hint.
func TestAnnotationEditDialogLabelsCommentByType(t *testing.T) {
	d, _ := annotationTestDemo(nativePath("C:/docs/paper.pdf"), annot.NewDocument([]annot.Annotation{
		testHighlight("hl", 0, "222"),
		testTextNote("note", 0, ""),
	}))
	d.openAnnotationEdit(1, "hl")
	tt := ui.NewTester(func() { d.annotationEditDialog() }, 600, 560)
	if !tt.HasExactText(locales.AnnotationReviewComment()) || !tt.HasText(locales.AnnotationReviewCommentHint()) {
		t.Fatalf("highlight editor texts %q, want PDF comment label and hint", tt.Texts())
	}
	tt.Close()

	d.openAnnotationEdit(1, "note")
	tt = ui.NewTester(func() { d.annotationEditDialog() }, 600, 560)
	defer tt.Close()
	if tt.HasExactText(locales.AnnotationReviewComment()) || tt.HasText(locales.AnnotationReviewCommentHint()) {
		t.Fatalf("text note editor showed non-note comment hint: %q", tt.Texts())
	}
	if !tt.Focused(locales.AnnotationComment()) {
		t.Fatalf("text note editor did not focus its comment field: %q", tt.Texts())
	}
}

// A new text note opens its editor as soon as it is placed; a shape does not.
func TestCreatingTextNoteOpensEditor(t *testing.T) {
	d, s := annotationTestDemo(nativePath("C:/docs/paper.pdf"), annot.NewDocument(nil))
	d.annotationCreated(1, testTextNote("", 0, ""))
	list := s.doc.List()
	if len(list) != 1 || list[0].Type != annot.TextNote {
		t.Fatalf("created annotations = %+v, want one text note", list)
	}
	if d.annotEdit.Peek() != list[0].ID || d.annotEditTab != 1 {
		t.Fatalf("editor = %q on tab %d, want the new note on tab 1", d.annotEdit.Peek(), d.annotEditTab)
	}
	// The dialog opens with the note's (empty) comment and saves what is typed.
	tt := ui.NewTester(func() { d.annotationEditDialog() }, 600, 520)
	if !tt.HasText(locales.AnnotationEditTitle()) {
		t.Fatalf("dialog texts %q, want the edit title", tt.Texts())
	}
	d.annotEditText.Set("note body")
	tt.Frame()
	if err := tt.Click(locales.AnnotationSave()); err != nil {
		t.Fatalf("save note: %v", err)
	}
	tt.Close()
	if got, _ := s.doc.Get(list[0].ID); got.Content != "note body" {
		t.Errorf("note content = %q, want %q", got.Content, "note body")
	}

	d.annotationCreated(1, testRectangle("", 0))
	if d.annotEdit.Peek() != "" {
		t.Errorf("creating a rectangle opened the editor for %q", d.annotEdit.Peek())
	}
}

// Escape clears the selection, then leaves the creation tool for the select
// tool, then leaves annotation mode; dialogs and focused text fields keep it.
func TestAnnotationEscapeShortcutCascade(t *testing.T) {
	d, _ := annotationTestDemo(nativePath("C:/docs/paper.pdf"), annot.NewDocument([]annot.Annotation{
		testHighlight("hl", 0, "marked"),
	}))
	d.annotStyles = savedAnnotationStyles()
	d.annotInit = true
	d.annotAppliedColor = d.annotColor.Peek()
	d.annotAppliedOpacity = d.annotOpacity.Peek()
	previous := rememberAnnotationStyles
	rememberAnnotationStyles = func(map[annot.Type]annot.Style) {}
	defer func() { rememberAnnotationStyles = previous }()

	shortcuts := func() {
		ui.Shortcut(0, ui.KeyEscape, d.annotationEscapeShortcut)
		d.newAnnotRows()
		d.annotationsPanel()
	}
	tt := ui.NewTester(shortcuts, 320, 640)
	defer tt.Close()

	d.chooseAnnotationTool(string(annot.Rectangle))
	d.annotSelected.Set("hl")
	d.annotSyncStyleControls()
	tt.Key(0, ui.KeyEscape)
	if d.annotSelected.Peek() != "" || d.annotTool.Peek() != string(annot.Rectangle) || !d.annotOn.Peek() {
		t.Fatalf("first Escape: selected=%q tool=%q on=%v, want only the selection cleared",
			d.annotSelected.Peek(), d.annotTool.Peek(), d.annotOn.Peek())
	}
	tt.Key(0, ui.KeyEscape)
	if d.annotTool.Peek() != "" || !d.annotOn.Peek() {
		t.Fatalf("second Escape: tool=%q on=%v, want the select tool in annotation mode", d.annotTool.Peek(), d.annotOn.Peek())
	}
	tt.Key(0, ui.KeyEscape)
	if d.annotOn.Peek() {
		t.Fatal("third Escape left annotation mode on")
	}

	// A dialog keeps Escape: the shortcut leaves both the mode and the dialog.
	d.setAnnotMode(true)
	d.openAnnotationEdit(1, "hl")
	d.annotationEscapeShortcut()
	if !d.annotOn.Peek() || d.annotEdit.Peek() != "hl" {
		t.Fatalf("Escape with the editor open: on=%v edit=%q, want both unchanged", d.annotOn.Peek(), d.annotEdit.Peek())
	}
	d.annotEdit.Set("")

	// A focused text field keeps Escape too.
	tt.Frame()
	if err := tt.Focus(locales.AnnotationSearch()); err != nil {
		t.Fatalf("focus search: %v", err)
	}
	d.annotationEscapeShortcut()
	if !d.annotOn.Peek() {
		t.Fatal("the Escape shortcut left annotation mode while the search field has the focus")
	}
	d.annotOn.Set(false)
}

// Known native not-importable reasons and palette colours are shown in the
// app's language; unknown reasons and custom colours keep their raw value.
func TestAnnotationNativeReasonAndColorNames(t *testing.T) {
	for reason, want := range map[string]string{
		"link annotations are part of the document navigation": locales.AnnotationReasonLink(),
		"FreeText annotations are not supported":               locales.AnnotationReasonFreeText(),
		"Squiggly annotations are not supported":               locales.AnnotationReasonSquiggly(),
		"Stamp annotations are not supported":                  locales.AnnotationReasonStamp(),
		"Polygon and PolyLine annotations are not supported":   locales.AnnotationReasonPolygon(),
		"Caret annotations are not supported":                  locales.AnnotationReasonCaret(),
		"Popup annotations belong to their parent annotation":  locales.AnnotationReasonPopup(),
		"unknown annotation subtype":                           locales.AnnotationReasonUnknown(),
		"Ink annotations are not supported":                    locales.AnnotationReasonUnsupported("Ink"),
		"some reason of another kind":                          "some reason of another kind",
	} {
		if got := annotationNativeReason(reason); got != want {
			t.Errorf("annotationNativeReason(%q) = %q, want %q", reason, got, want)
		}
	}
	names := []string{
		locales.AnnotationColorYellow(), locales.AnnotationColorGreen(), locales.AnnotationColorBlue(),
		locales.AnnotationColorPink(), locales.AnnotationColorPurple(), locales.AnnotationColorRed(),
	}
	for i, c := range annot.Palette {
		if got := annotationColorFilterName(c.Hex()); got != names[i] {
			t.Errorf("colour filter name of %s = %q, want %q", c.Hex(), got, names[i])
		}
	}
	if got := annotationColorFilterName("#123456"); got != "#123456" {
		t.Errorf("custom colour filter name = %q, want its hex value", got)
	}
	if got := annotationColorFilterName(""); got != locales.AnnotationAllColors() {
		t.Errorf("empty colour filter name = %q, want all colours", got)
	}
}

// Choosing a new colour while an annotation is selected updates both that
// annotation and the viewer's creation style. Previously the selected branch
// returned before pushing the mode to the viewer, so the next highlight was
// still drawn in the old colour even though the toolbar showed the new one.
func TestAnnotationColourChangeWithSelectionPushesCreationStyle(t *testing.T) {
	doc := annot.NewDocument(nil)
	redStyle := annot.DefaultStyle(annot.Highlight)
	redStyle.Color = annot.Palette[0]
	input := testHighlight("", 0, "first")
	input.Style = redStyle
	stored, err := doc.Add(input)
	if err != nil {
		t.Fatal(err)
	}
	d, s := annotationTestDemo("C:/docs/sample.pdf", doc)
	d.annotStyles = map[annot.Type]annot.Style{annot.Highlight: redStyle}
	d.annotOn.Set(true)
	d.annotTool.Set(string(annot.Highlight))
	d.annotInit = true
	d.annotColor.Set(redStyle.Color)
	d.annotAppliedColor = redStyle.Color
	previous := rememberAnnotationStyles
	rememberAnnotationStyles = func(map[annot.Type]annot.Style) {}
	defer func() { rememberAnnotationStyles = previous }()

	v := new(pdf.Viewer)
	v.SetAnnotations(s.doc.List())
	d.viewers[1] = v
	d.viewer = v
	d.annotPushMode()
	if !d.annotSelect(1, stored.ID) {
		t.Fatal("could not select annotation on viewer")
	}
	if got := v.AnnotationState().Style.Color; got != redStyle.Color {
		t.Fatalf("viewer creation colour before change = %v, want %v", got, redStyle.Color)
	}

	blue := annot.Palette[2]
	d.annotationChooseColor(blue)

	if got := v.AnnotationState().Style.Color; got != blue {
		t.Errorf("viewer creation colour after choosing blue with selection = %v, want blue %v", got, blue)
	}
	if a, ok := s.doc.Get(stored.ID); !ok || a.Style.Color != blue {
		t.Errorf("selected annotation colour = %+v (found=%v), want %v", a.Style.Color, ok, blue)
	}
	if d.annotStyles[annot.Highlight].Color != blue {
		t.Errorf("remembered default colour = %v, want %v", d.annotStyles[annot.Highlight].Color, blue)
	}
	if d.annotSelected.Peek() != stored.ID {
		t.Errorf("application selection = %q, want %q preserved", d.annotSelected.Peek(), stored.ID)
	}
}
