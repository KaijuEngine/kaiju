package vfxdoc

import (
	"bytes"
	"testing"

	"kaijuengine.com/vfx"
)

func TestCompositionAndLocks(t *testing.T) {
	d, err := New(vfx.CampfireSource())
	if err != nil {
		t.Fatal(err)
	}
	src, _ := vfx.PresetSource("helix-conduit")
	child, err := vfx.Decode(src)
	if err != nil {
		t.Fatal(err)
	}
	if err = d.Compose(&child, "", "Gameplay/Magic"); err != nil {
		t.Fatal(err)
	}
	impact, ok := d.Effect().Layer("Gameplay/Magic/Impact")
	if !ok || impact.Group != "Gameplay/Magic" || impact.Emission.At != "Gameplay/Magic/connect" {
		t.Fatalf("impact %#v", impact)
	}
	if err = d.Compose(&child, "", "Gameplay/Magic"); err == nil {
		t.Fatal("duplicate folder silently merged")
	}
	if !d.Undo() || d.Dirty() || !d.Redo() {
		t.Fatal("composition history")
	}
	if err = d.Edit(func(f *vfx.Effect) { f.Layers[0].Locked = true }); err != nil {
		t.Fatal(err)
	}
	prev := d.Data()
	if err = d.Edit(func(f *vfx.Effect) { f.Layers[0].Rate++ }); err == nil || !bytes.Equal(prev, d.Data()) {
		t.Fatal("mutated locked layer")
	}
	if err = d.Edit(func(f *vfx.Effect) { f.Layers[0].Locked = false }); err != nil {
		t.Fatal(err)
	}
	if err = d.ShareRecipe(0, "dust", false); err != nil {
		t.Fatal(err)
	}
	if err = d.AddRecipe("dust", "Drift"); err != nil {
		t.Fatal(err)
	}
	if err = d.Edit(func(f *vfx.Effect) {
		l, _ := f.Layer("Drift")
		l.Rate = 17
		f.Layers[0].Radius = 5
	}); err != nil {
		t.Fatal(err)
	}
	if err = d.ShareRecipe(0, "", true); err != nil {
		t.Fatal(err)
	}
	l, _ := d.Effect().Layer("Drift")
	if l.Radius != 5 || l.Rate != 17 {
		t.Fatal("missing new default or sibling override")
	}
	if err = d.DetachRecipe(0); err != nil || d.Recipe(0) != "" {
		t.Fatal(err)
	}
}

func TestComposePresets(t *testing.T) {
	for _, preset := range vfx.Library() {
		t.Run(preset.ID, func(t *testing.T) {
			d, _ := New(vfx.CampfireSource())
			data, _ := vfx.PresetSource(preset.ID)
			child, err := vfx.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if err = d.Compose(&child, "", "Child"); err != nil {
				t.Fatal(err)
			}
		})
	}
}
