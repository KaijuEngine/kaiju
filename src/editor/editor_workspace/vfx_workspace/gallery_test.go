package vfx_workspace

import (
	"bytes"
	"fmt"
	"testing"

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
	job.start([]galleryEntry{{data: vfx.CampfireSource(), at: 3}}, nil, nil, 0, "night")
	old := job.out
	job.start([]galleryEntry{{data: nil}}, nil, nil, 0, "night")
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
