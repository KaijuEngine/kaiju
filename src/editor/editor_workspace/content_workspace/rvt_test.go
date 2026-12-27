package content_workspace

import (
	"testing"

	db "kaijuengine.com/editor/project/project_database/content_database"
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
	w.rvt.close(nil)
}
