package mesh_terrain_workspace

import "testing"

func TestTerrainShapeDocument(t *testing.T) {
	w, click, _ := inspectorControls(t)
	click("apply")
	prior := w.session
	w.selectTool("cone")
	if w.el("shapeOutput").HasClass("hidden") {
		t.Fatal("missing independent output")
	}
	if err := w.newShapeDocument(); err == nil || w.session != prior {
		t.Fatal("unsaved source should block new output")
	}
	if err := w.Save(); err != nil {
		t.Fatal(err)
	}
	h := inspectorMCP(w)
	inspectorRun(t, h, `t.tool_action{revision=t.inspector().revision,action="shapeDocument"}`)
	if w.session.Doc.ID == prior.Doc.ID || w.session.Path != "" || !w.session.Dirty || len(w.session.Mesh.Positions) != 34 || w.session.Doc.Name != "Cone" {
		t.Fatal("shape did not create a separate unsaved document")
	}
	if !w.session.Undo() || len(w.session.Mesh.Positions) != 0 || !w.session.Redo() || len(w.session.Mesh.Positions) != 34 {
		t.Fatal("independent shape history")
	}
	if err := w.ShowTerrain(prior.Path, ""); err == nil {
		t.Fatal("new shape should require save")
	}
	if err := w.Save(); err != nil {
		t.Fatal(err)
	}
	if err := w.ShowTerrain(prior.Path, ""); err != nil {
		t.Fatal(err)
	}
	if w.session.Doc.ID != prior.Doc.ID || len(w.session.Mesh.Positions) != len(prior.Mesh.Positions) {
		t.Fatal("source terrain changed")
	}
}
