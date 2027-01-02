package annot

import "fmt"

// NativeAnnotation is one annotation stored inside the PDF document itself,
// read without modifying the document. PDF annotations are free to use many
// subtypes; Type and Importable report which ones GoGoPDF understands.
type NativeAnnotation struct {
	Page          int      `json:"page"`
	Index         int      `json:"index"`
	Subtype       string   `json:"subtype"`
	Type          Type     `json:"type,omitempty"`
	Geometry      Geometry `json:"geometry,omitempty"`
	Style         Style    `json:"style"`
	Content       string   `json:"content,omitempty"`
	Author        string   `json:"author,omitempty"`
	Flags         uint     `json:"flags,omitempty"`
	HasAppearance bool     `json:"hasAppearance,omitempty"`
	// Importable reports whether the annotation can become a GoGoPDF
	// annotation. Reason explains why not when it is false.
	Importable bool   `json:"importable,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

// NativeSubtype returns the PDF annotation subtype name for t. Line and Arrow
// have no subtype PDFium can create, so they report false; the caller skips
// them and reports them as not exportable.
func NativeSubtype(t Type) (string, bool) {
	switch t {
	case Highlight:
		return "Highlight", true
	case Underline:
		return "Underline", true
	case Strikeout:
		return "Strikeout", true
	case TextNote:
		return "Text", true
	case Rectangle:
		return "Square", true
	case Ellipse:
		return "Circle", true
	case Ink:
		return "Ink", true
	default:
		return "", false
	}
}

// NativeType maps a PDF annotation subtype name to the GoGoPDF type that
// reproduces it. ok is false for subtypes GoGoPDF does not display, such as
// Link, Stamp, FreeText or Polygon.
func NativeType(subtype string) (t Type, ok bool) {
	switch subtype {
	case "Highlight":
		return Highlight, true
	case "Underline":
		return Underline, true
	case "Strikeout":
		return Strikeout, true
	case "Text":
		return TextNote, true
	case "Square":
		return Rectangle, true
	case "Circle":
		return Ellipse, true
	case "Line":
		return Line, true
	case "Ink":
		return Ink, true
	}
	return "", false
}

// NativeSkippedReason explains why a native annotation is not importable.
func NativeSkippedReason(n NativeAnnotation) string {
	if n.Type != "" {
		return ""
	}
	if n.Subtype == "" || n.Subtype == "Unknown" {
		return "unknown annotation subtype"
	}
	switch n.Subtype {
	case "Link":
		return "link annotations are part of the document navigation"
	case "FreeText":
		return "FreeText annotations are not supported"
	case "Squiggly":
		return "Squiggly annotations are not supported"
	case "Stamp":
		return "Stamp annotations are not supported"
	case "Polygon", "PolyLine":
		return "Polygon and PolyLine annotations are not supported"
	case "Caret":
		return "Caret annotations are not supported"
	case "Popup":
		return "Popup annotations belong to their parent annotation"
	default:
		return fmt.Sprintf("%s annotations are not supported", n.Subtype)
	}
}

// ToAnnotation converts an importable native annotation into a GoGoPDF
// annotation with a fresh identifier. It does not add the annotation to any
// document.
func (n NativeAnnotation) ToAnnotation() (Annotation, error) {
	if !n.Importable || n.Type == "" {
		reason := n.Reason
		if reason == "" {
			reason = NativeSkippedReason(n)
		}
		if reason == "" {
			reason = "not importable"
		}
		return Annotation{}, fmt.Errorf("%w: %s", ErrInvalid, reason)
	}
	a := Annotation{
		ID:       NewID(),
		Page:     n.Page,
		Type:     n.Type,
		Geometry: n.Geometry.Clone(),
		Style:    n.Style,
		Content:  n.Content,
	}
	if a.Style.Color == (Color{}) {
		a.Style.Color = DefaultColor(a.Type)
	}
	if a.Style.Opacity <= 0 {
		a.Style.Opacity = DefaultStyle(a.Type).Opacity
	}
	if err := a.Validate(); err != nil {
		return Annotation{}, err
	}
	return a, nil
}
