package ui

import (
	"fmt"
	"sync"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/pooling"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/windowing"
)

func TestManagerShutdownAfterWindowReplacement(t *testing.T) {
	host := engine.NewHost("replacement", nil, assets.NewMockDB(nil))
	old := windowing.NewHeadless(800, 600)
	host.Window = old
	var man Manager
	man.Init(host)
	host.Window = windowing.NewHeadless(800, 600)
	var calls int
	host.Window.OnResize.Add(func() { calls++ })
	host.Window.OnDisplayScaleChanged.Add(func() { calls++ })
	man.Shutdown()
	if !old.OnResize.IsEmpty() || !old.OnDisplayScaleChanged.IsEmpty() {
		t.Error("manager left listeners on its original window")
	}
	host.Window.OnResize.Execute()
	host.Window.OnDisplayScaleChanged.Execute()
	if calls != 2 {
		t.Errorf("replacement window received %d callbacks, want 2", calls)
	}
}

func TestConcurrentManagerAdd(t *testing.T) {
	// Independent layout roots can create controls in the same manager.
	// Cross a pool boundary, then allocate again as the hierarchy does.
	man := &Manager{Host: &engine.Host{}}
	man.Host.WorkGroup().Init()
	const workers = 8
	const perWorker = pooling.ElementsInPool / workers
	man.Reserve(pooling.ElementsInPool)
	start := make(chan struct{})
	var wg sync.WaitGroup
	var allocated [workers][perWorker]*UI
	for i := range workers {
		wg.Go(func() {
			<-start
			for j := range perWorker {
				allocated[i][j] = man.Add()
			}
		})
	}
	close(start)
	wg.Wait()
	next := man.Add()
	live := make(map[*UI]bool)
	man.pools.Each(func(elm *UI) { live[elm] = true })
	if len(live) != pooling.ElementsInPool+1 || !live[next] {
		t.Fatalf("got %d distinct live elements after filling one pool and adding another element", len(live))
	}
	for i := range allocated {
		for _, elm := range allocated[i] {
			if !live[elm] {
				t.Fatal("allocation missing from manager")
			}
		}
	}
}

func idlePanelManager(t testing.TB, count int) *Manager {
	host := engine.NewHost("idle panels", nil, assets.NewMockDB(nil))
	host.Window = &windowing.Window{}
	w := host.Window
	w.Cursor = hid.NewCursor(&w.Mouse, &w.Touch, &w.Stylus)
	host.UIThreads().Start()
	t.Cleanup(host.UIThreads().Stop)
	man := &Manager{Host: host}
	for range count {
		p := man.Add().ToPanel()
		p.Init(nil, ElementTypePanel)
		p.Base().cleanDirty()
	}
	man.update(0)
	return man
}

// idlePanelCount is enough panels that an update would spread them across
// several workers if it visited them.
const idlePanelCount = 64

func TestIdlePanelsDoNotAllocate(t *testing.T) {
	man := idlePanelManager(t, idlePanelCount)
	for _, panel := range man.itrRoots {
		panel.layout.Stylizer = &pendingStyleTestStylizer{}
	}
	if n := testing.AllocsPerRun(500, func() { man.update(1. / 60) }); n != 0 {
		t.Fatalf("idle UI allocated %g objects per update", n)
	}
}

func TestParallelScrollBarVisibility(t *testing.T) {
	// All children precede the roots in a full update. Make enough panels
	// that the bars and their owners run on different workers.
	man := idlePanelManager(t, elementsPerChunk*2)
	man.Group.SetThreaded()
	man.fullUpdates = true
	var bars []*UI
	for _, root := range man.itrRoots {
		p := root.ToPanel()
		p.SetScrollDirection(PanelScrollDirectionVertical)
		// Start with a visible thumb so this update must hide it.
		p.PanelData().scrollBarY.Base().Show()
		p.SetScrollbarsVisible(false)
		bars = append(bars, p.PanelData().scrollBarY.Base())
	}
	man.update(0)
	for _, bar := range bars {
		if bar.IsActive() {
			t.Fatal("scrollbar still active at the end of the update")
		}
	}
}

func TestHiddenManagerSkipsInputWorkers(t *testing.T) {
	man := idlePanelManager(t, elementsPerChunk+1)
	last := man.itrAll[len(man.itrAll)-1]
	setTestBackground(last.ToPanel())
	last.flags.setHovering()
	man.engaged[0] = append(man.engaged[0], last)
	if !man.AnyHovered() {
		t.Fatal("expected a hovered panel before hiding the overlay")
	}
	for _, panel := range man.itrAll {
		panel.Entity().Deactivate()
	}
	// Exercise targeted input on deactivation, idle and a forced full update.
	all, targets := man.updateAllFn, man.updateTargetsFn
	man.updateAllFn = func(int, int, int) { t.Error("dispatched full input workers") }
	man.updateTargetsFn = func(int, int, int) { t.Error("dispatched targeted input workers") }
	man.update(0)
	man.update(0)
	man.fullUpdates = true
	man.update(0)
	man.fullUpdates = false
	man.updateAllFn, man.updateTargetsFn = all, targets
	if man.AnyHovered() {
		t.Fatal("hidden overlay retained stale hover state")
	}
	last.flags.resetLastActive()
	last.Entity().Activate()
	man.update(0)
	if !last.flags.lastActive() {
		t.Fatal("reactivated panel in the last batch missed input")
	}
}

type sliceStylizer []int

func (sliceStylizer) ProcessStyle(*Layout) []error { return nil }

func TestPendingStylizerCacheTracksReplacement(t *testing.T) {
	u := UI{elmData: &panelData{}}
	a, b := &pendingStyleTestStylizer{}, &pendingStyleTestStylizer{pending: true}
	u.layout.Stylizer = a
	if got, ok := u.pendingStylizer(); got != a || ok {
		t.Fatal("unexpected initial capability")
	}
	a.pending = true
	if got, ok := u.pendingStylizer(); got != a || !ok {
		t.Fatal("pending flag must be queried every time")
	}
	u.layout.Stylizer = b
	if got, ok := u.pendingStylizer(); got != b || !ok {
		t.Fatal("cache retained previous instance")
	}
	for _, src := range []LayoutStylizer{sliceStylizer{}, sliceStylizer{1}, nil} {
		u.layout.Stylizer = src
		if got, ok := u.pendingStylizer(); ok || got != nil {
			t.Fatal("unexpected pending style after custom or nil assignment")
		}
	}
}

func BenchmarkIdlePanelManager(b *testing.B) {
	for _, count := range []int{1, 8, 16, 64, 256} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			man := idlePanelManager(b, count)
			b.ReportAllocs()
			for b.Loop() {
				man.update(1. / 60)
			}
		})
	}
}
