package content_workspace

import (
	"testing"

	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/ui"
)

func (*focusTestEditor) BlurInterface()  {}
func (*focusTestEditor) FocusInterface() {}

func TestRVTContentDialog(t *testing.T) {
	cache := db.New()
	w := newFocusWorkspace(t, &cache)
	file := "Content/Meadow.rvt"
	w.editRVT("", file)
	if w.rvt == nil || !w.rvt.dirty() {
		t.Fatal("missing RVT draft")
	}
	w.rvt.el("layout").UI.ToSelect().PickOptionWithoutEvent(1)
	if err := w.rvt.save(); err != nil {
		t.Fatal(err)
	}
	cc, err := cache.Resolve(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"12", "8"} {
		w.openInEditor(cc)
		if w.rvt == nil || w.rvt.dirty() || w.rvt.src.Settings.Layout != "surface" {
			t.Fatal("RVT dialog did not restore saved fields")
		}
		w.rvt.el("uploads").UI.ToInput().SetText(text)
		if !w.rvt.dirty() {
			t.Fatal("no pending edit")
		}
		if err := w.rvt.save(); err != nil {
			t.Fatal(err)
		}
		w.openInEditor(cc)
		if got := w.rvt.el("uploads").UI.ToInput().Text(); got != text {
			t.Fatal("RVT uploads after reopening", got)
		}
		w.rvt.close(nil)
	}
	w.openInEditor(cc)
	w.rvt.el("layout").UI.ToSelect().PickOptionWithoutEvent(2)
	if err := w.rvt.save(); err != nil {
		t.Fatal(err)
	}
	w.openInEditor(cc)
	if w.rvt.src.Settings.Layout != "extended" || w.rvt.dirty() {
		t.Fatal("lost extended layout")
	}
	for index, mode := range []string{"gpu", "cpu", "auto"} {
		w.rvt.el("writerMode").UI.ToSelect().PickOption((index + 1) % 3)
		on := mode != "auto"
		for _, id := range []string{"adaptive", "compression"} {
			control := w.rvt.el(id).UI
			control.ToCheckbox().SetCheckedWithoutEvent(on)
			control.ExecuteEvent(ui.EventTypeChange)
		}
		if on {
			w.rvt.el("virtualSide").UI.ToInput().SetText("512")
			if w.rvt.el("border").UI.ToInput().Text() != "2" {
				t.Fatal("expected automatic border alignment")
			}
		} else {
			if err := w.rvt.save(); err == nil {
				t.Fatal("accepted 512 dense tiles")
			}
			w.rvt.el("virtualSide").UI.ToInput().SetText("32")
			w.rvt.el("border").UI.ToInput().SetText("1")
		}
		if !w.rvt.dirty() {
			t.Fatal("missed RVT writer edit")
		}
		if err := w.rvt.save(); err != nil {
			t.Fatal(err)
		}
		w.openInEditor(cc)
		cfg := w.rvt.src.Settings
		if w.rvt.dirty() || cfg.WriterMode != mode || cfg.Adaptive != on || cfg.Compression != on || on && cfg.VirtualSide != 512 {
			t.Fatal("lost writer settings", cfg)
		}
	}
	w.rvt.close(nil)
}
