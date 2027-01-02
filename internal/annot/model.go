// Package annot defines the annotation domain model, coordinate mapping,
// undo history, colours and the companion-file store. It has no UI or PDFium
// dependency: viewers and the application shell build on it.
package annot

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

// Type is the kind of an annotation. The values are stable in saved files.
type Type string

const (
	Highlight Type = "highlight"
	Underline Type = "underline"
	Strikeout Type = "strikeout"
	TextNote  Type = "text_note"
	Rectangle Type = "rectangle"
	Ellipse   Type = "ellipse"
	Line      Type = "line"
	Arrow     Type = "arrow"
	Ink       Type = "ink"
)

// AllTypes lists the supported annotation types in toolbar order.
var AllTypes = []Type{Highlight, Underline, Strikeout, TextNote, Rectangle, Ellipse, Line, Arrow, Ink}

// Valid reports whether t is a supported annotation type.
func (t Type) Valid() bool {
	switch t {
	case Highlight, Underline, Strikeout, TextNote, Rectangle, Ellipse, Line, Arrow, Ink:
		return true
	}
	return false
}

// IsMarkup reports whether t marks up selected text and uses text quads.
func (t Type) IsMarkup() bool {
	return t == Highlight || t == Underline || t == Strikeout
}

// IsShape reports whether t is a drag-created geometry annotation.
func (t Type) IsShape() bool {
	return t == Rectangle || t == Ellipse || t == Line || t == Arrow || t == Ink
}

// Source tells where an annotation came from. GoGoPDF annotations are stored
// in the companion file; native annotations belong to the PDF document.
type Source string

const (
	SourceGoGoPDF Source = "gogopdf"
	SourceNative  Source = "native"
)

// Point is a point in PDF page user space: points on the unrotated page with
// its origin at the bottom-left corner.
type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Rect is an axis-aligned rectangle in PDF page user space. Left is less than
// or equal to Right and Bottom is less than or equal to Top.
type Rect struct {
	Left   float64 `json:"left"`
	Bottom float64 `json:"bottom"`
	Right  float64 `json:"right"`
	Top    float64 `json:"top"`
}

// Normalized returns r with swapped edges put in order.
func (r Rect) Normalized() Rect {
	if r.Left > r.Right {
		r.Left, r.Right = r.Right, r.Left
	}
	if r.Bottom > r.Top {
		r.Bottom, r.Top = r.Top, r.Bottom
	}
	return r
}

// Width and Height return the rectangle's extent.
func (r Rect) Width() float64  { return r.Right - r.Left }
func (r Rect) Height() float64 { return r.Top - r.Bottom }

// Contains reports whether p lies inside r, grown by tol.
func (r Rect) Contains(p Point, tol float64) bool {
	return p.X >= r.Left-tol && p.X <= r.Right+tol && p.Y >= r.Bottom-tol && p.Y <= r.Top+tol
}

// Union returns the smallest rectangle covering both r and other.
func (r Rect) Union(other Rect) Rect {
	return Rect{
		Left:   min(r.Left, other.Left),
		Bottom: min(r.Bottom, other.Bottom),
		Right:  max(r.Right, other.Right),
		Top:    max(r.Top, other.Top),
	}
}

func (r Rect) isEmpty() bool { return r.Right <= r.Left || r.Top <= r.Bottom }

// Geometry holds the type-specific shape of an annotation in PDF page
// coordinates. Only the fields the type uses are set.
type Geometry struct {
	// Rects holds the line boxes of a text markup annotation or the single
	// bounding box of a rectangle or ellipse.
	Rects []Rect `json:"rects,omitempty"`
	// Start and End are the endpoints of a line or arrow.
	Start *Point `json:"start,omitempty"`
	End   *Point `json:"end,omitempty"`
	// Paths holds the complete point list of every ink stroke.
	Paths [][]Point `json:"paths,omitempty"`
	// Anchor is the icon anchor of a text note annotation.
	Anchor *Point `json:"anchor,omitempty"`
}

// Clone returns a deep copy of g.
func (g Geometry) Clone() Geometry {
	out := Geometry{}
	if g.Rects != nil {
		out.Rects = append([]Rect(nil), g.Rects...)
	}
	if g.Start != nil {
		p := *g.Start
		out.Start = &p
	}
	if g.End != nil {
		p := *g.End
		out.End = &p
	}
	if g.Anchor != nil {
		p := *g.Anchor
		out.Anchor = &p
	}
	if g.Paths != nil {
		out.Paths = make([][]Point, len(g.Paths))
		for i, path := range g.Paths {
			out.Paths[i] = append([]Point(nil), path...)
		}
	}
	return out
}

// Bounds returns the bounding rectangle of the geometry in PDF page
// coordinates. It returns the zero rectangle for an empty geometry.
func (g Geometry) Bounds() Rect {
	var box Rect
	set := false
	include := func(left, bottom, right, top float64) {
		if !set {
			box = Rect{Left: left, Bottom: bottom, Right: right, Top: top}
			set = true
			return
		}
		box = box.Union(Rect{Left: left, Bottom: bottom, Right: right, Top: top})
	}
	for _, r := range g.Rects {
		r = r.Normalized()
		if r.isEmpty() {
			continue
		}
		include(r.Left, r.Bottom, r.Right, r.Top)
	}
	if g.Start != nil && g.End != nil {
		include(min(g.Start.X, g.End.X), min(g.Start.Y, g.End.Y), max(g.Start.X, g.End.X), max(g.Start.Y, g.End.Y))
	}
	addPoint := func(p Point) { include(p.X, p.Y, p.X, p.Y) }
	if g.Anchor != nil {
		addPoint(*g.Anchor)
	}
	for _, path := range g.Paths {
		for _, p := range path {
			addPoint(p)
		}
	}
	return box
}

// Translate returns g moved by dx, dy PDF points.
func (g Geometry) Translate(dx, dy float64) Geometry {
	out := g.Clone()
	for i := range out.Rects {
		out.Rects[i].Left += dx
		out.Rects[i].Right += dx
		out.Rects[i].Bottom += dy
		out.Rects[i].Top += dy
	}
	if out.Start != nil {
		out.Start.X += dx
		out.Start.Y += dy
	}
	if out.End != nil {
		out.End.X += dx
		out.End.Y += dy
	}
	if out.Anchor != nil {
		out.Anchor.X += dx
		out.Anchor.Y += dy
	}
	for i := range out.Paths {
		for j := range out.Paths[i] {
			out.Paths[i][j].X += dx
			out.Paths[i][j].Y += dy
		}
	}
	return out
}

// TransformToBounds maps g from its current bounds to target. Shapes and ink
// scale their points; markup rectangles scale horizontally within each line.
func (g Geometry) TransformToBounds(target Rect) Geometry {
	from := g.Bounds()
	target = target.Normalized()
	if from.isEmpty() || from == target {
		return g.Clone()
	}
	sx := 1.0
	if from.Width() > 0 {
		sx = target.Width() / from.Width()
	}
	sy := 1.0
	if from.Height() > 0 {
		sy = target.Height() / from.Height()
	}
	mapPoint := func(p Point) Point {
		return Point{
			X: target.Left + (p.X-from.Left)*sx,
			Y: target.Bottom + (p.Y-from.Bottom)*sy,
		}
	}
	out := g.Clone()
	for i := range out.Rects {
		a := mapPoint(Point{X: out.Rects[i].Left, Y: out.Rects[i].Bottom})
		b := mapPoint(Point{X: out.Rects[i].Right, Y: out.Rects[i].Top})
		out.Rects[i] = Rect{Left: min(a.X, b.X), Bottom: min(a.Y, b.Y), Right: max(a.X, b.X), Top: max(a.Y, b.Y)}
	}
	if out.Start != nil {
		p := mapPoint(*out.Start)
		out.Start = &p
	}
	if out.End != nil {
		p := mapPoint(*out.End)
		out.End = &p
	}
	if out.Anchor != nil {
		p := mapPoint(*out.Anchor)
		out.Anchor = &p
	}
	for i := range out.Paths {
		for j := range out.Paths[i] {
			out.Paths[i][j] = mapPoint(out.Paths[i][j])
		}
	}
	return out
}

// Style holds how an annotation is painted.
type Style struct {
	Color   Color   `json:"color"`
	Opacity float64 `json:"opacity"` // 0..1
	Width   float64 `json:"width"`   // stroke width in PDF points
}

// Annotation is one annotation in the unified domain model. ID is the
// GoGoPDF identity; native PDF object identity is not stored here (native
// annotations are reported separately by the PDF adapter).
type Annotation struct {
	ID        string    `json:"id"`
	Page      int       `json:"page"` // zero-based page index
	Type      Type      `json:"type"`
	Geometry  Geometry  `json:"geometry"`
	Style     Style     `json:"style"`
	Content   string    `json:"content,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Clone returns a deep copy of a.
func (a Annotation) Clone() Annotation {
	a.Geometry = a.Geometry.Clone()
	return a
}

// NewID returns a random annotation identifier.
func NewID() string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		// A time-based fallback keeps IDs unique enough for one session.
		return fmt.Sprintf("a-%d", time.Now().UnixNano())
	}
	return "a-" + hex.EncodeToString(b[:])
}

// ErrInvalid reports an annotation that fails validation.
var ErrInvalid = errors.New("invalid annotation")

// Validate checks the annotation's identity, type and geometry.
func (a Annotation) Validate() error {
	if strings.TrimSpace(a.ID) == "" {
		return fmt.Errorf("%w: empty id", ErrInvalid)
	}
	return a.ValidateContent()
}

// ValidateContent checks everything Validate checks except the identifier. It
// is used for new annotations before the application assigns an ID.
func (a Annotation) ValidateContent() error {
	if a.Page < 0 {
		return fmt.Errorf("%w: negative page", ErrInvalid)
	}
	if !a.Type.Valid() {
		return fmt.Errorf("%w: unknown type %q", ErrInvalid, a.Type)
	}
	g := a.Geometry
	switch {
	case a.Type.IsMarkup():
		if len(g.Rects) == 0 {
			return fmt.Errorf("%w: %s needs rects", ErrInvalid, a.Type)
		}
		for _, r := range g.Rects {
			if r.isEmpty() {
				return fmt.Errorf("%w: %s has an empty rect", ErrInvalid, a.Type)
			}
		}
	case a.Type == Rectangle || a.Type == Ellipse:
		if len(g.Rects) != 1 || g.Rects[0].Normalized().isEmpty() {
			return fmt.Errorf("%w: %s needs one rect", ErrInvalid, a.Type)
		}
	case a.Type == Line || a.Type == Arrow:
		if g.Start == nil || g.End == nil {
			return fmt.Errorf("%w: %s needs endpoints", ErrInvalid, a.Type)
		}
	case a.Type == Ink:
		valid := false
		for _, path := range g.Paths {
			if len(path) >= 2 {
				valid = true
				break
			}
		}
		if !valid {
			return fmt.Errorf("%w: ink needs a stroke of two points", ErrInvalid)
		}
	case a.Type == TextNote:
		if g.Anchor == nil {
			return fmt.Errorf("%w: text note needs an anchor", ErrInvalid)
		}
	}
	if a.Style.Opacity < 0 || a.Style.Opacity > 1 || math.IsNaN(a.Style.Opacity) {
		return fmt.Errorf("%w: opacity out of range", ErrInvalid)
	}
	if a.Style.Width < 0 || math.IsNaN(a.Style.Width) {
		return fmt.Errorf("%w: negative width", ErrInvalid)
	}
	return nil
}

// Hit reports whether p lies on or inside the annotation, within tol PDF
// points. Filled and text annotations hit their area; lines, arrows and ink
// hit their strokes; text notes hit a small square around their anchor.
func (a Annotation) Hit(p Point, tol float64) bool {
	g := a.Geometry
	switch a.Type {
	case Highlight, Underline, Strikeout, Rectangle, Ellipse:
		for _, r := range g.Rects {
			if r.Normalized().Contains(p, tol) {
				return true
			}
		}
	case TextNote:
		if g.Anchor != nil {
			// The note icon is a 24-point square centred on its anchor, grown
			// by the caller's hit tolerance.
			half := 12 + tol
			return math.Abs(p.X-g.Anchor.X) <= half && math.Abs(p.Y-g.Anchor.Y) <= half
		}
	case Line, Arrow:
		if g.Start != nil && g.End != nil {
			return pointSegmentDistance(p, *g.Start, *g.End) <= tol+a.Style.Width/2
		}
	case Ink:
		for _, path := range g.Paths {
			for i := 1; i < len(path); i++ {
				if pointSegmentDistance(p, path[i-1], path[i]) <= tol+a.Style.Width/2 {
					return true
				}
			}
		}
	}
	return false
}

func pointSegmentDistance(p, a, b Point) float64 {
	dx, dy := b.X-a.X, b.Y-a.Y
	if dx == 0 && dy == 0 {
		return math.Hypot(p.X-a.X, p.Y-a.Y)
	}
	t := ((p.X-a.X)*dx + (p.Y-a.Y)*dy) / (dx*dx + dy*dy)
	t = max(0, min(1, t))
	q := Point{X: a.X + t*dx, Y: a.Y + t*dy}
	return math.Hypot(p.X-q.X, p.Y-q.Y)
}
