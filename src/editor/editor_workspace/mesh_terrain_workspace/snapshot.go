package mesh_terrain_workspace

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

// Like terrain.inspect, use one-based IDs for vertices, faces and corners.
// Selection belongs to a single immutable snapshot. Loading another operation
// must not silently address the same vertex number on a different mesh.
type snapshotSelection struct {
	mesh         *mt.Mesh
	vertex, face int
	channel      string
}

func (w *Workspace) sourceSelection() (vertex, face int) {
	s := &w.snapshot
	if s.mesh == nil || s.mesh != w.op.Source {
		return 0, 0
	}
	return s.vertex, s.face
}

func (w *Workspace) selectSource(vertex, face int) error {
	m := w.op.Source
	if vertex == 0 && face == 0 {
		w.snapshot = snapshotSelection{}
	} else {
		if m == nil || len(m.Indices) == 0 {
			return errors.New("choose a nonempty source mesh first")
		}
		if vertex < 0 || vertex > len(m.Positions) || face < 0 || face > len(m.Indices)/3 {
			return fmt.Errorf("choose vertex 1 to %d and face 1 to %d", len(m.Positions), len(m.Indices)/3)
		}
		v, f := w.sourceSelection()
		if vertex == 0 {
			vertex = max(1, v)
		}
		if face == 0 {
			face = max(1, f)
		}
		w.snapshot = snapshotSelection{mesh: m, vertex: vertex, face: face, channel: w.snapshot.channel}
	}
	if w.opened {
		w.showSnapshot()
		w.view.showPath()
	}
	return nil
}

func (w *Workspace) showSnapshot() {
	m, s := w.op.Source, &w.snapshot
	visible := slices.Contains(mt.VisibleToolControls(w.op), "source")
	if !visible || m != s.mesh {
		*s = snapshotSelection{}
	}
	w.show("snapshotPanel", visible, "group")
	w.show("snapshotDetails", s.mesh != nil, "group")
	if !visible {
		return
	}
	if m == nil || len(m.Indices) == 0 {
		w.label("snapshotToggle", w.messages().Label("editor.terrain.newTriangleSnapshot", "New triangle snapshot"))
		return
	}
	if s.mesh == nil {
		w.label("snapshotToggle", w.messages().Label("editor.terrain.editMeshSnapshot", "Edit mesh snapshot"))
		return
	}
	w.label("snapshotToggle", w.messages().Label("editor.terrain.hideMeshSnapshot", "Hide mesh snapshot"))
	write := func(id string, x any) {
		w.el("snapshot" + id).UI.ToInput().SetTextWithoutEvent(fieldText(reflect.ValueOf(x)))
	}
	vertex, _ := m.InspectVertex(s.vertex)
	face, _ := m.InspectFace(s.face)
	w.label("snapshotVertexTitle", w.messages().FormatLabel("editor.terrain.report.vertex", "Vertex {id} of {n}", localization.Args{"id": s.vertex, "n": len(m.Positions)}))
	w.label("snapshotFaceTitle", w.messages().FormatLabel("editor.terrain.report.face", "Face {id} of {n}", localization.Args{"id": s.face, "n": len(m.Indices) / 3}))
	write("Vertex", s.vertex)
	write("Face", s.face)
	write("Pivot", m.Pivot)
	write("Position", vertex.Position)
	if len(m.Normals) > 0 {
		write("Normal", vertex.Normal)
	} else {
		write("Normal", "")
	}
	if len(m.UVs) == 0 {
		vertex.UV = vertex.Position.XZ()
	}
	write("Group", vertex.NormalGroup)
	write("UV", vertex.UV)
	write("Color", vertex.Color)
	write("Corners", face.Corners)
	write("Section", face.Section)
	names := slices.Sorted(maps.Keys(m.Weights))
	w.show("snapshotChannels", len(names) > 0, "group")
	if len(names) > 0 {
		picker := w.el("snapshotChannel").UI.ToSelect()
		picker.ClearOptions()
		for _, name := range names {
			picker.AddOption(name, name)
		}
		index := max(0, slices.Index(names, s.channel))
		picker.PickOptionWithoutEvent(index)
		s.channel = names[index]
		write("Weight", vertex.Weights[s.channel])
	} else {
		s.channel = ""
	}
}

func (w *Workspace) snapshotControl(action string) {
	if err := w.editSnapshot(action); err != nil {
		w.showSnapshot()
		w.status(w.inputDiagnostic(err))
	}
}

func (w *Workspace) editSnapshot(action string) error {
	if w.proposal != nil || w.session.Stroking() {
		return errors.New("finish the stroke or review the proposal before editing a source")
	}
	s, m := w.snapshot, w.op.Source
	if action == "toggle" {
		if m == nil || len(m.Indices) == 0 {
			next := w.op
			next.Source = &mt.Mesh{Positions: []matrix.Vec3{{-1, 0, -1}, {0, 0, 1}, {1, 0, -1}}, Indices: []uint32{0, 1, 2}}
			return w.acceptSnapshotEdit(next, snapshotSelection{vertex: 1, face: 1})
		}
		if s.mesh == nil {
			return w.selectSource(1, 1)
		}
		return w.selectSource(0, 0)
	}
	if m == nil || s.mesh != m {
		return errors.New("open the mesh snapshot before editing it")
	}
	text := func(id string) string { return strings.TrimSpace(w.el("snapshot" + id).UI.ToInput().Text()) }
	switch action {
	case "vertex", "face":
		id := "Vertex"
		if action == "face" {
			id = "Face"
		}
		n, err := strconv.Atoi(text(id))
		if err != nil || n < 1 {
			return errors.New("enter an ID starting at 1")
		}
		if action == "vertex" {
			return w.selectSource(n, 0)
		}
		return w.selectSource(0, n)
	case "prevVertex":
		return w.selectSource(max(1, s.vertex-1), 0)
	case "nextVertex":
		return w.selectSource(min(len(m.Positions), s.vertex+1), 0)
	case "prevFace":
		return w.selectSource(0, max(1, s.face-1))
	case "nextFace":
		return w.selectSource(0, min(len(m.Indices)/3, s.face+1))
	case "channel":
		w.snapshot.channel = w.el("snapshotChannel").UI.ToSelect().Value()
		w.showSnapshot()
		return nil
	}

	read := func(id string, dst any) error { return setValue(reflect.ValueOf(dst).Elem(), text(id)) }
	edit := mt.InputEdit{Kind: "vertex", Index: s.vertex}
	var err error
	switch action {
	case "position":
		edit.Position = new(matrix.Vec3)
		err = read("Position", edit.Position)
	case "normal":
		edit.Normal = new(matrix.Vec3)
		err = read("Normal", edit.Normal)
	case "normalGroup":
		group, e := strconv.ParseUint(text("Group"), 10, 32)
		if e != nil {
			return errors.New("enter a nonnegative 32-bit normal group ID")
		}
		value := uint32(group)
		edit.NormalGroup = &value
	case "uv":
		edit.UV = new(matrix.Vec2)
		err = read("UV", edit.UV)
	case "color":
		edit.Color = new(matrix.Color)
		err = read("Color", edit.Color)
	case "weight":
		edit.Channel, edit.Value = s.channel, new(matrix.Float)
		err = read("Weight", edit.Value)
	case "addChannel":
		s.channel = text("Name")
		edit = mt.InputEdit{Kind: action, Channel: s.channel}
	case "removeChannel":
		edit = mt.InputEdit{Kind: action, Channel: s.channel}
	case "pivot":
		edit = mt.InputEdit{Kind: action, Pivot: new(matrix.Vec3)}
		err = read("Pivot", edit.Pivot)
	case "recalculateNormals":
		edit = mt.InputEdit{Kind: action}
	case "duplicateVertex", "removeVertex":
		edit.Kind = action
	case "section":
		edit = mt.InputEdit{Kind: "face", Index: s.face, Section: new(int)}
		err = read("Section", edit.Section)
	case "corners", "flip":
		face, _ := m.InspectFace(s.face)
		ids := [3]int{int(face.Corners[0]), int(face.Corners[1]), int(face.Corners[2])}
		if action == "flip" {
			ids[1], ids[2] = ids[2], ids[1]
		} else {
			err = read("Corners", &ids)
		}
		edit = mt.InputEdit{Kind: "face", Index: s.face, Corners: &ids}
	case "addFace":
		face, _ := m.InspectFace(s.face)
		edit = mt.InputEdit{Kind: action, Corners: new([3]int), Section: &face.Section}
		err = read("NewFace", edit.Corners)
	case "removeFace":
		if len(m.Indices) == 3 {
			return errors.New("keep at least one triangle or clear the source mesh")
		}
		edit = mt.InputEdit{Kind: action, Index: s.face}
	default:
		return errors.New("unknown source mesh edit")
	}
	if err != nil {
		return fmt.Errorf("source %s: %w", action, err)
	}
	next, err := mt.EditOperationInputs(w.op, []mt.InputEdit{edit})
	if err != nil {
		return err
	}
	s.vertex = min(s.vertex, len(next.Source.Positions))
	s.face = min(s.face, len(next.Source.Indices)/3)
	switch action {
	case "duplicateVertex":
		s.vertex = len(next.Source.Positions)
	case "addFace":
		s.face = len(next.Source.Indices) / 3
	}
	if err = w.acceptSnapshotEdit(next, s); err != nil {
		return err
	}
	if action == "addChannel" {
		w.el("snapshotName").UI.ToInput().SetTextWithoutEvent("")
	}
	if action == "addFace" {
		w.el("snapshotNewFace").UI.ToInput().SetTextWithoutEvent("")
	}
	return nil
}

// Preserve an active trial if the changed source breaks this operation or a
// downstream modifier. No accepted operation or source asset is edited here.
func (w *Workspace) acceptSnapshotEdit(next mt.Operation, s snapshotSelection) error {
	before := w.snapshot
	s.mesh = next.Source
	w.snapshot = s
	if err := w.installToolInput(next); err != nil {
		w.snapshot = before
		return err
	}
	w.status(w.messages().Label("editor.terrain.sourceDraftEditedApplyOrUpdateThe", "Source draft edited. Apply or update the operation to keep the change."))
	return nil
}

// Marker and outline are transformed in the same order as the source
// modifier. Only four positions are needed, even on large imported meshes.
func (w *Workspace) snapshotGuide(l *previewLines, size matrix.Float) {
	v, f := w.sourceSelection()
	if v == 0 {
		return
	}
	op := &w.op
	m := op.Source
	scale := op.Scale
	if scale.IsZero() {
		scale = matrix.Vec3One()
	}
	q := matrix.QuaternionFromEuler(op.Rotation)
	world := func(i int) matrix.Vec3 {
		return q.MultiplyVec3(m.Positions[i-1].Subtract(m.Pivot).Multiply(scale)).Add(m.Pivot.Add(op.Delta))
	}
	face, _ := m.InspectFace(f)
	tri := face.Corners
	guide := mt.Mesh{
		Positions: []matrix.Vec3{world(v), world(int(tri[0])), world(int(tri[1])), world(int(tri[2]))},
		Indices:   []uint32{1, 2, 3},
	}
	l.inspection(&guide, 1, 1, size*1.5)
}
