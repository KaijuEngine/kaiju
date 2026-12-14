/******************************************************************************/
/* text_perf_test.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package markup

import (
	"os"
	"runtime"
	"strings"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/rendering"
)

// The settings document of style_perf_test.go with text in every row, laid
// out with the editor's real font metrics. The test host has no renderer,
// so labels measure, wrap and shape their text but draw no glyphs.

// textPerfClasses name the elements that hold the text of the document.
var textPerfClasses = []string{"title", "fieldLabel", "value", "unit"}

// textPerfHTML is stylePerfHTML with text in the elements of textPerfClasses.
// The field labels are too long for their column, so they are cut with an
// ellipsis.
func textPerfHTML(rows int) string {
	return strings.NewReplacer(
		`<span class="title"></span>`, `<span class="title">Group title</span>`,
		`<label class="fieldLabel"></label>`, `<label class="fieldLabel">A setting with a name that is far too long for its column</label>`,
		`<span class="value"></span>`, `<span class="value">42</span>`,
		`<span class="unit"></span>`, `<span class="unit">px</span>`,
	).Replace(stylePerfHTML(rows))
}

// newTextPerfScene builds the settings document with text in rows rows and
// runs it until the layout settles.
func newTextPerfScene(t *testing.T, rows int) *stylePerfScene {
	t.Helper()
	host := newStylePerfHost(t)
	useEditorFonts(t, host)
	man := &ui.Manager{}
	man.Init(host)
	doc := DocumentFromHTMLString(man, textPerfHTML(rows), stylePerfCSS, nil, nil, nil)
	inner, _ := doc.GetElementById("inner")
	s := &stylePerfScene{host: host, man: man, doc: doc, inner: inner,
		row: doc.GetElementsByClass("settingRow")[0], unit: doc.GetElementsByClass("unit")[0]}
	for range stylePerfWarmupFrames {
		s.frame()
	}
	return s
}

// useEditorFonts gives host the editor's font metrics, so labels measure
// their text as they do in the editor. The host has no renderer, so they
// draw no glyphs.
func useEditorFonts(t *testing.T, host *engine.Host) {
	t.Helper()
	files := map[string][]byte{}
	for _, face := range []rendering.FontFace{rendering.FontRegular, rendering.FontSemiBold, rendering.FontRegular + ".css"} {
		data, err := os.ReadFile("../../../editor/editor_embedded_content/editor_content/fonts/" + string(face) + ".bin")
		if err != nil {
			t.Fatal(err)
		}
		files[string(face)+".bin"] = data
	}
	*host.FontCache() = rendering.NewFontCache(nil, assets.NewMockDB(files))
}

// textPerfLabels returns the labels that show the document's text.
func textPerfLabels(s *stylePerfScene) []*ui.Label {
	var labels []*ui.Label
	for _, class := range textPerfClasses {
		for _, elm := range s.doc.GetElementsByClass(class) {
			labels = append(labels, elm.Children[0].UI.ToLabel())
		}
	}
	return labels
}

// relayoutText makes every label lay its unchanged text out again.
func relayoutText(labels []*ui.Label) {
	for _, l := range labels {
		l.Base().SetDirty(ui.DirtyTypeGenerated)
	}
}

// textFrameAllocs returns the allocations of a frame after change, with a
// garbage collection before each frame.
func textFrameAllocs(s *stylePerfScene, change func(s *stylePerfScene, frame int)) float64 {
	frame := 0
	return testing.AllocsPerRun(20, func() {
		runtime.GC()
		frame++
		if change != nil {
			change(s, frame)
		}
		s.frame()
	})
}

// TestTextFramesAllocationFree guards that frames of a styled document with
// text allocate nothing: idle frames, frames that move or hover part of the
// document, and frames where every label lays its unchanged text out again.
func TestTextFramesAllocationFree(t *testing.T) {
	const rows = 100
	s := newTextPerfScene(t, rows)
	labels := textPerfLabels(s)
	field := s.doc.GetElementsByClass("fieldLabel")[0].Children[0].UI.ToLabel()
	if size := field.Base().Layout().PixelSize(); size.X() == 0 || size.Y() == 0 {
		t.Fatalf("the field label is %v, want the size of real text", size)
	}
	cases := []struct {
		name   string
		change func(s *stylePerfScene, frame int)
	}{
		{"idle", nil},
		{"positional shift", (*stylePerfScene).shiftContent},
		{"hover", (*stylePerfScene).hoverRow},
		{"text relayout", func(*stylePerfScene, int) { relayoutText(labels) }},
	}
	for _, c := range cases {
		if allocs := textFrameAllocs(s, c.change); allocs != 0 {
			t.Errorf("%s: %v allocations per frame, want 0", c.name, allocs)
		}
	}
}

// TestTextRestyleAllocatesNoMoreThanEmptyElements guards that restyling a
// document after a class change formats its unchanged text without
// allocating: it allocates no more than the same document without text.
func TestTextRestyleAllocatesNoMoreThanEmptyElements(t *testing.T) {
	const rows = 100
	withText := textFrameAllocs(newTextPerfScene(t, rows), (*stylePerfScene).selectRow)
	without := textFrameAllocs(newStylePerfScene(t, rows), (*stylePerfScene).selectRow)
	if withText > without {
		t.Errorf("a class change allocates %v times per frame with text and %v without, want no more with text", withText, without)
	}
}
