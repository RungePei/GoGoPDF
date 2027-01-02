package annot

import "time"

// Document is the annotation session of one PDF tab: the current annotation
// list, its undo/redo history and the unsaved-changes flag. One Document
// belongs to one document; tabs never share sessions or histories. It is not
// safe for concurrent use: the UI thread mutates it and workers receive deep
// copies from List or File.
type Document struct {
	list    []Annotation
	history *History
	dirty   bool
	now     func() time.Time
}

// NewDocument starts a session with the given annotations. The initial list
// is the first history state and is not marked dirty.
func NewDocument(initial []Annotation) *Document {
	list := cloneAll(initial)
	if list == nil {
		list = []Annotation{}
	}
	return &Document{
		list:    list,
		history: NewHistory(list),
		now:     time.Now,
	}
}

// Replace swaps in a complete annotation list (for example after loading a
// companion file or accepting a native-annotation import) and resets the undo
// history. The new list is not marked dirty.
func (d *Document) Replace(list []Annotation) {
	d.list = cloneAll(list)
	if d.list == nil {
		d.list = []Annotation{}
	}
	d.history.Reset(d.list)
	d.dirty = false
}

// List returns a deep copy of all annotations in insertion order.
func (d *Document) List() []Annotation {
	return cloneAll(d.list)
}

// Count returns the number of annotations.
func (d *Document) Count() int { return len(d.list) }

// Page returns a deep copy of the annotations on page.
func (d *Document) Page(page int) []Annotation {
	var out []Annotation
	for _, a := range d.list {
		if a.Page == page {
			out = append(out, a.Clone())
		}
	}
	return out
}

// Get returns a deep copy of the annotation with id.
func (d *Document) Get(id string) (Annotation, bool) {
	i := d.index(id)
	if i < 0 {
		return Annotation{}, false
	}
	return d.list[i].Clone(), true
}

// index returns the position of id or -1.
func (d *Document) index(id string) int {
	for i := range d.list {
		if d.list[i].ID == id {
			return i
		}
	}
	return -1
}

func (d *Document) stamp() time.Time {
	if d.now != nil {
		return d.now().UTC()
	}
	return time.Now().UTC()
}

func (d *Document) record(mergeKey string) {
	d.history.Record(d.list, mergeKey)
	d.dirty = true
}

// Add validates and appends a, assigning an ID and timestamps when missing.
// It returns the stored copy.
func (d *Document) Add(a Annotation) (Annotation, error) {
	a = a.Clone()
	if a.ID == "" {
		a.ID = NewID()
	} else if d.index(a.ID) >= 0 {
		return Annotation{}, ErrInvalid
	}
	now := d.stamp()
	if a.CreatedAt.IsZero() {
		a.CreatedAt = now
	}
	a.UpdatedAt = now
	if err := a.Validate(); err != nil {
		return Annotation{}, err
	}
	d.list = append(d.list, a)
	d.record("")
	return a.Clone(), nil
}

// Update replaces the annotation with the same ID after validation. The
// creation time of the stored annotation is kept.
func (d *Document) Update(a Annotation) error {
	i := d.index(a.ID)
	if i < 0 {
		return ErrNotFound
	}
	a = a.Clone()
	if err := a.Validate(); err != nil {
		return err
	}
	if a.CreatedAt.IsZero() {
		a.CreatedAt = d.list[i].CreatedAt
	}
	a.UpdatedAt = d.stamp()
	d.list[i] = a
	d.record("")
	return nil
}

// Delete removes the annotation with id.
func (d *Document) Delete(id string) bool {
	i := d.index(id)
	if i < 0 {
		return false
	}
	d.list = append(d.list[:i], d.list[i+1:]...)
	d.record("")
	return true
}

// Clear removes every annotation as one undoable step and marks the document
// dirty. It reports whether anything was removed. Unlike Replace, Clear keeps
// the undo history so a confirmed delete-all can still be undone in the
// session. An already empty document records no history step.
func (d *Document) Clear() bool {
	if len(d.list) == 0 {
		return false
	}
	d.list = []Annotation{}
	d.record("")
	return true
}

// Translate moves the annotation by dx, dy PDF points. A non-empty mergeKey
// joins consecutive moves of the same kind into one undo step; callers break
// the group with BreakMerge when the gesture ends.
func (d *Document) Translate(id string, dx, dy float64, mergeKey string) (Annotation, bool) {
	i := d.index(id)
	if i < 0 || (dx == 0 && dy == 0) {
		return Annotation{}, false
	}
	next := d.list[i].Clone()
	next.Geometry = next.Geometry.Translate(dx, dy)
	next.UpdatedAt = d.stamp()
	d.list[i] = next
	d.record(mergeKey)
	return next.Clone(), true
}

// Transform resizes or moves the annotation so its bounds become target. A
// non-empty mergeKey joins consecutive resizes into one undo step.
func (d *Document) Transform(id string, target Rect, mergeKey string) (Annotation, bool) {
	i := d.index(id)
	if i < 0 {
		return Annotation{}, false
	}
	next := d.list[i].Clone()
	next.Geometry = next.Geometry.TransformToBounds(target)
	if err := next.Validate(); err != nil {
		return Annotation{}, false
	}
	next.UpdatedAt = d.stamp()
	d.list[i] = next
	d.record(mergeKey)
	return next.Clone(), true
}

// SetStyle updates an annotation's style. A non-empty mergeKey joins
// consecutive changes (for example an opacity slider drag) into one undo step.
func (d *Document) SetStyle(id string, style Style, mergeKey string) (Annotation, bool) {
	i := d.index(id)
	if i < 0 {
		return Annotation{}, false
	}
	next := d.list[i].Clone()
	next.Style = style
	if err := next.Validate(); err != nil {
		return Annotation{}, false
	}
	next.UpdatedAt = d.stamp()
	d.list[i] = next
	d.record(mergeKey)
	return next.Clone(), true
}

// SetContent updates an annotation's text content.
func (d *Document) SetContent(id, content string) (Annotation, bool) {
	i := d.index(id)
	if i < 0 {
		return Annotation{}, false
	}
	if d.list[i].Content == content {
		return d.list[i].Clone(), true
	}
	next := d.list[i].Clone()
	next.Content = content
	next.UpdatedAt = d.stamp()
	d.list[i] = next
	d.record("")
	return next.Clone(), true
}

// Undo restores the previous state and reports whether one was available.
func (d *Document) Undo() bool {
	prev, ok := d.history.Undo()
	if !ok {
		return false
	}
	d.list = prev
	d.dirty = true
	return true
}

// Redo reapplies the next undone state and reports whether one was available.
func (d *Document) Redo() bool {
	next, ok := d.history.Redo()
	if !ok {
		return false
	}
	d.list = next
	d.dirty = true
	return true
}

// BreakMerge closes the current merge group so the next operation with the
// same mergeKey starts a new undo step.
func (d *Document) BreakMerge() { d.history.BreakMerge() }

// CanUndo and CanRedo report whether history steps are available.
func (d *Document) CanUndo() bool { return d.history.CanUndo() }
func (d *Document) CanRedo() bool { return d.history.CanRedo() }

// Dirty reports whether the annotations differ from the last saved or loaded
// state.
func (d *Document) Dirty() bool { return d.dirty }

// MarkSaved clears the dirty flag after a successful save.
func (d *Document) MarkSaved() { d.dirty = false }

// File builds the companion-file payload for the current annotations and the
// given document reference. The returned slice is a deep copy, so it can be
// encoded on a background goroutine.
func (d *Document) File(ref DocumentRef) File {
	return File{Version: StoreVersion, Document: ref, Annotations: d.List()}
}
