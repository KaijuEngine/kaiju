/******************************************************************************/
/* label_selection_test.go                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"testing"
	"time"
	"unicode/utf8"

	"kaijuengine.com/matrix"
)

// glyphInstance builds a baked glyph instance whose model places a w×h quad
// centered at (x, y) — the same layout renderText bakes (scale, then
// translate, so Model[12]/[13] carry the world center).
func glyphInstance(x, y, w, h float32) *glyphBox {
	m := matrix.Mat4Identity()
	m.Scale(matrix.NewVec3(w, h, 1))
	m.Translate(matrix.NewVec3(x, y, 0))
	return &glyphBox{Model: m}
}

// twoLineInstances mimics "ab\nde" (or wrapped "abde"): "ab" on the top line
// (y=10), "de" on the bottom line (y=0), y-up.
func twoLineInstances() []*glyphBox {
	return []*glyphBox{
		glyphInstance(1, 10, 2, 2), // a
		glyphInstance(3, 10, 2, 2), // b
		glyphInstance(1, 0, 2, 2),  // d
		glyphInstance(3, 0, 2, 2),  // e
	}
}

func TestLabelRuneIndexOfInstance(t *testing.T) {
	t.Parallel()
	// "ab\nde": instances a,b,d,e skip the '\n' at rune index 2.
	text := "ab\nde"
	cases := []struct {
		inst int
		want int
	}{
		{0, 0}, // a
		{1, 1}, // b
		{2, 3}, // d (past the '\n')
		{3, 4}, // e
		{4, 5}, // past the last instance -> just past the last rune
	}
	for _, c := range cases {
		if got := labelRuneIndexOfInstance(text, c.inst); got != c.want {
			t.Fatalf("labelRuneIndexOfInstance(%q, %d) = %d, want %d",
				text, c.inst, got, c.want)
		}
	}
}

func TestLabelInstanceRange(t *testing.T) {
	t.Parallel()
	cases := []struct {
		text      string
		runeStart int
		runeEnd   int
		wantStart int
		wantEnd   int
	}{
		{"abcde", 1, 3, 1, 3},
		{"abcde", 0, 5, 0, 5},
		{"abcde", 2, 2, 2, 2},  // empty selection
		{"ab\nde", 0, 2, 0, 2}, // "a\n" -> glyphs a,b
		{"ab\nde", 0, 5, 0, 4}, // everything rendered
		{"ab\nde", 2, 3, 4, 2}, // selecting just the '\n' -> empty after clamp
		{"ab\nde", 3, 5, 2, 4}, // "de"
		{"abcde", 9, 12, 5, 5}, // out of range clamps to the end
	}
	for _, c := range cases {
		gotStart, gotEnd := labelInstanceRange(c.text, c.runeStart, c.runeEnd)
		if gotStart != c.wantStart || gotEnd != c.wantEnd {
			t.Fatalf("labelInstanceRange(%q, %d, %d) = (%d, %d), want (%d, %d)",
				c.text, c.runeStart, c.runeEnd, gotStart, gotEnd,
				c.wantStart, c.wantEnd)
		}
	}
}

func TestLabelSelectionIndex(t *testing.T) {
	t.Parallel()
	instances := twoLineInstances()
	cases := []struct {
		name string
		x, y float32
		want int
	}{
		{"left of top line", 0, 10, 0},
		{"middle of top line", 2, 10, 1},
		{"just past top line last center", 3.5, 10, 3},
		{"far past top line", 100, 10, 3},
		{"left of bottom line", 0, 0, 3},
		{"middle of bottom line", 2, 0, 4},
		{"past bottom line", 100, 0, 5},
		{"far above clamps to top line", 0, 100, 0},
		{"far below clamps to bottom line", 0, -100, 3},
	}
	for _, c := range cases {
		if got := labelSelectionIndex("ab\nde", instances, matrix.NewVec2(c.x, c.y)); got != c.want {
			t.Fatalf("%s: labelSelectionIndex((%g, %g)) = %d, want %d",
				c.name, c.x, c.y, got, c.want)
		}
	}
}

func TestLabelWordRange(t *testing.T) {
	t.Parallel()
	text := "hello world"
	cases := []struct {
		index     int
		wantStart int
		wantEnd   int
	}{
		{0, 0, 5},   // start of "hello"
		{3, 0, 5},   // inside "hello"
		{4, 0, 5},   // last rune of "hello"
		{5, 0, 5},   // on the space -> word ending here
		{6, 6, 11},  // start of "world"
		{9, 6, 11},  // inside "world"
		{11, 6, 11}, // end of text -> last word
	}
	for _, c := range cases {
		start, end := labelWordRange(text, c.index)
		if start != c.wantStart || end != c.wantEnd {
			t.Fatalf("labelWordRange(%q, %d) = (%d, %d), want (%d, %d)",
				text, c.index, start, end, c.wantStart, c.wantEnd)
		}
	}
}

func TestLabelNextClickCount(t *testing.T) {
	t.Parallel()
	now := time.Now()
	if got := labelNextClickCount(0, time.Time{}, now); got != 1 {
		t.Fatalf("first click = %d, want 1", got)
	}
	if got := labelNextClickCount(1, now.Add(-100*time.Millisecond), now); got != 2 {
		t.Fatalf("fast second click = %d, want 2", got)
	}
	if got := labelNextClickCount(2, now.Add(-100*time.Millisecond), now); got != 3 {
		t.Fatalf("fast third click = %d, want 3", got)
	}
	if got := labelNextClickCount(3, now.Add(-100*time.Millisecond), now); got != 1 {
		t.Fatalf("fourth click = %d, want wrap to 1", got)
	}
	if got := labelNextClickCount(2, now.Add(-1*time.Second), now); got != 1 {
		t.Fatalf("slow click = %d, want restart at 1", got)
	}
}

func TestLabelDragSelection(t *testing.T) {
	t.Parallel()
	text := "hello world" // "hello" = [0,5), "world" = [6,11)

	cases := []struct {
		name        string
		anchorStart int
		anchorEnd   int
		idx         int
		wantStart   int
		wantEnd     int
	}{
		// Single-click anchor: rune-wise extension.
		{"rune anchor drag right", 3, 3, 7, 3, 7},
		{"rune anchor drag left", 7, 7, 2, 2, 7},
		{"rune anchor no move", 4, 4, 4, 4, 4},
		// Double-click anchor on "world" (6,11): the word stays selected and
		// the moving end extends word-wise.
		{"word anchor drag left into hello", 6, 11, 3, 0, 11},
		{"word anchor drag left to start", 6, 11, 0, 0, 11},
		{"word anchor drag left over space", 6, 11, 5, 0, 11},
		{"word anchor drag right past end", 6, 11, 11, 6, 11},
		{"word anchor back inside anchor word", 6, 11, 8, 6, 11},
		// Double-click anchor on "hello" (0,5): dragging right extends
		// through the end of the word under the cursor.
		{"word anchor drag right into world", 0, 5, 8, 0, 11},
		{"word anchor drag right to end", 0, 5, 11, 0, 11},
		{"word anchor back inside anchor word", 0, 5, 2, 0, 5},
		// Triple-click anchor on the whole text: any drag keeps it all.
		{"whole-text anchor drag inside", 0, 11, 5, 0, 11},
		{"whole-text anchor drag to end", 0, 11, 11, 0, 11},
	}
	for _, c := range cases {
		start, end := labelDragSelection(text, c.anchorStart, c.anchorEnd, c.idx)
		if start != c.wantStart || end != c.wantEnd {
			t.Fatalf("%s: labelDragSelection(anchor %d..%d, idx %d) = (%d, %d), want (%d, %d)",
				c.name, c.anchorStart, c.anchorEnd, c.idx, start, end,
				c.wantStart, c.wantEnd)
		}
	}
}

// newSelectionTestLabel builds a bare label with just enough state for the
// selection code paths (no manager, no layout).
func newSelectionTestLabel(text string) *Label {
	l := &Label{}
	l.elmType = ElementTypeLabel
	l.elmData = &labelData{
		text:           text,
		textLength:     utf8.RuneCountInString(text),
		selectionColor: defaultLabelSelectionColor,
	}
	return l
}

func TestLabelSelectionHighlightAndCopy(t *testing.T) {
	t.Parallel()
	label := newSelectionTestLabel("héllo")
	ld := label.LabelData()
	ld.runeInstances = []*glyphBox{
		glyphInstance(0, 0, 1, 1),
		glyphInstance(1, 0, 1, 1),
		glyphInstance(2, 0, 1, 1),
		glyphInstance(3, 0, 1, 1),
		glyphInstance(4, 0, 1, 1),
	}

	label.setSelection(1, 3)
	if got := label.SelectedText(); got != "él" {
		t.Fatalf("SelectedText() = %q, want %q", got, "él")
	}
	label.applySelectionColors()
	if len(ld.highlightRects) != 1 {
		t.Fatalf("selection rects = %v", ld.highlightRects)
	}

	label.ClearSelection()
	if got := label.SelectedText(); got != "" {
		t.Fatalf("SelectedText() after clear = %q, want empty", got)
	}

	// Setting text resets the selection.
	label.setSelection(0, 2)
	label.SetText("goodbye")
	if got := label.SelectedText(); got != "" {
		t.Fatalf("SelectedText() after SetText = %q, want empty", got)
	}
}

func TestLabelSelectionEllipsis(t *testing.T) {
	t.Parallel()
	const full = "Scène/森林.glb"
	label := newSelectionTestLabel(full)
	label.LabelData().renderedText = "Scè..."
	label.SelectAll()
	if got := label.SelectedText(); got != full {
		t.Fatalf("SelectAll copied %q, want %q", got, full)
	}
	for _, tc := range []struct {
		start, end int
		want       string
	}{
		{6, 0, full},   // Drag across the whole label in reverse.
		{0, 3, "Scè"},  // Exclude the ellipsis.
		{2, 6, "è..."}, // Include the ellipsis but not the start.
		{3, 3, ""},
	} {
		label.setSelection(tc.start, tc.end)
		if got := label.SelectedText(); got != tc.want {
			t.Errorf("selection (%d, %d) copied %q, want %q", tc.start, tc.end, got, tc.want)
		}
	}
	label.LabelData().renderedText = "..."
	label.SelectAll()
	if got := label.SelectedText(); got != full {
		t.Fatalf("ellipsis-only label copied %q, want %q", got, full)
	}
}

func TestLabelSelectionRects(t *testing.T) {
	t.Parallel()
	instances := twoLineInstances() // a,b on the top line; d,e on the bottom

	// Full selection: one uniform rect per line.
	rects := labelSelectionRects(instances, 0, 4)
	if len(rects) != 2 {
		t.Fatalf("full selection rects = %d, want 2", len(rects))
	}
	for i, r := range rects {
		h := r.W() - r.Y()
		if h != 2 {
			t.Fatalf("rect %d height = %g, want uniform 2", i, h)
		}
	}
	if rects[0].X() != 0 || rects[0].Z() != 4 {
		t.Fatalf("top line rect x = [%g, %g], want [0, 4]", rects[0].X(), rects[0].Z())
	}
	if rects[0].Y() != 9 || rects[0].W() != 11 {
		t.Fatalf("top line rect y = [%g, %g], want [9, 11]", rects[0].Y(), rects[0].W())
	}
	if rects[1].Y() != -1 || rects[1].W() != 1 {
		t.Fatalf("bottom line rect y = [%g, %g], want [-1, 1]", rects[1].Y(), rects[1].W())
	}

	// Selection spanning the line break: one rect per line, each covering
	// only the selected glyphs.
	rects = labelSelectionRects(instances, 1, 3)
	if len(rects) != 2 {
		t.Fatalf("cross-line rects = %d, want 2", len(rects))
	}
	if rects[0].X() != 2 || rects[0].Z() != 4 {
		t.Fatalf("top line partial rect x = [%g, %g], want [2, 4]", rects[0].X(), rects[0].Z())
	}
	if rects[1].X() != 0 || rects[1].Z() != 2 {
		t.Fatalf("bottom line partial rect x = [%g, %g], want [0, 2]", rects[1].X(), rects[1].Z())
	}

	// Single-line partial selection: exactly one rect.
	rects = labelSelectionRects(instances, 1, 2)
	if len(rects) != 1 {
		t.Fatalf("single-line rects = %d, want 1", len(rects))
	}
	if rects[0].X() != 2 || rects[0].Z() != 4 {
		t.Fatalf("single rect x = [%g, %g], want [2, 4]", rects[0].X(), rects[0].Z())
	}

	// Empty selection: no rects.
	if rects := labelSelectionRects(instances, 3, 3); len(rects) != 0 {
		t.Fatalf("empty selection rects = %d, want 0", len(rects))
	}
	if rects := labelSelectionRects(nil, 0, 4); len(rects) != 0 {
		t.Fatalf("no-instance rects = %d, want 0", len(rects))
	}
}
