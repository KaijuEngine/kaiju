/******************************************************************************/
/* stage_workspace_details_entity_id_test.go                                  */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package stage_workspace

import (
	"os"
	"strings"
	"testing"
	"weak"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/matrix"
)

func TestEntityIdRightClickSelectsLinkedEntity(t *testing.T) {
	w, editor := newHierarchyWorkspace(t)
	w.UiMan.Init(w.Host)
	dui := &w.detailsUI
	dui.workspace = weak.Make(w)
	doc, err := markup.DocumentFromHTMLAsset(&w.UiMan,
		"editor/ui/workspace/stage_workspace_details.go.html", nil, dui.setupFuncs())
	if err != nil {
		t.Fatal(err)
	}
	dui.doc = doc
	field := doc.GetElementsByClass("dataEntityId")[0]
	man := w.stageView.Manager()
	source := man.AddEntity("Source", matrix.Vec3Zero())
	target := man.AddEntity("Target", matrix.Vec3Zero())
	man.SelectEntity(source)
	id := engine.EntityId(target.StageData.Description.Id)
	target.Lock()
	for _, ref := range []engine.EntityId{"", "missing", id} {
		dui.setEntityIdInputValue(field, ref)
		field.UI.ExecuteEvent(ui.EventTypeRightClick)
		if len(man.Selection()) != 1 || !man.IsSelected(source) {
			t.Fatalf("unselectable reference %q changed selection", ref)
		}
	}
	target.Unlock()
	field.UI.ExecuteEvent(ui.EventTypeRightClick)
	if len(man.Selection()) != 1 || !man.IsSelected(target) {
		t.Fatal("right-click did not replace selection with the linked entity")
	}
	editor.history.Undo()
	if len(man.Selection()) != 1 || !man.IsSelected(source) {
		t.Fatal("undo did not restore the original selection")
	}
}

func TestEntityIdDisplayNameIncludesFriendlyNameAndId(t *testing.T) {
	got := entityIdDisplayName("Target Entity", engine.EntityId("target-id"))
	want := "Target Entity (target-id)"
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}

func TestStageDetailsTemplateIncludesEntityIdControl(t *testing.T) {
	const templatePath = "../../editor_embedded_content/editor_content/editor/ui/workspace/stage_workspace_details.go.html"
	bin, err := os.ReadFile(templatePath)
	if err != nil {
		t.Fatal(err)
	}
	html := string(bin)
	for _, needle := range []string{
		`class="edInput dataEntityId"`,
		`onclick="clickSelectEntityId"`,
		`ondrop="entityIdDrop"`,
		`onclick="clearEntityId"`,
		`class="edInput dataContentId"`,
		`onclick="clickSelectContentId"`,
		`id="detailsMaterialBlock"`,
		`onclick="clickSelectMaterial"`,
		`ondrop="materialIdDrop"`,
	} {
		if !strings.Contains(html, needle) {
			t.Fatalf("expected details template to contain %s", needle)
		}
	}
}
