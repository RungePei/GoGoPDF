package pdf

import (
	"testing"

	"github.com/RungePei/GoGoPDF/internal/annot"
)

// A creation tool keeps its just-created annotation selected. Pressing a spot
// that is not that annotation clears the outer selection frame and its handles
// without creating an annotation on a plain click; a drag starts a new one.
func TestAnnotationCreationPressElsewhereClearsSelection(t *testing.T) {
	env, created, _, _ := newAnnotTestEnv(t, 0, 0)
	v := env.v
	var selCalls []string
	v.options.OnAnnotationSelect = func(id string) { selCalls = append(selCalls, id) }

	mode := AnnotationMode{Active: true, Tool: annot.Rectangle, Style: annot.DefaultStyle(annot.Rectangle)}
	v.SetAnnotationMode(mode)
	from, to := env.window(annot.Point{X: 60, Y: 120}), env.window(annot.Point{X: 160, Y: 200})
	env.view.Press(from, 0)
	env.view.MoveTo(to)
	env.view.Release(to)
	if len(*created) != 1 || len(v.annotList) != 1 {
		t.Fatalf("drawn annotations = %d/%d, want 1", len(*created), len(v.annotList))
	}
	storedID := v.annotList[0].ID
	if v.AnnotationState().Selected != storedID {
		t.Fatalf("selection after drawing = %q, want %q", v.AnnotationState().Selected, storedID)
	}

	// Re-applying the unchanged tool keeps the selection (contract of SetAnnotationMode).
	v.SetAnnotationMode(mode)
	blank := env.window(annot.Point{X: 250, Y: 350})
	env.view.Press(blank, 0)
	if v.AnnotationState().Selected != "" {
		t.Fatalf("press on non-annotation area kept selection %q", v.AnnotationState().Selected)
	}
	env.view.Release(blank)
	if v.AnnotationState().Selected != "" || len(*created) != 1 || v.annotGesture != nil {
		t.Fatalf("plain click elsewhere: selected=%q created=%d gesture=%v", v.AnnotationState().Selected, len(*created), v.annotGesture)
	}
	if len(selCalls) == 0 || selCalls[len(selCalls)-1] != "" {
		t.Fatalf("OnAnnotationSelect calls = %v, want trailing empty id", selCalls)
	}

	// A drag elsewhere starts the next shape cleanly and selects only the new one.
	a, b := env.window(annot.Point{X: 190, Y: 230}), env.window(annot.Point{X: 250, Y: 280})
	env.view.Press(a, 0)
	env.view.MoveTo(b)
	if v.AnnotationState().Selected != "" {
		t.Fatalf("selection still present during second draw: %q", v.AnnotationState().Selected)
	}
	env.view.Release(b)
	if len(*created) != 2 || len(v.annotList) != 2 || v.AnnotationState().Selected != v.annotList[1].ID {
		t.Fatalf("second draw: created=%d list=%d selected=%q", len(*created), len(v.annotList), v.AnnotationState().Selected)
	}
}
