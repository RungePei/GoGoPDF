package pdf

import (
	"testing"

	"github.com/RungePei/GoGoPDF/internal/annot"
)

// After creating a markup annotation the viewer keeps it selected. Pushing an
// updated creation style (what the application does on a swatch click) must
// update the colour of subsequently drawn annotations without dropping the
// current selection; switching tools still clears it.
func TestStyleOnlyModeUpdateKeepsSelectionAndDrawsNewStyle(t *testing.T) {
	env, created, _, _ := newAnnotTestEnv(t, 0, 0)
	v := env.v
	redStyle := annot.DefaultStyle(annot.Highlight)
	redStyle.Color = annot.Palette[0]
	blueStyle := redStyle
	blueStyle.Color = annot.Palette[2]

	v.SetAnnotationMode(AnnotationMode{Active: true, Tool: annot.Highlight, Style: redStyle})
	from, to := env.window(annot.Point{X: 56, Y: 327}), env.window(annot.Point{X: 120, Y: 327})
	env.view.Press(from, 0)
	env.view.MoveTo(to)
	env.view.Release(to)
	if len(*created) != 1 || (*created)[0].Style.Color != redStyle.Color {
		t.Fatalf("first highlight = %+v, want one red highlight", *created)
	}
	selected := v.AnnotationState().Selected
	if selected == "" {
		t.Fatal("newly created annotation was not selected")
	}

	// Same tool, new colour: a pure style update.
	v.SetAnnotationMode(AnnotationMode{Active: true, Tool: annot.Highlight, Style: blueStyle})
	if got := v.AnnotationState().Selected; got != selected {
		t.Fatalf("selection after style-only mode push = %q, want %q preserved", got, selected)
	}
	if got := v.AnnotationState().Style.Color; got != blueStyle.Color {
		t.Fatalf("viewer mode colour = %v, want blue %v", got, blueStyle.Color)
	}

	// Draw over the second text line ("The next" near y = 255): the new
	// annotation uses the blue creation style, not the previous red one.
	from2, to2 := env.window(annot.Point{X: 36, Y: 262}), env.window(annot.Point{X: 85, Y: 262})
	env.view.Press(from2, 0)
	env.view.MoveTo(to2)
	env.view.Release(to2)
	if len(*created) != 2 {
		t.Fatalf("created %d highlights, want 2", len(*created))
	}
	if (*created)[1].Style.Color != blueStyle.Color {
		t.Errorf("second highlight colour = %v, want blue %v", (*created)[1].Style.Color, blueStyle.Color)
	}

	// Switching to another tool is a real tool change and still clears selection.
	v.SetAnnotationMode(AnnotationMode{Active: true, Tool: annot.Rectangle, Style: redStyle})
	if got := v.AnnotationState().Selected; got != "" {
		t.Errorf("selection after tool switch = %q, want cleared", got)
	}
}
