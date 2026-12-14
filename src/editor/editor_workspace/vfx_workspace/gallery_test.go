package vfx_workspace

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"kaijuengine.com/editor/automation"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

func TestGallerySnapshotOwnership(t *testing.T) {
	w := new(Workspace)
	source := bytes.Clone(vfx.CampfireSource())
	if err := w.pinVariation(" Wind ", source, "Artist"); err != nil {
		t.Fatal(err)
	}
	source[0] = 0
	if !bytes.Equal(w.gallery.variants[0].data, vfx.CampfireSource()) {
		t.Fatal("snapshot aliases caller's memory")
	}
	if err := w.pinVariation("Malformed", source, "Agent"); err == nil {
		t.Fatal("accepted a corrupt snapshot")
	}
	for _, name := range []string{"Wind", " "} {
		if err := w.pinVariation(name, vfx.CampfireSource(), "Agent"); err == nil {
			t.Fatalf("accepted %q", name)
		}
	}
	for i := 1; i < galleryLimit; i++ {
		if err := w.pinVariation(fmt.Sprint(i), vfx.CampfireSource(), "Agent"); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.pinVariation("overflow", vfx.CampfireSource(), "Artist"); err == nil || len(w.gallery.variants) != galleryLimit {
		t.Fatal("unexpected gallery capacity")
	}
}

func TestGalleryWorkerReplacement(t *testing.T) {
	var job galleryJob
	defer job.stop()
	job.start([]galleryEntry{{data: vfx.CampfireSource(), at: 3}}, nil, nil, 0, "night", automation.GalleryPlayback{})
	old := job.out
	job.start([]galleryEntry{{data: nil}}, nil, nil, 0, "night", automation.GalleryPlayback{})
	if result, ok := <-job.out; !ok || result.err == nil {
		t.Fatal("stale thumbnail published to new list")
	}
	for range old {
	} // canceled worker must not block on an abandoned channel
	job.stop()
	if job.out != nil || job.cancel != nil {
		t.Fatal("retained canceled state")
	}
}

func TestGalleryReplaysTriggerAndMotion(t *testing.T) {
	w := headlessWorkspace(t)
	if err := w.model.Edit(func(e *vfx.Effect) {
		burst := vfx.Sparks("Burst")
		burst.Rate, burst.Emission, burst.Lifetime = 0, vfx.Emission{}, matrix.Vec2{2, 2}
		burst.Events = []vfx.Event{{On: "trigger", Name: "release", Count: 3}}
		trail := burst.Clone("Trail")
		trail.Events, trail.RatePerUnit = nil, 10
		e.Layers = []vfx.Layer{burst, trail}
	}); err != nil {
		t.Fatal(err)
	}
	bindPreview(t, &w.player, *w.model.Effect(), true)
	w.player.seek(1)
	w.player.setTrigger("release")
	w.player.setMoving(true)
	settle(t, &w.player)
	if live, _ := w.player.stats(-1); live != 18 {
		t.Fatal("expected 3 triggered particles and 15 from distance", live)
	}
	if _, err := w.BeginCapture([]float64{1}, nil, vfx.CampfireSource(), PreviewOptions{}); err == nil || !strings.Contains(err.Error(), "release") {
		t.Fatal("incompatible trigger should be reported before rendering", err)
	}
	check := func(want int) {
		t.Helper()
		// Both sides of Gallery are recompiled and have distinct plan pointers.
		plan, err := vfx.Parse(w.model.Data())
		if err != nil {
			t.Fatal(err)
		}
		player, _ := plan.NewPool(1).Acquire()
		c := w.beginCapture(&testPreview{player, make([]bool, plan.Layers())}, plan, w.player.duration, nil)
		defer c.Close()
		settle(t, &c.player)
		if got, _ := c.player.stats(-1); got != want {
			t.Fatalf("gallery=%v variations=%v got %d particles, want %d", w.gallery.open, w.gallery.variations, got, want)
		}
	}
	check(18) // private capture
	w.gallery.open = true
	check(0) // independent preset browser
	w.gallery.variations = true
	check(18)
	if w.player.hidden || w.player.trigger != "release" || !w.player.moving || w.player.seconds() != 1 {
		t.Fatal("comparison changed working playback")
	}
}
