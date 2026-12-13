package ui

import (
	"fmt"
	"slices"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/windowing"
)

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

func TestPanelManagerBatches(t *testing.T) {
	// Shrink to an inline update, then grow back into cached jobs with
	// different boundaries. Every root needs a clean and an input update.
	man := idlePanelManager(t, 2*uiBatchSize+3)
	panels := slices.Clone(man.itrRoots)
	for _, count := range []int{2*uiBatchSize + 3, uiBatchSize, uiBatchSize + 1} {
		for len(panels) > count {
			man.Remove(panels[len(panels)-1])
			panels = panels[:len(panels)-1]
		}
		for len(panels) < count {
			p := man.Add().ToPanel()
			p.Init(nil, ElementTypePanel)
			p.Base().cleanDirty()
			panels = append(panels, p.Base())
		}
		for _, e := range panels {
			e.layout.Stylizer = &pendingStyleTestStylizer{pending: true}
			e.flags.resetLastActive()
		}
		man.update(0)
		if len(man.itrRoots) != count {
			t.Fatalf("got %d roots, want %d", len(man.itrRoots), count)
		}
		for i, e := range man.itrRoots {
			if e.layout.Stylizer.(*pendingStyleTestStylizer).pendingCalls != 1 || !e.flags.lastActive() {
				t.Fatalf("root %d of %d did not complete both phases", i, count)
			}
		}
	}
}

func TestIdlePanelsDoNotAllocate(t *testing.T) {
	man := idlePanelManager(t, uiBatchSize)
	for _, panel := range man.itrRoots {
		panel.layout.Stylizer = &pendingStyleTestStylizer{}
	}
	if n := testing.AllocsPerRun(500, func() { man.update(1. / 60) }); n != 0 {
		t.Fatalf("idle UI allocated %g objects per update", n)
	}
}

func TestHiddenManagerSkipsInputWorkers(t *testing.T) {
	man := idlePanelManager(t, uiBatchSize+1)
	for _, panel := range man.itrAll {
		panel.Entity().Deactivate()
		panel.flags.resetLastActive()
	}
	last := man.itrAll[len(man.itrAll)-1]
	man.hovered[0] = append(man.hovered[0], last)
	man.updateJobs = nil
	man.update(0)
	if len(man.updateJobs) != 0 || len(man.Hovered()) != 0 {
		t.Fatal("hidden overlay dispatched input workers or retained stale hover state")
	}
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
