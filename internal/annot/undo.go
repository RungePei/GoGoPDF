package annot

import "slices"

// History is a snapshot-based undo/redo stack for one document's annotations.
// Every recorded change is a complete annotation list, so undo and redo never
// depend on the order in which callers mutate their own copies. One History
// belongs to one document; different documents never share a stack.
type History struct {
	states [][]Annotation
	index  int
	limit  int
	// key identifies the last merged entry (for example one drag gesture).
	keys []string
}

// DefaultHistoryLimit bounds the number of undo steps kept per document.
const DefaultHistoryLimit = 200

// NewHistory returns a History whose initial state is current.
func NewHistory(current []Annotation) *History {
	return &History{
		states: [][]Annotation{cloneAll(current)},
		keys:   []string{""},
		limit:  DefaultHistoryLimit,
	}
}

func cloneAll(list []Annotation) []Annotation {
	if list == nil {
		return nil
	}
	out := make([]Annotation, len(list))
	for i, a := range list {
		out[i] = a.Clone()
	}
	return out
}

// Reset replaces the whole history with current as the only state.
func (h *History) Reset(current []Annotation) {
	h.states = [][]Annotation{cloneAll(current)}
	h.keys = []string{""}
	h.index = 0
}

// Record pushes next as a new state, dropping any redo states. A non-empty
// mergeKey equal to the previous entry's key replaces the current state
// instead of adding a step, so a continuous gesture shares one undo entry.
func (h *History) Record(next []Annotation, mergeKey string) {
	if h == nil {
		return
	}
	// Trim redo states after the current index.
	if h.index+1 < len(h.states) {
		h.states = h.states[:h.index+1]
		h.keys = h.keys[:h.index+1]
	}
	cloned := cloneAll(next)
	if mergeKey != "" && h.index > 0 && h.keys[h.index] == mergeKey {
		h.states[h.index] = cloned
		return
	}
	h.states = append(h.states, cloned)
	h.keys = append(h.keys, mergeKey)
	h.index = len(h.states) - 1
	if len(h.states) > h.limit+1 {
		drop := len(h.states) - (h.limit + 1)
		h.states = slices.Delete(h.states, 0, drop)
		h.keys = slices.Delete(h.keys, 0, drop)
		h.index -= drop
	}
}

// BreakMerge closes the current merge group: the next Record with the same
// mergeKey starts a new undo step instead of replacing the current one.
// Callers invoke it when a continuous gesture (a drag, a slider) ends.
func (h *History) BreakMerge() {
	if h == nil || h.index <= 0 || h.index >= len(h.keys) {
		return
	}
	h.keys[h.index] = ""
}

// Undo steps back one state and returns a copy of it.
func (h *History) Undo() ([]Annotation, bool) {
	if h == nil || h.index <= 0 {
		return nil, false
	}
	h.index--
	return cloneAll(h.states[h.index]), true
}

// Redo steps forward one state and returns a copy of it.
func (h *History) Redo() ([]Annotation, bool) {
	if h == nil || h.index+1 >= len(h.states) {
		return nil, false
	}
	h.index++
	return cloneAll(h.states[h.index]), true
}

// CanUndo and CanRedo report whether a step is available.
func (h *History) CanUndo() bool { return h != nil && h.index > 0 }
func (h *History) CanRedo() bool { return h != nil && h.index+1 < len(h.states) }

// Current returns a copy of the current state.
func (h *History) Current() []Annotation {
	if h == nil || len(h.states) == 0 {
		return nil
	}
	return cloneAll(h.states[h.index])
}
