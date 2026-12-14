/******************************************************************************/
/* style_perf_test.go                                                         */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package markup

import (
	"fmt"
	"runtime"
	"strings"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	_ "kaijuengine.com/engine/ui/markup/css/properties"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/windowing"
)

// Benchmarks for the per-frame cost of CSS styled UI.
//
// Every case runs on a document shaped like the editor's settings screen: a
// scroll container holding groups of setting rows. Each row is a flex
// container with a label and a control; the control holds a bordered,
// padded box with a value and an absolutely positioned unit. Widths mix
// pixels, percentages and calc(), and rows have :hover and .selected rules.
//
// The host is headless, so it has no font cache and the document has no text:
// rendering a text node needs the GPU font atlas. Sized empty spans stand in
// for the text.

const (
	stylePerfWindowWidth  = 1920
	stylePerfWindowHeight = 1080
	stylePerfFrameDelta   = 1.0 / 60.0
	stylePerfRowsPerGroup = 20
	// stylePerfWarmupFrames settles the initial layout and grows every
	// reusable buffer before anything is measured.
	stylePerfWarmupFrames = 8
)

// stylePerfBenchmarkRows are the row counts the benchmarks run at. A row is
// 6 elements and each group of 20 rows adds 4 more, so 1,000 rows are 6,200
// elements.
var stylePerfBenchmarkRows = []int{100, 1000, 10000}

const stylePerfCSS = `
	:root { --row-height: 40px; }
	body { color: #F4F4F5; font-size: 13px; margin: 0; }
	.content { display: flex; width: 100%; height: 100%; background-color: #211F1E; }
	.sidebar { width: 240px; height: 100%; padding: 24px 16px; background-color: #1C1B1A; border-right: 1px solid #413E3C; }
	.main { display: flex; flex-direction: column; width: calc(100% - 240px); height: 100%; }
	#scroll { width: 100%; flex: 1; overflow-y: auto; }
	.inner { width: 100%; max-width: 1028px; margin: 0 auto; padding: 24px 36px; }
	.group { width: 100%; border-radius: 6px; border: 1px solid #413E3C; background-color: #252423; margin-bottom: 16px; }
	.groupHeader { display: flex; align-items: center; width: 100%; height: 37px; padding: 0 13px; color: #F2D0C5; background-color: #302D2B; font-weight: 600; border-radius: 5px 5px 0 0; }
	.groupHeader:hover { background-color: #393532; color: #FFF; }
	.title { display: inline-block; width: 50%; height: 16px; }
	.rows { width: 100%; }
	.settingRow { display: flex; align-items: center; width: 100%; height: var(--row-height); border-top: 1px solid #363331; padding: 0 15px; }
	.settingRow:hover { background-color: #2C2927; }
	.settingRow.selected { background-color: #38302C; color: #E7B4A5; }
	.fieldLabel { width: 38%; color: #DCD7D4; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
	.control { display: flex; align-items: center; position: relative; width: calc(62% - 14px); margin-left: 14px; height: 28px; }
	.number { position: relative; width: 126px; max-width: 100%; height: 28px; padding: 0 34px 0 10px; border: 1px solid #494644; border-radius: 4px; background-color: #191919; }
	.value { display: inline-block; width: 40px; height: 16px; }
	.unit { position: absolute; top: 5px; right: 10px; width: 16px; height: 16px; color: #B9B3AF; font-size: 12px; }
`

// stylePerfHTML returns the markup for a settings screen with rows rows.
func stylePerfHTML(rows int) string {
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html><body><div class="content">`)
	b.WriteString(`<div class="sidebar"></div>`)
	b.WriteString(`<div class="main"><div id="scroll"><div id="inner" class="inner">`)
	for r := 0; r < rows; r += stylePerfRowsPerGroup {
		b.WriteString(`<div class="group"><div class="groupHeader"><span class="title"></span></div><div class="rows">`)
		for range min(stylePerfRowsPerGroup, rows-r) {
			b.WriteString(`<div class="settingRow"><label class="fieldLabel"></label>`)
			b.WriteString(`<div class="control"><div class="number"><span class="value"></span><span class="unit"></span></div></div></div>`)
		}
		b.WriteString(`</div></div>`)
	}
	b.WriteString(`</div></div></div></div></body></html>`)
	return b.String()
}

// stylePerfScene is a headless host with one UI manager showing the
// settings document.
type stylePerfScene struct {
	host  *engine.Host
	man   *ui.Manager
	doc   *document.Document
	inner *document.Element // Parent of every group; offsetting it moves them all.
	row   *document.Element // The first setting row.
	unit  *document.Element // The unit span in the first row.
}

// newStylePerfHost returns a headless host whose UI updaters run inline. The
// host's worker threads are stopped when the test or benchmark ends.
func newStylePerfHost(tb testing.TB) *engine.Host {
	tb.Helper()
	host := engine.NewHost("style perf", nil, assets.NewMockDB(nil))
	host.Window = windowing.NewHeadless(stylePerfWindowWidth, stylePerfWindowHeight)
	host.UIUpdater = engine.NewUpdater()
	host.UILateUpdater = engine.NewUpdater()
	host.UIThreads().Start()
	host.Threads().Start()
	tb.Cleanup(func() {
		host.UIThreads().Stop()
		host.Threads().Stop()
	})
	return host
}

// newStylePerfDocument builds the settings document on host without laying
// it out.
func newStylePerfDocument(tb testing.TB, host *engine.Host, rows int) *stylePerfScene {
	tb.Helper()
	return newStylePerfDocumentCSS(tb, host, rows, stylePerfCSS)
}

// newStylePerfDocumentCSS builds the settings document styled by css on
// host without laying it out.
func newStylePerfDocumentCSS(tb testing.TB, host *engine.Host, rows int, css string) *stylePerfScene {
	tb.Helper()
	man := &ui.Manager{}
	man.Init(host)
	doc := DocumentFromHTMLString(man, stylePerfHTML(rows), css, nil, nil, nil)
	inner, ok := doc.GetElementById("inner")
	if !ok {
		tb.Fatal("the document has no #inner element")
	}
	row := doc.GetElementsByClass("settingRow")[0]
	unit := doc.GetElementsByClass("unit")[0]
	return &stylePerfScene{host: host, man: man, doc: doc, inner: inner, row: row, unit: unit}
}

// newStylePerfScene builds the settings document with rows rows and runs it
// until the layout settles.
func newStylePerfScene(tb testing.TB, rows int) *stylePerfScene {
	tb.Helper()
	s := newStylePerfDocument(tb, newStylePerfHost(tb), rows)
	for range stylePerfWarmupFrames {
		s.frame()
	}
	return s
}

// frame runs the CPU side of one UI frame the way the host does: the UI
// updaters (layout, events, element updates), then the transform work groups
// that recompute and reset dirty world matrices.
func (s *stylePerfScene) frame() {
	s.host.UIUpdater.Update(stylePerfFrameDelta)
	s.host.UILateUpdater.Update(stylePerfFrameDelta)
	s.host.WorkGroup().Execute(matrix.TransformWorkGroup, s.host.Threads())
	s.host.WorkGroup().Execute(matrix.TransformResetWorkGroup, s.host.Threads())
}

// shiftContent moves every group down by one pixel on odd frames and back on
// even ones. Every element below moves, but no element changes size.
func (s *stylePerfScene) shiftContent(frame int) {
	s.inner.UI.Layout().SetOffset(0, float32(frame&1))
}

// hoverRow moves the pointer onto the first row on odd frames and off it on
// even ones, switching its :hover rules.
func (s *stylePerfScene) hoverRow(frame int) {
	if frame&1 == 1 {
		s.row.UI.ExecuteEvent(ui.EventTypeEnter)
	} else {
		s.row.UI.ExecuteEvent(ui.EventTypeExit)
	}
}

// selectRow adds the selected class to the first row on odd frames and
// removes it on even ones. Like the editor, it re-applies the document's
// styles.
func (s *stylePerfScene) selectRow(frame int) {
	if frame&1 == 1 {
		s.doc.SetElementClasses(s.row, "settingRow", "selected")
	} else {
		s.doc.SetElementClasses(s.row, "settingRow")
	}
}

// runStylePerfBenchmark runs one sub-benchmark per row count. change is
// called before every frame with an increasing frame number; nil means
// nothing changes between frames.
func runStylePerfBenchmark(b *testing.B, rowCounts []int, change func(s *stylePerfScene, frame int)) {
	for _, rows := range rowCounts {
		b.Run(fmt.Sprintf("%d_rows", rows), func(b *testing.B) {
			s := newStylePerfScene(b, rows)
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				if change != nil {
					change(s, i)
				}
				s.frame()
			}
		})
	}
}

// BenchmarkStyleFirstLayout measures the first frame of a new document, which
// styles and lays out every element from scratch. Building the document is
// not timed.
func BenchmarkStyleFirstLayout(b *testing.B) {
	for _, rows := range stylePerfBenchmarkRows {
		b.Run(fmt.Sprintf("%d_rows", rows), func(b *testing.B) {
			host := newStylePerfHost(b)
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				b.StopTimer()
				s := newStylePerfDocument(b, host, rows)
				b.StartTimer()
				s.frame()
				b.StopTimer()
				s.doc.Destroy()
				s.man.Clear()
				b.StartTimer()
			}
		})
	}
}

// BenchmarkStyleIdleFrame measures a frame in which nothing changed.
func BenchmarkStyleIdleFrame(b *testing.B) {
	runStylePerfBenchmark(b, stylePerfBenchmarkRows, nil)
}

// BenchmarkStylePositionalShift measures a frame in which the groups'
// container moves by one pixel. Its offset places only itself, so the
// elements below it are moved without being laid out again.
func BenchmarkStylePositionalShift(b *testing.B) {
	runStylePerfBenchmark(b, stylePerfBenchmarkRows, (*stylePerfScene).shiftContent)
}

// BenchmarkStyleHover measures a frame in which one row's :hover rules start
// or stop applying.
func BenchmarkStyleHover(b *testing.B) {
	runStylePerfBenchmark(b, stylePerfBenchmarkRows, (*stylePerfScene).hoverRow)
}

// BenchmarkStyleClassChange measures a frame in which one row gains or loses
// a class, including re-applying the document's styles.
func BenchmarkStyleClassChange(b *testing.B) {
	runStylePerfBenchmark(b, stylePerfBenchmarkRows, (*stylePerfScene).selectRow)
}

// BenchmarkStyleApplyStyles measures re-applying the styles of every element
// of an unchanged document, as a window resize does, or ApplyStyles after a
// batch of ...WithoutApply changes.
func BenchmarkStyleApplyStyles(b *testing.B) {
	for _, rows := range stylePerfBenchmarkRows {
		b.Run(fmt.Sprintf("%d_rows", rows), func(b *testing.B) {
			s := newStylePerfScene(b, rows)
			b.ReportAllocs()
			for b.Loop() {
				s.doc.ApplyStyles()
			}
		})
	}
}

// TestStyleFramesAllocationFree guards that steady-state frames of a CSS
// styled document do not allocate, even when a garbage collection runs
// between frames: neither idle frames, nor frames that move part of the
// document, nor :hover changes once both states were seen.
func TestStyleFramesAllocationFree(t *testing.T) {
	const rows = 100
	cases := []struct {
		name   string
		change func(s *stylePerfScene, frame int)
		// moves reports whether change moves the first row's unit by a pixel.
		moves bool
	}{
		{"idle", nil, false},
		{"positional shift", (*stylePerfScene).shiftContent, true},
		{"hover", (*stylePerfScene).hoverRow, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newStylePerfScene(t, rows)
			frame := 0
			step := func() {
				frame++
				if c.change != nil {
					c.change(s, frame)
				}
				s.frame()
			}
			allocs := testing.AllocsPerRun(20, func() {
				runtime.GC()
				step()
			})
			if allocs != 0 {
				t.Errorf("%v allocations per frame after a GC, want 0", allocs)
			}
			if !c.moves {
				return
			}
			// Make sure the frames did real work: the shift must have moved
			// the unit in the first row.
			step()
			before := s.unit.UI.Entity().Transform.WorldPosition().Y()
			step()
			if after := s.unit.UI.Entity().Transform.WorldPosition().Y(); !matrix.ApproxTo(matrix.Abs(after-before), 1, 0.01) {
				t.Errorf("the first row's unit moved from y=%v to y=%v, want a 1 pixel shift", before, after)
			}
		})
	}
}
