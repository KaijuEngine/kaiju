/******************************************************************************/
/* stage_workspace_details_material_test.go                                   */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package stage_workspace

import (
	"os"
	"strings"
	"testing"
	"weak"

	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
)

type materialOpenerWorkspace struct {
	editor_workspace.Workspace
	opened []string
	result bool
}

func (m *materialOpenerWorkspace) OpenMaterial(id string) bool {
	m.opened = append(m.opened, id)
	return m.result
}

type materialTestEditor struct {
	*propertyEditor
	cache    content_database.Cache
	material editor_workspace.Workspace
	hasMat   bool
}

func (e *materialTestEditor) Cache() *content_database.Cache { return &e.cache }

func (e *materialTestEditor) Workspace(id string) (editor_workspace.Workspace, bool) {
	if id == "material" && e.hasMat {
		return e.material, true
	}
	return nil, false
}

func TestMaterialRightClickOpensMaterialStudio(t *testing.T) {
	w, base := newHierarchyWorkspace(t)
	studio := &materialOpenerWorkspace{result: true}
	ed := &materialTestEditor{
		propertyEditor: base,
		material:       studio,
		hasMat:         true,
	}
	w.ed = ed
	w.UiMan.Init(w.Host)
	dui := &w.detailsUI
	dui.workspace = weak.Make(w)
	doc, err := markup.DocumentFromHTMLAsset(&w.UiMan,
		"editor/ui/workspace/stage_workspace_details.go.html", nil, dui.setupFuncs())
	if err != nil {
		t.Fatal(err)
	}
	dui.doc = doc
	dui.detailsMaterial, _ = doc.GetElementById("detailsMaterial")

	// Empty material ID should be ignored.
	dui.setMaterialInputValue("")
	dui.detailsMaterial.UI.ExecuteEvent(ui.EventTypeRightClick)
	if len(studio.opened) != 0 {
		t.Fatalf("empty material ID triggered OpenMaterial: %v", studio.opened)
	}

	// Valid rendering material ID opens Material Studio.
	const matID = "mat-uuid-123"
	dui.setMaterialInputValue(matID)
	dui.detailsMaterial.UI.ExecuteEvent(ui.EventTypeRightClick)
	if len(studio.opened) != 1 || studio.opened[0] != matID {
		t.Fatalf("expected OpenMaterial(%q), got %v", matID, studio.opened)
	}

	// Missing Material Studio workspace is a no-op.
	ed.hasMat = false
	dui.detailsMaterial.UI.ExecuteEvent(ui.EventTypeRightClick)
	if len(studio.opened) != 1 {
		t.Fatalf("missing workspace triggered OpenMaterial: %v", studio.opened)
	}

	// Workspace that does not implement OpenMaterial is a no-op.
	ed.hasMat = true
	ed.material = nil
	dui.detailsMaterial.UI.ExecuteEvent(ui.EventTypeRightClick)
	if len(studio.opened) != 1 {
		t.Fatalf("non-opener workspace triggered OpenMaterial: %v", studio.opened)
	}

	// Native material returning false is handled cleanly.
	studio.result = false
	ed.material = studio
	dui.detailsMaterial.UI.ExecuteEvent(ui.EventTypeRightClick)
	if len(studio.opened) != 2 || studio.opened[1] != matID {
		t.Fatalf("expected native material attempt for %q, got %v", matID, studio.opened)
	}

	// Component ContentId field only opens Material fields.
	contentField := doc.GetElementsByClass("dataContentId")[2] // [0] mesh, [1] material, [2] component ContentId
	contentField.SetAttribute("data-type", "Mesh")
	contentField.SetAttribute("data-contentid", "mesh-uuid-1")
	contentField.UI.ExecuteEvent(ui.EventTypeRightClick)
	if len(studio.opened) != 2 {
		t.Fatalf("non-material ContentId triggered OpenMaterial: %v", studio.opened)
	}

	contentField.SetAttribute("data-type", (content_database.Material{}).TypeName())
	contentField.SetAttribute("data-contentid", "")
	contentField.UI.ExecuteEvent(ui.EventTypeRightClick)
	if len(studio.opened) != 2 {
		t.Fatalf("empty material ContentId triggered OpenMaterial: %v", studio.opened)
	}

	const compMatID = "mat-uuid-456"
	contentField.SetAttribute("data-contentid", compMatID)
	contentField.UI.ExecuteEvent(ui.EventTypeRightClick)
	if len(studio.opened) != 3 || studio.opened[2] != compMatID {
		t.Fatalf("expected component material OpenMaterial(%q), got %v", compMatID, studio.opened)
	}

	// Clearing the rendering material clears the stored ID.
	dui.setMaterialInputValue("")
	dui.detailsMaterial.UI.ExecuteEvent(ui.EventTypeRightClick)
	if len(studio.opened) != 3 {
		t.Fatalf("cleared material ID triggered OpenMaterial: %v", studio.opened)
	}
}

func TestStageDetailsTemplateIncludesMaterialRightClick(t *testing.T) {
	const templatePath = "../../editor_embedded_content/editor_content/editor/ui/workspace/stage_workspace_details.go.html"
	bin, err := os.ReadFile(templatePath)
	if err != nil {
		t.Fatal(err)
	}
	html := string(bin)
	for _, needle := range []string{
		`id="detailsMaterial" class="edInput dataContentId" data-type="Material" data-contentid="" onclick="clickSelectMaterial" onrightclick="openMaterial"`,
		`class="edInput dataContentId" data-type="" data-contentid="" onclick="clickSelectContentId" onrightclick="openMaterial"`,
		`Right-click the field to open it in Material Studio.`,
	} {
		if !strings.Contains(html, needle) {
			t.Fatalf("expected details template to contain %s", needle)
		}
	}
}
