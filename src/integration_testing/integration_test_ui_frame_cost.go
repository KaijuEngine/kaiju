/******************************************************************************/
/* integration_test_ui_frame_cost.go                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package integration_testing

import (
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"runtime/metrics"
	"runtime/pprof"
	"runtime/trace"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/chrono"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
)

// This test measures what UI frames cost with the renderer attached, which
// the headless benchmarks in engine/ui cannot. It shows a settings screen
// with real text at several sizes and, for each, runs frames while nothing
// changes, while one row's hover rules toggle, while the list scrolls, and
// while the window's mouse clicks, drags and turns its wheel over a row.
// For every case it reports the median time of:
//
//   - ui: the UI updaters (layout, events and element updates);
//   - paint: the paint capture the UI managers run after them;
//   - render: from the start of Host.Render to the end of the swap;
//   - frame: from one frame's start to the next;
//
// and the heap allocations per frame of the whole process. Times come from
// the high-resolution timer: time.Now only advances every half millisecond
// or more on Windows. It prints the
// results and writes them to integration_test_ui_frame_cost.txt, then exits.
// Integration tests need the debug tag, so the times include its checks.
//
// Set KAIJU_UI_FRAME_COST_PROFILE to profile one case's measured frames:
// "cpu:1000/idle" writes a CPU profile to ui_frame_cost.cpu.pprof, and
// "allocs:1000/idle" writes an allocation profile to
// ui_frame_cost.allocs.pprof, to read with
// -diff_base ui_frame_cost.allocs_base.pprof. Recording every allocation
// slows the frames, so the two are taken in separate runs. "trace:1000/idle"
// writes an execution trace to ui_frame_cost.trace, to read with go tool
// trace; it shows the time frames spend waiting, which a CPU profile does
// not.

func init() {
	tests["ui-frame-cost"] = IntegrationTestUIFrameCost
}

// uiFrameCostRows are the numbers of setting rows the test runs at.
var uiFrameCostRows = []int{100, 1000, 5000}

const (
	// uiFrameCostWarmup is how many frames each case runs before measuring,
	// so the first layout and every growing buffer have settled.
	uiFrameCostWarmup = 30
	// uiFrameCostFrames is how many frames each case measures.
	uiFrameCostFrames = 120
)

// uiFrameCostCase changes the document before a frame; frame counts the
// frames of the case from 1.
type uiFrameCostCase struct {
	name   string
	change func(t *uiFrameCost, frame int)
}

var uiFrameCostCases = []uiFrameCostCase{
	{"idle", func(*uiFrameCost, int) {}},
	{"hover", func(t *uiFrameCost, frame int) {
		if frame&1 == 1 {
			t.row.UI.ExecuteEvent(ui.EventTypeEnter)
		} else {
			t.row.UI.ExecuteEvent(ui.EventTypeExit)
		}
	}},
	{"scroll", func(t *uiFrameCost, frame int) {
		t.scroll.UI.ToPanel().SetScrollY(float32(frame&1) * 40)
	}},
	// The pointer cases drive the window's mouse, as its events would, over
	// the first row. Clicks press the left button on odd frames and release
	// it on even ones.
	{"click", func(t *uiFrameCost, frame int) {
		t.pointAtRow(0)
		if frame&1 == 1 {
			t.host.Window.Mouse.SetDown(hid.MouseButtonLeft)
		} else {
			t.host.Window.Mouse.SetUp(hid.MouseButtonLeft)
		}
	}},
	// Drags hold the left button down and move 20 pixels across the row and
	// back, frame by frame. finishCase releases the button.
	{"drag", func(t *uiFrameCost, frame int) {
		t.pointAtRow(float32(frame&1)*20 - 10)
		t.host.Window.Mouse.SetDown(hid.MouseButtonLeft)
	}},
	// The wheel turns one step down on odd frames and back up on even ones,
	// scrolling the list under the cursor.
	{"wheel", func(t *uiFrameCost, frame int) {
		t.pointAtRow(0)
		t.host.Window.Mouse.SetScroll(0, 1-float32(frame&1)*2)
	}},
}

type uiFrameCost struct {
	host        *engine.Host
	man         *ui.Manager
	doc         *document.Document
	row, scroll *document.Element

	size, testCase, frame int // indexes into uiFrameCostRows and uiFrameCostCases
	measuring             bool

	clock                  chrono.HighResolutionTimer
	frameStart, paintStart time.Duration // since the clock started
	ui, paint, total       []time.Duration

	// Rendering may run on its own thread, which ends each render.
	renderStart atomic.Int64 // a clock reading, as time.Duration
	renderMu    sync.Mutex   // guards render
	render      []time.Duration

	allocs          []metrics.Sample
	allocsAtStart   uint64
	report          strings.Builder
	profile         string   // the case to profile, as "kind:rows/case"
	cpuProfile      *os.File // open while a CPU profile is taken
	traceFile       *os.File // open while an execution trace is taken
	allocsProfiling bool     // set while an allocation profile is taken

	tickFn, paintStartFn, paintEndFn, renderStartFn func()
	renderEndFn                                     func(*rendering.GPUDevice, engine.RenderFrame)
}

func IntegrationTestUIFrameCost(host *engine.Host) {
	t := &uiFrameCost{host: host, profile: os.Getenv("KAIJU_UI_FRAME_COST_PROFILE")}
	t.allocs = []metrics.Sample{{Name: "/gc/heap/allocs:objects"}}
	t.clock.Start()
	t.tickFn, t.paintStartFn, t.paintEndFn = t.tick, t.markPaintStart, t.markPaintEnd
	t.renderStartFn, t.renderEndFn = t.markRenderStart, t.markRenderEnd
	// The UI late updaters run after every UI manager's update has queued
	// its paint capture, so the mark queued here runs after the capture.
	host.UILateUpdater.AddUpdate(func(float64) {
		if t.measuring {
			host.RunAfterUI(t.paintEndFn)
		}
	})
	fmt.Fprintf(&t.report, "%-6s %-8s %-7s %10s %10s %10s %10s %12s\n",
		"rows", "elements", "case", "ui", "paint", "render", "frame", "allocs/frame")
	t.load()
	host.RunNextFrame(t.tickFn)
}

// load shows the settings screen with the current number of rows.
func (t *uiFrameCost) load() {
	if t.doc != nil {
		t.doc.Destroy()
	}
	if t.man == nil {
		t.man = &ui.Manager{}
		t.man.Init(t.host)
	}
	t.doc = markup.DocumentFromHTMLString(t.man, uiFrameCostHTML(uiFrameCostRows[t.size]), uiFrameCostCSS, nil, nil, nil)
	t.row = t.doc.GetElementsByClass("settingRow")[0]
	t.scroll, _ = t.doc.GetElementById("scroll")
}

// tick runs at the start of every frame, before the UI updaters. It records
// the previous frame, changes the document for the current case, and
// schedules the marks that time this frame.
func (t *uiFrameCost) tick() {
	now := t.now()
	if t.measuring {
		t.total = append(t.total, now-t.frameStart)
	}
	t.frameStart = now
	t.frame++
	switch t.frame {
	case uiFrameCostWarmup + 1:
		t.measuring = true
		t.startProfile()
		t.allocsAtStart = t.readAllocs()
	case uiFrameCostWarmup + uiFrameCostFrames + 1:
		t.stopProfile()
		t.finishCase()
		if !t.nextCase() {
			t.finish()
			return
		}
	}
	uiFrameCostCases[t.testCase].change(t, t.frame)
	if t.measuring {
		// Queued before any UI manager runs, so it runs before every capture.
		t.host.RunAfterUI(t.paintStartFn)
		t.host.RunBeforeRender(t.renderStartFn)
		t.host.RunAfterRender(t.renderEndFn)
	}
	t.host.RunNextFrame(t.tickFn)
}

// pointAtRow puts the mouse over the first row, dx pixels right of its
// center. It reports a move only when the position changes.
func (t *uiFrameCost) pointAtRow(dx float32) {
	w := t.host.Window
	width, height := float32(w.Width()), float32(w.Height())
	pos := t.row.UI.Entity().Transform.WorldPosition()
	w.Mouse.SetPosition(width/2+float32(pos.X())+dx, height/2-float32(pos.Y()), width, height)
}

// now returns how long ago the clock started.
func (t *uiFrameCost) now() time.Duration {
	return time.Duration(t.clock.Stop() * float64(time.Second))
}

func (t *uiFrameCost) markPaintStart() {
	t.paintStart = t.now()
	t.ui = append(t.ui, t.paintStart-t.frameStart)
}

func (t *uiFrameCost) markPaintEnd() { t.paint = append(t.paint, t.now()-t.paintStart) }

func (t *uiFrameCost) markRenderStart() { t.renderStart.Store(int64(t.now())) }

func (t *uiFrameCost) markRenderEnd(*rendering.GPUDevice, engine.RenderFrame) {
	elapsed := t.now() - time.Duration(t.renderStart.Load())
	t.renderMu.Lock()
	t.render = append(t.render, elapsed)
	t.renderMu.Unlock()
}

// startProfile starts profiling when the current case is the one to
// profile (see KAIJU_UI_FRAME_COST_PROFILE).
func (t *uiFrameCost) startProfile() {
	current := fmt.Sprintf("%d/%s", uiFrameCostRows[t.size], uiFrameCostCases[t.testCase].name)
	switch t.profile {
	case "cpu:" + current:
		f, err := os.Create("ui_frame_cost.cpu.pprof")
		if err == nil {
			err = pprof.StartCPUProfile(f)
		}
		if err != nil {
			slog.Error("failed to start the CPU profile", "error", err)
			os.Exit(1)
		}
		t.cpuProfile = f
	case "trace:" + current:
		f, err := os.Create("ui_frame_cost.trace")
		if err == nil {
			err = trace.Start(f)
		}
		if err != nil {
			slog.Error("failed to start the execution trace", "error", err)
			os.Exit(1)
		}
		t.traceFile = f
	case "allocs:" + current:
		runtime.MemProfileRate = 1
		t.writeProfile("allocs", "ui_frame_cost.allocs_base.pprof")
		t.allocsProfiling = true
	}
}

func (t *uiFrameCost) stopProfile() {
	if t.cpuProfile != nil {
		pprof.StopCPUProfile()
		t.cpuProfile.Close()
		t.cpuProfile = nil
	}
	if t.traceFile != nil {
		trace.Stop()
		t.traceFile.Close()
		t.traceFile = nil
	}
	if t.allocsProfiling {
		t.writeProfile("allocs", "ui_frame_cost.allocs.pprof")
		runtime.MemProfileRate = 512 * 1024
		t.allocsProfiling = false
	}
}

func (t *uiFrameCost) writeProfile(name, path string) {
	f, err := os.Create(path)
	if err == nil {
		err = pprof.Lookup(name).WriteTo(f, 0)
		f.Close()
	}
	if err != nil {
		slog.Error("failed to write a profile", "path", path, "error", err)
		os.Exit(1)
	}
}

func (t *uiFrameCost) readAllocs() uint64 {
	metrics.Read(t.allocs)
	return t.allocs[0].Value.Uint64()
}

// finishCase adds the medians of the case that just ended to the report.
func (t *uiFrameCost) finishCase() {
	frames := uint64(len(t.total))
	allocs := float64(t.readAllocs()-t.allocsAtStart) / float64(max(frames, 1))
	t.renderMu.Lock()
	render := median(t.render)
	t.render = t.render[:0]
	t.renderMu.Unlock()
	line := fmt.Sprintf("%-6d %-8d %-7s %10v %10v %10v %10v %12.1f\n",
		uiFrameCostRows[t.size], len(t.doc.Elements), uiFrameCostCases[t.testCase].name,
		median(t.ui), median(t.paint), render, median(t.total), allocs)
	t.report.WriteString(line)
	slog.Info("ui-frame-cost " + strings.TrimSpace(line))
	t.ui, t.paint, t.total = t.ui[:0], t.paint[:0], t.total[:0]
	t.measuring = false
	t.frame = 0
	// A drag ends with the button down; let go before the next case.
	t.host.Window.Mouse.SetUp(hid.MouseButtonLeft)
}

// nextCase moves to the next case, or to the first case at the next size,
// and reports false when every case has run.
func (t *uiFrameCost) nextCase() bool {
	if t.testCase++; t.testCase < len(uiFrameCostCases) {
		return true
	}
	t.testCase = 0
	if t.size++; t.size >= len(uiFrameCostRows) {
		return false
	}
	t.load()
	return true
}

func (t *uiFrameCost) finish() {
	fmt.Print(t.report.String())
	if err := os.WriteFile("integration_test_ui_frame_cost.txt", []byte(t.report.String()), 0644); err != nil {
		slog.Error("failed to write the ui-frame-cost report", "error", err)
		os.Exit(1)
	}
	os.Exit(0)
}

// median returns the middle of the samples, rounded to the microsecond.
func median(samples []time.Duration) time.Duration {
	if len(samples) == 0 {
		return 0
	}
	sorted := slices.Clone(samples)
	slices.Sort(sorted)
	return sorted[len(sorted)/2].Round(time.Microsecond)
}

// uiFrameCostCSS styles a screen shaped like the editor's settings: a
// scroll container holding groups of setting rows, each with a label and a
// bordered number box holding a value and a unit.
const uiFrameCostCSS = `
	body { color: #F4F4F5; font-size: 13px; margin: 0; }
	.content { display: flex; width: 100%; height: 100%; background-color: #211F1E; }
	.sidebar { width: 240px; height: 100%; padding: 24px 16px; background-color: #1C1B1A; border-right: 1px solid #413E3C; }
	.main { display: flex; flex-direction: column; width: calc(100% - 240px); height: 100%; }
	#scroll { width: 100%; flex: 1; overflow-y: auto; }
	.inner { width: 100%; max-width: 1028px; margin: 0 auto; padding: 24px 36px; }
	.group { width: 100%; border-radius: 6px; border: 1px solid #413E3C; background-color: #252423; margin-bottom: 16px; }
	.groupHeader { display: flex; align-items: center; width: 100%; height: 37px; padding: 0 13px; color: #F2D0C5; background-color: #302D2B; font-weight: 600; border-radius: 5px 5px 0 0; }
	.groupHeader:hover { background-color: #393532; color: #FFF; }
	.settingRow { display: flex; align-items: center; width: 100%; height: 40px; border-top: 1px solid #363331; padding: 0 15px; }
	.settingRow:hover { background-color: #2C2927; }
	.fieldLabel { width: 38%; color: #DCD7D4; overflow: hidden; white-space: nowrap; }
	.control { display: flex; align-items: center; position: relative; width: calc(62% - 14px); margin-left: 14px; height: 28px; }
	.number { position: relative; width: 126px; height: 28px; padding: 0 34px 0 10px; border: 1px solid #494644; border-radius: 4px; background-color: #191919; }
	.unit { position: absolute; top: 5px; right: 10px; color: #B9B3AF; font-size: 12px; }
`

// uiFrameCostHTML returns the settings screen with rows rows, in groups of
// 20.
func uiFrameCostHTML(rows int) string {
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html><body><div class="content"><div class="sidebar">Settings</div>`)
	b.WriteString(`<div class="main"><div id="scroll"><div class="inner">`)
	for r := 0; r < rows; r += 20 {
		fmt.Fprintf(&b, `<div class="group"><div class="groupHeader">Group %d</div>`, r/20+1)
		for i := r; i < min(r+20, rows); i++ {
			fmt.Fprintf(&b, `<div class="settingRow"><label class="fieldLabel">Setting number %d</label>`, i+1)
			fmt.Fprintf(&b, `<div class="control"><div class="number">%d<span class="unit">px</span></div></div></div>`, i%500)
		}
		b.WriteString(`</div>`)
	}
	b.WriteString(`</div></div></div></div></body></html>`)
	return b.String()
}
