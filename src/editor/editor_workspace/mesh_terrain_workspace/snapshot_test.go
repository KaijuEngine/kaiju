package mesh_terrain_workspace

import (
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
)

func TestTerrainSnapshotControls(t *testing.T) {
	w, click, submit := inspectorControls(t)
	w.selectTool("convert")
	click("snapshotToggle")
	m := w.op.Source
	if m == nil || len(m.Indices) != 3 || w.el("snapshotDetails").HasClass("hidden") {
		t.Fatalf("triangle draft failed: %s", w.el("status").Attribute("title"))
	}
	submit("snapshotPivot", "1 0 1")
	submit("snapshotVertex", "2")
	submit("snapshotPosition", "0, 2, 1")
	submit("snapshotNormal", "0 0 1")
	submit("snapshotGroup", "42")
	submit("snapshotUV", "0.5 0.75")
	submit("snapshotColor", ".75 .5 .25 1")
	w.el("snapshotName").UI.ToInput().SetTextWithoutEvent("soil")
	click("snapshotAddChannel")
	submit("snapshotWeight", ".875")
	submit("snapshotSection", "7")
	s := w.op.Source
	if s.Pivot != (matrix.Vec3{1, 0, 1}) || s.Positions[1] != (matrix.Vec3{0, 2, 1}) || s.Normals[1] != matrix.Vec3Backward() || s.NormalGroups[1] != 42 ||
		s.UVs[1] != (matrix.Vec2{.5, .75}) || s.Colors[1] != (matrix.Color{.75, .5, .25, 1}) || s.Weights["soil"][1] != .875 || s.Sections[0] != 7 {
		t.Fatalf("wrong attributes %+v", s)
	}
	if m.Positions[1][1] != 0 || len(m.Weights) != 0 || len(w.session.Mesh.Positions) != 0 {
		t.Fatal("draft changed the original snapshot or the accepted terrain")
	}
	click("snapshotDuplicate")
	submit("snapshotPosition", "2 0 1")
	w.el("snapshotNewFace").UI.ToInput().SetTextWithoutEvent("3 2 4")
	click("snapshotAddFace")
	if v, f := w.sourceSelection(); v != 4 || f != 2 || w.op.Source.Weights["soil"][3] != .875 || w.op.Source.Sections[1] != 7 {
		t.Fatalf("duplicate selection %d %d %s", v, f, w.el("status").Attribute("title"))
	}
	click("snapshotFlip")
	if !slices.Equal(w.op.Source.Indices[3:], []uint32{2, 3, 1}) {
		t.Fatal("flip did not reverse winding")
	}
	submit("snapshotCorners", "3 2 4")
	click("snapshotNormals")
	if w.op.Source.Normals[1] == matrix.Vec3Backward() {
		t.Fatal("source normals were not recalculated")
	}
	click("snapshotRemoveFace")
	click("snapshotRemove")
	click("snapshotDropChannel")
	if len(w.op.Source.Positions) != 3 || len(w.op.Source.Indices) != 3 || len(w.op.Source.Weights) != 0 || len(s.Weights) != 1 {
		t.Fatal("removal changed an old snapshot or lost attribute alignment")
	}
	click("snapshotToggle")
	if v, f := w.sourceSelection(); v != 0 || f != 0 {
		t.Fatal("closing panel left stale source selection")
	}
}

func TestTerrainSnapshotTrialAndUndo(t *testing.T) {
	w, click, submit := inspectorControls(t)
	w.selectTool("convert")
	click("snapshotToggle")
	click("preview")
	if w.preview == nil {
		t.Fatal(w.el("status").Attribute("title"))
	}
	submit("snapshotPosition", "-1 1 -1")
	if w.preview.Mesh.Positions[0][1] != 1 || len(w.session.Mesh.Indices) != 0 {
		t.Fatal("source did not update only the trial")
	}
	click("apply")
	w.session.Active = 0
	w.operation = 0
	if err := w.operationAction("load"); err != nil {
		t.Fatal(err)
	}
	original := w.session.Layer(0).Operations[0].Source
	click("snapshotToggle")
	click("tryUpdate")
	submit("snapshotPosition", "-1 2 -1")
	if w.preview == nil || w.preview.Mesh.Positions[0][1] != 2 || original.Positions[0][1] != 1 || w.session.Mesh.Positions[0][1] != 1 {
		t.Fatal("replacement did not isolate the existing operation")
	}
	click("cancel")
	if w.preview != nil || w.session.Mesh.Positions[0][1] != 1 {
		t.Fatal("discard changed source")
	}
	click("updateOperation")
	if w.session.Mesh.Positions[0][1] != 2 {
		t.Fatal(w.el("status").Attribute("title"))
	}
	w.Undo()
	if w.session.Mesh.Positions[0][1] != 1 || original.Positions[0][1] != 1 {
		t.Fatal("undo did not restore source")
	}
}

func TestTerrainSnapshotRejectsInvalidEdits(t *testing.T) {
	w, click, submit := inspectorControls(t)
	w.selectTool("convert")
	click("snapshotToggle")
	click("preview")
	original, trial := w.op.Source, w.preview
	for id, value := range map[string]string{"snapshotFace": "0", "snapshotVertex": "4", "snapshotColor": "1 2 3", "snapshotPosition": "1 NaN 1", "snapshotGroup": "-1", "snapshotCorners": "1 2 2", "snapshotSection": "-1"} {
		submit(id, value)
		if original != w.op.Source || trial != w.preview || w.el("status").Attribute("title") == "" {
			t.Fatalf("invalid input %s %q changed the trial", id, value)
		}
	}
	click("snapshotRemove")
	if !strings.Contains(w.el("status").Attribute("title"), "unused") || w.op.Source != original {
		t.Fatal("removed a referenced vertex")
	}
	if err := w.selectSource(2, 1); err != nil {
		t.Fatal(err)
	}
	w.op.Delta = matrix.Vec3{2, 0, 4}
	w.op.Scale = matrix.Vec3{2, 2, 2}
	var lines previewLines
	w.snapshotGuide(&lines, .1)
	if len(lines.indices) != 12 || !matrix.Vec3Approx(lines.vertices[0].Position, matrix.Vec3{1.85, 0, 6}) {
		t.Fatal("mesh selection guide did not follow the transformed vertex")
	}
}
