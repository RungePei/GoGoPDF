package main

import (
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/RungePei/GoGoPDF/internal/annot"
	"github.com/RungePei/GoGoPDF/locales"
	"github.com/RungePei/GoGoPDF/pdf"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// annotationTypeName is the name of an annotation type in the app's language.
func annotationTypeName(t annot.Type) string {
	switch t {
	case annot.Highlight:
		return locales.AnnotationHighlight()
	case annot.Underline:
		return locales.AnnotationUnderline()
	case annot.Strikeout:
		return locales.AnnotationStrikeout()
	case annot.TextNote:
		return locales.AnnotationTextNote()
	case annot.Rectangle:
		return locales.AnnotationRectangle()
	case annot.Ellipse:
		return locales.AnnotationEllipse()
	case annot.Line:
		return locales.AnnotationLine()
	case annot.Arrow:
		return locales.AnnotationArrow()
	case annot.Ink:
		return locales.AnnotationInk()
	default:
		return string(t)
	}
}

// annotationTypeIcon is the Lucide icon of an annotation type.
func annotationTypeIcon(t annot.Type) iconName {
	switch t {
	case annot.Highlight:
		return iconHighlight
	case annot.Underline:
		return iconUnderline
	case annot.Strikeout:
		return iconStrikeout
	case annot.TextNote:
		return iconTextNote
	case annot.Rectangle:
		return iconSquare
	case annot.Ellipse:
		return iconCircle
	case annot.Line:
		return iconLine
	case annot.Arrow:
		return iconArrowUpRight
	case annot.Ink:
		return iconPencil
	default:
		return iconAnnotations
	}
}

// annotationTypeFilters are the choices of the type filter: all types, then
// each type in toolbar order.
func annotationTypeFilters() []string {
	out := make([]string, 0, len(annot.AllTypes)+1)
	out = append(out, "")
	for _, t := range annot.AllTypes {
		out = append(out, string(t))
	}
	return out
}

// annotationFilterName names a type filter choice.
func annotationFilterName(value string) string {
	if value == "" {
		return locales.AnnotationAllTypes()
	}
	return annotationTypeName(annot.Type(value))
}

// annotationColorFilters are the choices of the colour filter: all colours,
// then the palette colours.
func annotationColorFilters() []string {
	out := make([]string, 0, len(annot.Palette)+1)
	out = append(out, "")
	for _, c := range annot.Palette {
		out = append(out, c.Hex())
	}
	return out
}

// annotationColorName names a palette colour in the app's language.
func annotationColorName(c annot.Color) (string, bool) {
	switch c {
	case annot.Palette[0]:
		return locales.AnnotationColorYellow(), true
	case annot.Palette[1]:
		return locales.AnnotationColorGreen(), true
	case annot.Palette[2]:
		return locales.AnnotationColorBlue(), true
	case annot.Palette[3]:
		return locales.AnnotationColorPink(), true
	case annot.Palette[4]:
		return locales.AnnotationColorPurple(), true
	case annot.Palette[5]:
		return locales.AnnotationColorRed(), true
	default:
		return "", false
	}
}

// annotationColorFilterName names a colour filter choice; colours outside the
// palette keep their hex value.
func annotationColorFilterName(value string) string {
	if value == "" {
		return locales.AnnotationAllColors()
	}
	if c, err := annot.ParseColor(value); err == nil {
		if name, ok := annotationColorName(c); ok {
			return name
		}
	}
	return value
}

// annotationSwatchLabel names a colour swatch for assistive technology.
func annotationSwatchLabel(c annot.Color) string {
	return locales.AnnotationColor() + " " + c.Hex()
}

// annotationBar is the second toolbar row shown in annotation mode: the
// select and creation tools, undo and redo, the colour swatches with the
// opacity slider, and the switch hiding the annotation overlay.
func (d *demo) annotationBar() {
	ui.Column().
		Style(s.Width(s.Fill), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border)).
		Material(toolbarGlass).
		Children(func() { d.annotationBarRow() })
}

func (d *demo) annotationBarRow() {
	ui.Toolbar(func() {
		toolbarGroup(func() {
			d.annotationToolButton("", locales.AnnotationSelectTool(), iconSelect)
			for _, t := range annot.AllTypes {
				d.annotationToolButton(string(t), annotationTypeName(t), annotationTypeIcon(t))
			}
		})
		toolbarGroup(func() {
			for _, c := range annot.Palette {
				d.annotationSwatch(c)
			}
			toolbarButton(locales.AnnotationCustomColor(), iconPlus).
				Disabled(func() bool {
					t, _, _ := d.annotStyleTarget()
					return t == ""
				}).
				OnClick(d.annotationOpenColorDialog)
		})
		ui.DynamicOn(d.annotationStyleKey, func(key string) {
			typ := annot.Type(key)
			if !typ.Valid() {
				typ = annot.Highlight
			}
			lo, hi := annot.OpacityRange(typ)
			ui.Slider(d.annotOpacity, lo, hi).
				Label(locales.AnnotationOpacity()).Tooltip(locales.AnnotationOpacity()).
				Style(s.Width(96), s.Shrink(0)).
				Disabled(func() bool { return !annot.Type(key).Valid() })
		})
		// The undo and redo buttons close the row before the overlay switch.
		// Their disabled state reads the revision signal, so a binding
		// re-evaluates whenever the followed tab's history changes.
		toolbarGroup(func() {
			toolbarButton(locales.AnnotationUndo(), iconUndo).
				Disabled(func() bool {
					_ = d.annotRev.Get()
					sess := d.annotSidebarSession()
					return sess == nil || sess.doc == nil || !sess.doc.CanUndo()
				}).
				OnClick(d.annotationUndo)
			toolbarButton(locales.AnnotationRedo(), iconRedo).
				Disabled(func() bool {
					_ = d.annotRev.Get()
					sess := d.annotSidebarSession()
					return sess == nil || sess.doc == nil || !sess.doc.CanRedo()
				}).
				OnClick(d.annotationRedo)
		})
		label := func() string {
			if d.annotHidden.Get() {
				return locales.AnnotationShow()
			}
			return locales.AnnotationHide()
		}
		ui.Button("").Label(label).Tooltip(label).
			Style(toolbarIconButtonStyle).
			OnClick(d.toggleAnnotationsHidden).
			Children(func() {
				ui.Show(func() bool { return d.annotHidden.Get() }, func() {
					toolbarIcon(iconEyeOff)
				}, func() {
					toolbarIcon(iconEye)
				})
			})
	}).Label(locales.AnnotationTools()).Style(s.Width(s.Fill), s.Justify(s.Center), s.Gap(space2), s.Padding(space1, chromeInset))
}

// annotationStyleKey names the style target type for the opacity slider's
// range, or "" when the style controls have no target. Reading both signals
// keeps the slider's range in step with the active tool and the selection.
func (d *demo) annotationStyleKey() string {
	_ = d.annotTool.Get()
	_ = d.annotSelected.Get()
	t, _, _ := d.annotStyleTarget()
	return string(t)
}

// annotationToolButton is one tool button of the annotation bar, marked while
// it is the active tool.
func (d *demo) annotationToolButton(tool, label string, name iconName) {
	toolbarToggle(label, name, func() bool { return d.annotOn.Get() && d.annotTool.Get() == tool }).
		OnClick(func() { d.chooseAnnotationTool(tool) })
}

// annotationSwatch is one palette colour button: a round swatch ringed in the
// accent while it is the colour of the style target.
func (d *demo) annotationSwatch(c annot.Color) {
	active := func() bool { return d.annotColor.Get() == c }
	label := annotationSwatchLabel(c)
	ui.ButtonBase().
		Style(
			s.Width(26), s.Height(26), s.Padding(0), s.Shrink(0),
			s.Radius(13), s.Justify(s.Center), s.Align(s.Center),
			designTransition,
			s.BorderWidth(1),
			s.BorderColor(func() s.Color {
				if active() {
					return s.Palette.Accent
				}
				return s.Palette.Border
			}),
			s.When(active, s.BorderWidth(2)),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
			s.Pressed(s.Opacity(0.75)),
			s.Disabled(s.Opacity(0.4)),
		).
		Label(label).Tooltip(label).
		Disabled(func() bool {
			t, _, _ := d.annotStyleTarget()
			return t == ""
		}).
		OnClick(func() { d.annotationChooseColor(c) }).
		Children(func() {
			ui.Box().Style(s.Width(16), s.Height(16), s.Radius(8), s.Background(s.RGB(c.R, c.G, c.B)))
		})
}

// annotRowKind tells a page heading row of the annotations panel from an
// annotation row.
type annotRowKind uint8

const (
	annotRowPage annotRowKind = iota
	annotRowAnnotation
)

// annotRow is one row of the annotations panel's list.
type annotRow struct {
	kind  annotRowKind
	key   string
	page  int
	annot annot.Annotation
}

// newAnnotRows makes the memo of the annotations panel's rows.
func (d *demo) newAnnotRows() {
	d.annotRows = ui.NewMemoFunc(d.buildAnnotRows, nil)
}

// buildAnnotRows lists the annotations of the tab the sidebar follows, in
// insertion order, grouped under a heading for each page, filtered by the
// panel's type, colour and search controls.
func (d *demo) buildAnnotRows() []annotRow {
	_ = d.annotRev.Get()
	_ = d.active.Get()
	_ = d.splitTab.Get()
	_ = d.sidebarPane.Get()
	query := strings.ToLower(strings.TrimSpace(d.annotSearch.Get()))
	typeFilter := annot.Type(d.annotFilterType.Get())
	colorFilter := d.annotFilterColor.Get()
	sess := d.annotSidebarSession()
	if sess == nil || sess.doc == nil {
		return nil
	}
	list := sess.doc.List()
	// Grouping relies on the page never going backwards: sort by page while
	// keeping the creation order inside a page, so an annotation added to an
	// earlier page after a later one still groups under its own page.
	slices.SortStableFunc(list, func(a, b annot.Annotation) int { return a.Page - b.Page })
	rows := make([]annotRow, 0, len(list)+4)
	lastPage := -1
	for _, a := range list {
		if typeFilter != "" && a.Type != typeFilter {
			continue
		}
		if colorFilter != "" && a.Style.Color.Hex() != colorFilter {
			continue
		}
		name := annotationTypeName(a.Type)
		if query != "" && !strings.Contains(strings.ToLower(a.Content), query) && !strings.Contains(strings.ToLower(name), query) {
			continue
		}
		if a.Page != lastPage {
			lastPage = a.Page
			rows = append(rows, annotRow{kind: annotRowPage, key: "page:" + strconv.Itoa(a.Page), page: a.Page})
		}
		rows = append(rows, annotRow{kind: annotRowAnnotation, key: "annotation:" + a.ID, annot: a})
	}
	return rows
}

// annotationsPanel is the annotations panel: search and filters above the
// document's GoGoPDF annotations grouped by page, then the annotations stored
// in the PDF itself, and the export action.
func (d *demo) annotationsPanel() {
	d.panelFrame(locales.Annotations(), func() {
		iconButton(locales.AnnotationClearAll(), iconTrash2).
			Disabled(d.annotationClearAllDisabled).
			OnClick(d.askAnnotationClearAll)
	}, func() {
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Padding(6), s.Gap(6)).Children(func() {
			field := ui.SearchField(d.annotSearch)
			field.Placeholder(locales.AnnotationSearchPlaceholder()).
				Label(locales.AnnotationSearch()).
				Style(s.Height(controlSize), s.Width(s.Fill))
			d.annotSearchField = field
			ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Align(s.Center)).Children(func() {
				ui.SelectNamed(d.annotFilterType, annotationTypeFilters(), annotationFilterName).
					Label(locales.AnnotationFilterType()).
					Style(s.Grow(1), s.MinWidth(0), s.Height(controlSize))
				ui.SelectNamed(d.annotFilterColor, annotationColorFilters(), annotationColorFilterName).
					Label(locales.AnnotationFilterColor()).
					Style(s.Grow(1), s.MinWidth(0), s.Height(controlSize))
			})
			ui.Dynamic(func() { d.annotationNotices() })
			ui.Show(func() bool { return len(d.annotRows.Get()) == 0 }, func() {
				ui.Text(func() string {
					_ = d.annotRev.Get()
					_ = d.active.Get()
					_ = d.splitTab.Get()
					_ = d.sidebarPane.Get()
					if sess := d.annotSidebarSession(); sess != nil && sess.doc != nil && sess.doc.Count() > 0 {
						return locales.AnnotationNoMatches()
					}
					return locales.AnnotationEmpty()
				}).Style(s.Padding(8), s.TextColor(s.Palette.TextMuted), s.FontSize(fontSecondary), s.LineHeight(1.35))
			})
			ui.List(d.annotRows, func(row annotRow) string { return row.key }, func(row annotRow, _ ui.ListRow) {
				d.annotationRow(row)
			}).Style(s.Grow(1))
			ui.Dynamic(func() { d.annotationNativeSection() })
			ui.Button(locales.AnnotationExport()).
				Style(s.Width(s.Fill), s.Height(controlSize)).
				Disabled(func() bool {
					sess := d.annotSidebarSession()
					return sess == nil || sess.doc == nil || !sess.ready || d.annotExportBusy.Get()
				}).
				OnClick(d.exportAnnotations)
		})
	})
}

// annotationNotices shows what the annotations panel must tell about the
// companion store of the tab the sidebar follows: an untouched unreadable
// file, a failed save, or a recovery notice.
func (d *demo) annotationNotices() {
	_ = d.annotRev.Get()
	_ = d.active.Get()
	_ = d.splitTab.Get()
	_ = d.sidebarPane.Get()
	sess := d.annotSidebarSession()
	if sess == nil {
		return
	}
	if sess.storeErr != nil {
		message := locales.AnnotationFileCorrupt()
		if errors.Is(sess.storeErr, annot.ErrUnsupportedVersion) {
			message = locales.AnnotationFileUnsupported()
		}
		ui.Text(message).Style(s.Width(s.Fill), s.FontSize(fontSecondary), s.TextColor(s.Palette.Danger), s.LineHeight(1.35))
	}
	if sess.saveErr != "" {
		ui.Text(locales.AnnotationSaveFailed(sess.saveErr)).Style(s.Width(s.Fill), s.FontSize(fontSecondary), s.TextColor(s.Palette.Danger), s.LineHeight(1.35))
	}
	if sess.notice != "" {
		ui.Text(sess.notice).Style(s.Width(s.Fill), s.FontSize(fontSecondary), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.35))
	}
}

// annotationRow draws one row of the annotations list: a page heading, or an
// annotation with its colour, type icon, comment and the edit and delete
// actions. Clicking an annotation reveals it in the document.
func (d *demo) annotationRow(row annotRow) {
	if row.kind == annotRowPage {
		ui.Text(locales.Page(row.page+1)).
			Style(s.Padding(6, 6, 2, 6), s.FontSize(fontSecondary), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
		return
	}
	a := row.annot
	tab := d.sidebarTabID()
	active := func() bool { return d.annotSelected.Get() == a.ID }
	typeName := annotationTypeName(a.Type)
	content := strings.TrimSpace(a.Content)
	label := typeName
	if content != "" {
		label += ": " + content
	}
	color := s.RGB(a.Style.Color.R, a.Style.Color.G, a.Style.Color.B)
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(2)).Children(func() {
		ui.ButtonBase().
			Style(
				s.Grow(1), s.MinWidth(0), s.Gap(6), s.Padding(6), s.Justify(s.Start), s.Align(s.Center),
				s.Radius(radiusItem), designTransition,
				s.Hover(s.Background(s.Palette.SurfaceHover)),
				s.Pressed(s.Background(s.Palette.SurfacePressed)),
				s.When(active, s.Background(s.Palette.SurfacePressed)),
			).
			Label(label).Tooltip(label).
			OnClick(func() { d.annotationGoTo(tab, a.ID) }).
			ContextMenu(func(m *ui.Menu) {
				addMenu(m,
					[]menuAction{{label: locales.AnnotationGoTo(), icon: iconChevronRight, run: func() { d.annotationGoTo(tab, a.ID) }}},
					[]menuAction{
						{label: locales.AnnotationEdit(), icon: iconPencil, run: func() { d.openAnnotationEdit(tab, a.ID) }},
						{label: locales.AnnotationDelete(), icon: iconTrash2, danger: true, run: func() { d.annotationDelete(tab, a.ID) }},
					},
				)
			}).
			Children(func() {
				ui.Box().Style(s.Width(4), s.Height(28), s.Radius(2), s.Background(color), s.Shrink(0))
				ui.Box().Style(s.Width(iconAction), s.Height(iconAction), s.Shrink(0), s.TextColor(color)).
					Children(func() { iconElement(annotationTypeIcon(a.Type), iconAction) })
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
					ui.Text(typeName).Style(s.FontSize(fontSecondary), s.FontWeight(s.Medium), s.SingleLine(true))
					if content != "" {
						ui.Text(content).Style(s.FontSize(fontSecondary), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
					}
				})
			})
		iconButton(locales.AnnotationEdit(), iconPencil).
			OnClick(func() { d.openAnnotationEdit(tab, a.ID) })
		iconButton(locales.AnnotationDelete(), iconTrash2).
			OnClick(func() { d.annotationDelete(tab, a.ID) })
	})
}

// annotationNativeSection lists the annotations stored in the PDF itself and
// offers to import the importable ones, with the reason for the others.
func (d *demo) annotationNativeSection() {
	_ = d.annotRev.Get()
	_ = d.active.Get()
	_ = d.splitTab.Get()
	_ = d.sidebarPane.Get()
	sess := d.annotSidebarSession()
	if sess == nil || len(sess.native) == 0 {
		return
	}
	importable := 0
	for _, n := range sess.native {
		if n.Importable {
			importable++
		}
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.Shrink(0)).Children(func() {
		ui.Divider()
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Text(locales.AnnotationNative()).
				Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(fontSecondary), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
			if importable > 0 {
				ui.Button(locales.AnnotationImportAll()).
					Style(s.Height(26), s.PaddingX(8), s.FontSize(fontSecondary), s.Shrink(0)).
					OnClick(func() { d.importAllNative(sess.tab) })
			}
		})
		ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(180)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				for _, n := range sess.native {
					d.nativeAnnotationRow(sess.tab, n)
				}
			})
		})
	})
}

// nativeAnnotationRow is one annotation stored in the PDF: its type and page,
// its comment or why GoGoPDF cannot import it, and the import action.
func (d *demo) nativeAnnotationRow(tab uint64, n annot.NativeAnnotation) {
	name := n.Subtype
	if n.Type != "" {
		name = annotationTypeName(n.Type)
	}
	content := strings.TrimSpace(n.Content)
	if n.Author != "" {
		content = strings.TrimSpace(n.Author + ": " + content)
	}
	label := name + " · " + locales.Page(n.Page+1)
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Padding(4, 6), s.Radius(radiusSmall)).
		Children(func() {
			if n.Type != "" {
				color := s.RGB(n.Style.Color.R, n.Style.Color.G, n.Style.Color.B)
				ui.Box().Style(s.Width(iconAction), s.Height(iconAction), s.Shrink(0), s.TextColor(color)).
					Children(func() { iconElement(annotationTypeIcon(n.Type), iconAction) })
			} else {
				ui.Box().Style(s.Width(iconAction), s.Height(iconAction), s.Shrink(0), s.TextColor(s.Palette.TextMuted)).
					Children(func() { iconElement(iconAnnotations, iconAction) })
			}
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
				ui.Text(label).Style(s.FontSize(fontSecondary), s.FontWeight(s.Medium), s.SingleLine(true))
				switch {
				case !n.Importable:
					reason := n.Reason
					if reason == "" {
						reason = annot.NativeSkippedReason(n)
					}
					ui.Text(locales.AnnotationNotImportable(annotationNativeReason(reason))).
						Style(s.FontSize(fontSecondary), s.TextColor(s.Palette.TextMuted), s.MaxLines(2))
				case content != "":
					ui.Text(content).Style(s.FontSize(fontSecondary), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				}
			})
			if n.Importable {
				iconButton(locales.AnnotationImport(), iconDownload).
					OnClick(func() { d.importNativeAnnotation(tab, n) })
			}
		})
}

// annotationNativeReason translates the domain's reason a native annotation
// cannot be imported; reasons it does not know pass through unchanged.
func annotationNativeReason(reason string) string {
	switch reason {
	case "link annotations are part of the document navigation":
		return locales.AnnotationReasonLink()
	case "FreeText annotations are not supported":
		return locales.AnnotationReasonFreeText()
	case "Squiggly annotations are not supported":
		return locales.AnnotationReasonSquiggly()
	case "Stamp annotations are not supported":
		return locales.AnnotationReasonStamp()
	case "Polygon and PolyLine annotations are not supported":
		return locales.AnnotationReasonPolygon()
	case "Caret annotations are not supported":
		return locales.AnnotationReasonCaret()
	case "Popup annotations belong to their parent annotation":
		return locales.AnnotationReasonPopup()
	case "unknown annotation subtype":
		return locales.AnnotationReasonUnknown()
	}
	const suffix = " annotations are not supported"
	if subtype, ok := strings.CutSuffix(reason, suffix); ok && subtype != "" {
		return locales.AnnotationReasonUnsupported(subtype)
	}
	return reason
}

// annotationSkippedReason translates the reason an annotation was left out of
// an exported PDF copy where the app knows a clearer wording of its own.
func annotationSkippedReason(skip pdf.NativeExportSkip) string {
	switch skip.Type {
	case annot.Line:
		return locales.AnnotationSkipLine()
	case annot.Arrow:
		return locales.AnnotationSkipArrow()
	default:
		return skip.Reason
	}
}

// annotationEditDialog edits the comment of an annotation.
func (d *demo) annotationEditDialog() {
	ui.DialogFor(d.annotEdit, func(id string, panel ui.Element) {
		panel.Style(s.Width(460), s.MaxWidth(560), s.Gap(12)).Material(overlayGlass).
			OnPressOutside(func() {
				// Escape and Cancel are not outside presses; Save is inside the
				// panel. Only an outside press lands here after DialogFor has
				// cleared annotEdit, so save the typed comment like Save does.
				// Read annotEditTab when the press runs: the DialogFor content
				// closure can predate openAnnotationEdit setting annotEditTab.
				if d.annotEdit.Peek() == "" {
					d.saveAnnotationEditFor(d.annotEditTab, id)
				}
			})
		label := locales.AnnotationComment()
		placeholder := locales.AnnotationCommentPlaceholder()
		hint := ""
		if sess := d.annotSessionFor(d.annotEditTab); sess != nil && sess.doc != nil {
			if a, ok := sess.doc.Get(id); ok {
				if a.Type == annot.TextNote {
					placeholder = locales.AnnotationNotePlaceholder()
				} else {
					// Non-note annotations store Content as a PDF comment
					// (/Contents), never painted into the page itself.
					label = locales.AnnotationReviewComment()
					placeholder = locales.AnnotationReviewCommentPlaceholder()
					hint = locales.AnnotationReviewCommentHint()
				}
			}
		}
		ui.Text(locales.AnnotationEditTitle()).Style(s.FontSize(fontTitle), s.FontWeight(s.Semibold))
		field := ui.Field(label, func() {
			ui.TextArea(d.annotEditText).
				Placeholder(placeholder).
				OnSubmit(func() { d.saveAnnotationEdit(id) }).
				Label(label).
				Style(s.Width(s.Fill), s.MinHeight(120), s.MaxHeight(260)).
				AutoFocus()
		})
		field.Style(s.Width(s.Fill))
		if hint != "" {
			field.Description(hint)
		}
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Button(locales.Cancel()).Style(s.Height(controlSize), s.PaddingX(12)).
				OnClick(func() { d.annotEdit.Set("") })
			ui.Button(locales.AnnotationSave()).Style(s.Height(controlSize), s.PaddingX(12), s.TextColor(s.Palette.Accent), s.FontWeight(s.Medium)).
				OnClick(func() { d.saveAnnotationEdit(id) })
		})
	})
}

// annotationColorDialog asks for a colour as a hex value for the style target.
func (d *demo) annotationColorDialog() {
	ui.Dialog(d.annotColorOpen, func(panel ui.Element) {
		panel.Style(s.Width(360), s.MaxWidth(440), s.Gap(12)).Material(overlayGlass)
		ui.Text(locales.AnnotationCustomColorTitle()).Style(s.FontSize(fontTitle), s.FontWeight(s.Semibold))
		ui.TextInput(d.annotColorHex).
			OnSubmit(d.applyAnnotationColor).
			Label(locales.AnnotationColorHex()).
			Placeholder(locales.AnnotationColorHexPlaceholder()).
			Style(s.Height(controlSize), s.Width(s.Fill)).
			AutoFocus()
		ui.Show(func() bool { return d.annotColorErr.Get() != "" }, func() {
			ui.Text(func() string { return d.annotColorErr.Get() }).
				Style(s.FontSize(fontSecondary), s.TextColor(s.Palette.Danger))
		})
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Button(locales.Cancel()).Style(s.Height(controlSize), s.PaddingX(12)).
				OnClick(func() { d.annotColorOpen.Set(false) })
			ui.Button(locales.AnnotationApply()).Style(s.Height(controlSize), s.PaddingX(12), s.TextColor(s.Palette.Accent), s.FontWeight(s.Medium)).
				OnClick(d.applyAnnotationColor)
		})
	})
}

// annotationExportDialog reports what an export wrote and skipped, and where
// the copy was saved.
func (d *demo) annotationExportDialog() {
	ui.DialogFor(d.annotExport, func(st *annotExportState, panel ui.Element) {
		panel.Style(s.Width(440), s.MaxWidth(560), s.Gap(12)).Material(overlayGlass)
		ui.Text(locales.AnnotationExportTitle()).Style(s.FontSize(fontTitle), s.FontWeight(s.Semibold))
		if st.Err != "" {
			ui.Text(locales.AnnotationExportFailed(st.Err)).
				Style(s.FontSize(fontBody), s.TextColor(s.Palette.Danger), s.LineHeight(1.4))
		} else {
			ui.Text(locales.AnnotationExportDone(len(st.Report.Exported), filepath.Base(st.Destination))).
				Style(s.FontSize(fontBody), s.LineHeight(1.4))
			if len(st.Report.Skipped) > 0 {
				ui.Text(locales.AnnotationExportSkipped()).
					Style(s.FontSize(fontSecondary), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
				ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(160)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
						for _, skip := range st.Report.Skipped {
							ui.Text(locales.AnnotationExportSkippedItem(annotationTypeName(skip.Type), skip.Page+1, annotationSkippedReason(skip))).
								Style(s.FontSize(fontSecondary), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.35))
						}
					})
				})
			}
			if len(st.Report.Warnings) > 0 {
				ui.Text(locales.AnnotationExportWarnings()).
					Style(s.FontSize(fontSecondary), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
				ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
					for _, warning := range st.Report.Warnings {
						ui.Text(warning).Style(s.FontSize(fontSecondary), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.35))
					}
				})
			}
		}
		ui.Row().Style(s.Justify(s.End)).Children(func() {
			ui.Button(locales.Close()).Style(s.Height(controlSize), s.PaddingX(12)).
				OnClick(func() { d.annotExport.Set(nil) })
		})
	})
}

// annotationClearAllDialog asks for confirmation before deleting all
// GoGoPDF annotations of one document. Escape, pressing outside the panel and
// Cancel only close the prompt; the confirm button performs the deletion.
func (d *demo) annotationClearAllDialog() {
	ui.DialogFor(d.annotClearAll, func(ask *annotClearAllAsk, panel ui.Element) {
		panel.Style(s.Width(440), s.MaxWidth(540), s.Gap(12)).Material(overlayGlass)
		ui.Text(locales.AnnotationClearAllTitle()).Style(s.FontSize(fontTitle), s.FontWeight(s.Semibold))
		ui.Text(locales.AnnotationClearAllBody(ask.count)).
			Style(s.FontSize(fontBody), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.4))
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Button(locales.Cancel()).Style(s.Height(controlSize), s.PaddingX(12)).
				OnClick(func() { d.annotClearAll.Set(nil) })
			ui.Button(locales.AnnotationClearAllConfirm()).Style(s.Height(controlSize), s.PaddingX(12), s.TextColor(s.Palette.Danger), s.FontWeight(s.Medium)).
				OnClick(d.confirmAnnotationClearAll)
		})
	})
}

// annotationFingerprintDialog asks whether the annotations of a companion
// file saved for another version of the document are kept.
func (d *demo) annotationFingerprintDialog() {
	ui.DialogFor(d.annotFingerprint, func(ask *annotFingerprintAsk, panel ui.Element) {
		panel.Style(s.Width(460), s.MaxWidth(560), s.Gap(12)).Material(overlayGlass)
		ui.Text(locales.AnnotationFingerprintTitle()).Style(s.FontSize(fontTitle), s.FontWeight(s.Semibold))
		ui.Text(locales.AnnotationFingerprintBody()).
			Style(s.FontSize(fontBody), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.4))
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Button(locales.AnnotationDiscard()).Style(s.Height(controlSize), s.PaddingX(12)).
				OnClick(func() { d.annotationResolveFingerprint(ask, false) })
			ui.Button(locales.AnnotationKeep()).Style(s.Height(controlSize), s.PaddingX(12), s.TextColor(s.Palette.Accent), s.FontWeight(s.Medium)).
				OnClick(func() { d.annotationResolveFingerprint(ask, true) })
		})
	})
}
