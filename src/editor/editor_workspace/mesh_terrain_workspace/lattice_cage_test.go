package mesh_terrain_workspace

import (
	"testing"

	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

func TestTerrainLatticeCage(t *testing.T) {
	op := mt.Operation{Tool: "lattice", Center: matrix.Vec3{2, 3, 4}, Radius: 2, Size: matrix.Vec3{8, 0, 12}, CageX: 3, Rotation: matrix.Vec3{0, 90, 0}}
	c, err := newLatticeCage(op)
	if err != nil {
		t.Fatal(err)
	}
	var l previewLines
	c.draw(&l, 0, .1)
	want := op.Center.Add(matrix.QuaternionFromEuler(op.Rotation).Rotate(matrix.Vec3{0, 3, 6}))
	if c.count != 12 || l.vertices[10].Position.Distance(want) > .0001 || len(l.indices) != 2*(8+6+6+3*12) {
		t.Fatal("grid positions or edge count", l.vertices[10].Position, want, len(l.indices))
	}
	op.CageX, op.CageY, op.CageZ = 32, 32, 32
	c, err = newLatticeCage(op)
	if err != nil {
		t.Fatal(err)
	}
	l = previewLines{}
	c.draw(&l, 0, .1)
	if len(l.vertices) != 32768 || len(l.indices) != 2*3*31*32*32 {
		t.Fatal("dense grid did not share intersections")
	}
}

func TestTerrainLatticeGizmoMCP(t *testing.T) {
	w := terrainCameraFixture(t)
	h := inspectorMCP(w)
	inspectorRun(t, h, `t.set_tool{revision=t.inspector().revision,tool="lattice",settings={size={8,8,8},rotation={0,90,0},cageX=3,cageY=2,cageZ=2,strength=1}}`)
	v := &w.view
	c, err := newLatticeCage(w.op)
	if err != nil {
		t.Fatal(err)
	}
	dir := matrix.Vec3{-.2, -1, -.3}.Normal()
	pick := geometry.Ray{Origin: c.position(10).Subtract(dir.Scale(10)), Direction: dir}
	if !v.selectLatticePoint(pick) || w.pointIndex != 10 || w.el("pointIndex").UI.ToInput().Text() != "11" || len(w.op.Points) != 12 {
		t.Fatal("click did not open the correct cage point")
	}
	if v.elements.Gizmo != "move" {
		t.Fatal("picking a lattice point should enable the move gizmo")
	}
	if _, err := w.SetTerrainView(map[string]any{"selection": map[string]any{"gizmo": "move", "snap": .25}}); err != nil {
		t.Fatal(err)
	}
	drag := func(cancel bool) {
		t.Helper()
		p := v.gizmoPose()
		if p.target != "lattice" || p.axes[0].Distance(c.rotation.Rotate(matrix.Vec3{1, 0, 0})) > .0001 {
			t.Fatal("missing local move handle", p)
		}
		ray := func(d matrix.Float) geometry.Ray {
			return geometry.Ray{Origin: p.center.Add(p.axes[0].Scale(d)).Add(p.axes[1].Scale(5)), Direction: p.axes[1].Scale(-1)}
		}
		if !v.gizmoInput(ray(p.length*.7), true) || !v.gizmoInput(ray(p.length*.7+.47), false) {
			t.Fatal("could not drag local X")
		}
		v.finishGizmo(cancel)
	}
	rev := w.session.Revision
	drag(false)
	trial := w.preview
	if trial == nil || w.op.Points[10] != (matrix.Vec3{.5, 1, 0}) || w.el("point0").UI.ToInput().Text() != "0.5" {
		t.Fatal("handle did not update draft", w.op.Points[10], w.el("status").InnerLabel().Text())
	}
	drag(true)
	if w.preview != trial || w.op.Points[10][0] != .5 {
		t.Fatal("cancel should restore the prior trial")
	}
	drag(false)
	if w.preview == trial || w.session.Revision != rev {
		t.Fatal("second drag should refresh the same pending operation")
	}
	inspectorRun(t, h, `local i=t.inspector()
		assert(i.point==11 and i.settings.points[11][1]==1 and i.cage.count==12 and i.cage.position)
		t.tool_action{revision=i.revision,action="apply"}`)
	inspectorRun(t, h, `local d=t.current()
		assert(d.layers[d.active].operations[1].points[11][1]==1)
		t.set_tool{revision=t.inspector().revision,tool="lattice",point=4}`)
	inspectorRun(t, h, `local i=t.inspector()
		assert(i.point==4 and i.settings.points[4][2]==0 and i.cage.count==125)`)
	inspectorRun(t, h, `t.set_tool{revision=t.inspector().revision,settings={cageX=3,cageY=3,cageZ=3}}`)
	inspectorRun(t, h, `local i=t.inspector()
		assert(i.cage.count==27 and i.settings.points[14][2]==.5 and i.settings.points[27][2]==1)`)
}
