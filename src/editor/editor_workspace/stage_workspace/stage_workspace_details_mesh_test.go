/******************************************************************************/
/* stage_workspace_details_mesh_test.go                                       */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package stage_workspace

import (
	"errors"
	"os"
	"strings"
	"testing"
	"weak"

	"kaijuengine.com/editor/editor_events"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

type meshTestEditor struct {
	*propertyEditor
	cache      content_database.Cache
	events     editor_events.EditorEvents
	workspaces []string
	selectErr  error
}

func (e *meshTestEditor) Cache() *content_database.Cache           { return &e.cache }
func (e *meshTestEditor) Events() *editor_events.EditorEvents      { return &e.events }
func (e *meshTestEditor) SelectWorkspace(id string) error {
	e.workspaces = append(e.workspaces, id)
	return e.selectErr
}

func TestMeshRightClickFocusesContentBrowser(t *testing.T) {
	w, base := newHierarchyWorkspace(t)
	ed := &meshTestEditor{propertyEditor: base}
	const meshID = "mesh-uuid-123"
	var cc content_database.CachedContent
	cc.Path = "Content/Models/Chair.glb"
	cc.Config.Name = "Chair"
	cc.Config.Type = (content_database.Mesh{}).TypeName()
	cc.Config.ID = meshID
	ed.cache.IndexCachedContent(cc)

	var focused []string
	ed.events.OnFocusContent.Add(func(id string) {
		focused = append(focused, id)
	})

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
	dui.detailsMesh, _ = doc.GetElementById("detailsMesh")

	// Empty, primitive, and missing mesh IDs should not switch workspaces or focus content.
	for _, ref := range []string{"", string(rendering.PrimitiveMeshTexturableCube), "missing-mesh"} {
		dui.setMeshInputValue(ref)
		dui.detailsMesh.UI.ExecuteEvent(ui.EventTypeRightClick)
		if len(ed.workspaces) != 0 || len(focused) != 0 {
			t.Fatalf("invalid mesh ref %q triggered content navigation: workspaces=%v focused=%v", ref, ed.workspaces, focused)
		}
	}

	// Valid rendering mesh switches to Content and focuses the asset ID.
	dui.setMeshInputValue(meshID)
	dui.detailsMesh.UI.ExecuteEvent(ui.EventTypeRightClick)
	if len(ed.workspaces) != 1 || ed.workspaces[0] != "content" || len(focused) != 1 || focused[0] != meshID {
		t.Fatalf("expected content navigation for %q, got workspaces=%v focused=%v", meshID, ed.workspaces, focused)
	}

	// Submesh ref preserves the full reference for Content to expand and select.
	subRef := kaiju_mesh.MeshRefString(meshID, "seat")
	dui.setMeshInputValue(subRef)
	dui.detailsMesh.UI.ExecuteEvent(ui.EventTypeRightClick)
	if len(ed.workspaces) != 2 || ed.workspaces[1] != "content" || len(focused) != 2 || focused[1] != subRef {
		t.Fatalf("expected submesh navigation for %q, got workspaces=%v focused=%v", subRef, ed.workspaces, focused)
	}

	// Workspace switch error prevents firing OnFocusContent.
	ed.selectErr = errors.New("content disabled")
	dui.detailsMesh.UI.ExecuteEvent(ui.EventTypeRightClick)
	if len(focused) != 2 {
		t.Fatalf("SelectWorkspace error still fired OnFocusContent: %v", focused)
	}
	ed.selectErr = nil

	// Component ContentId field routes Mesh fields to Content and ignores other types.
	contentField := doc.GetElementsByClass("dataContentId")[2] // [0] mesh, [1] material, [2] component ContentId
	contentField.SetAttribute("data-type", (content_database.Texture{}).TypeName())
	contentField.SetAttribute("data-contentid", meshID)
	contentField.UI.ExecuteEvent(ui.EventTypeRightClick)
	if len(focused) != 2 {
		t.Fatalf("Texture ContentId triggered mesh navigation: %v", focused)
	}

	contentField.SetAttribute("data-type", (content_database.Mesh{}).TypeName())
	contentField.SetAttribute("data-contentid", "")
	contentField.UI.ExecuteEvent(ui.EventTypeRightClick)
	if len(focused) != 2 {
		t.Fatalf("empty Mesh ContentId triggered mesh navigation: %v", focused)
	}

	contentField.SetAttribute("data-contentid", subRef)
	contentField.UI.ExecuteEvent(ui.EventTypeRightClick)
	if len(focused) != 3 || focused[2] != subRef {
		t.Fatalf("expected component mesh navigation for %q, got %v", subRef, focused)
	}

	// Clearing the rendering mesh clears the stored ID.
	dui.setMeshInputValue("")
	dui.detailsMesh.UI.ExecuteEvent(ui.EventTypeRightClick)
	if len(focused) != 3 {
		t.Fatalf("cleared mesh ID triggered content navigation: %v", focused)
	}
}

func TestStageDetailsTemplateIncludesMeshRightClick(t *testing.T) {
	const templatePath = "../../editor_embedded_content/editor_content/editor/ui/workspace/stage_workspace_details.go.html"
	bin, err := os.ReadFile(templatePath)
	if err != nil {
		t.Fatal(err)
	}
	html := string(bin)
	for _, needle := range []string{
		`id="detailsMesh" class="edInput dataContentId" data-type="Mesh" data-contentid="" onclick="clickSelectMesh" onrightclick="openMesh"`,
		`class="edInput dataContentId" data-type="" data-contentid="" onclick="clickSelectContentId" onrightclick="openContent"`,
		`Right-click the field to open it in the Content browser.`,
	} {
		if !strings.Contains(html, needle) {
			t.Fatalf("expected details template to contain %s", needle)
		}
	}
}
