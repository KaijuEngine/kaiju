package mesh_terrain_workspace

import (
	"fmt"
	"kaijuengine.com/localization"
	"maps"
	"slices"
	"strconv"
	"strings"

	terrain "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/matrix"
)

// Only the selection changes here. Rebuilding the topology report on every
// click would walk the entire mesh even though just one triangle is needed.
func (w *Workspace) inspectSurface(kind, text string) {
	m := &w.previewSession().Mesh
	target, count := &w.inspectVertex, len(m.Positions)
	if kind == "face" {
		target, count = &w.inspectFace, len(m.Indices)/3
	}
	id, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || id < 1 || id > count {
		w.status(w.messages().FormatLabel("editor.terrain.report.pickElement", "Enter a {kind} ID from 1 to {n}.", localization.Args{"kind": terrainChoice(w.messages(), kind), "n": count}))
	} else {
		*target = id
		w.status(w.messages().FormatLabel("editor.terrain.report.inspectElement", "Inspecting {kind} {id}.", localization.Args{"kind": terrainChoice(w.messages(), kind), "id": id}))
	}
	w.showSurfaceSelection()
	w.view.showPath()
}

func (w *Workspace) inspectHit(hit terrainHit) {
	m := &w.previewSession().Mesh
	f, ok := m.InspectFace(hit.face + 1)
	if !ok {
		return
	}
	w.inspectFace = hit.face + 1
	best := matrix.Inf(1)
	for _, id := range f.Corners {
		if d := m.Positions[id-1].Subtract(hit.point).LengthSquared(); d < best {
			w.inspectVertex, best = int(id), d
		}
	}
	w.showSurfaceSelection()
	w.view.showPath()
}

func (w *Workspace) showSurfaceSelection() {
	m := &w.previewSession().Mesh
	w.inspectVertex = min(len(m.Positions), max(1, w.inspectVertex))
	w.inspectFace = min(len(m.Indices)/3, max(1, w.inspectFace))
	w.el("inspectVertex").UI.ToInput().SetTextWithoutEvent(strconv.Itoa(w.inspectVertex))
	w.el("inspectFace").UI.ToInput().SetTextWithoutEvent(strconv.Itoa(w.inspectFace))
	if f, ok := m.InspectFace(w.inspectFace); ok {
		w.label("inspectFaceText", w.messages().FormatLabel("editor.terrain.report.corners", "Corners  {corners}\nSection  {section}", localization.Args{"corners": fmt.Sprintf("%d, %d, %d", f.Corners[0], f.Corners[1], f.Corners[2]), "section": f.Section}))
	} else {
		w.label("inspectFaceText", w.messages().Label("editor.terrain.noFaces", "No faces"))
	}
	v, ok := m.InspectVertex(w.inspectVertex)
	if !ok {
		w.label("inspectVertexText", w.messages().Label("editor.terrain.noVertices", "No vertices"))
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "XYZ  %g, %g, %g\n%s  %g, %g, %g", v.Position[0], v.Position[1], v.Position[2], w.messages().Label("editor.terrain.report.normal", "Normal"), v.Normal[0], v.Normal[1], v.Normal[2])
	if len(m.NormalGroups) > 0 {
		fmt.Fprintf(&b, "\n%s  %d", w.messages().Label("editor.terrain.report.normalGroup", "Normal group"), v.NormalGroup)
	}
	if name := w.view.diagnostics.UVSet; name != "" {
		if u, v, ok := inspectorUVPair(m, name); ok {
			fmt.Fprintf(&b, "\nUV %s  %g, %g", name, u[w.inspectVertex-1], v[w.inspectVertex-1])
		}
	} else if len(m.UVs) > 0 {
		fmt.Fprintf(&b, "\nUV  %g, %g", v.UV[0], v.UV[1])
	}
	fmt.Fprintf(&b, "\nRGBA  %g, %g, %g, %g", v.Color[0], v.Color[1], v.Color[2], v.Color[3])
	for _, name := range slices.Sorted(maps.Keys(v.Weights)) {
		fmt.Fprintf(&b, "\n%s  %g", name, v.Weights[name])
	}
	w.label("inspectVertexText", b.String())
}

func (l *previewLines) inspection(m *terrain.Mesh, vertex, face int, scale matrix.Float) {
	if vertex > 0 && vertex <= len(m.Positions) {
		l.marker(m.Positions[vertex-1], scale)
	}
	if f, ok := m.InspectFace(face); ok {
		a, b, c := m.Positions[f.Corners[0]-1], m.Positions[f.Corners[1]-1], m.Positions[f.Corners[2]-1]
		n := b.Subtract(a).Cross(c.Subtract(a))
		if n.LengthSquared() > 0 {
			lift := n.Normal().Scale(scale * .05)
			a, b, c = a.Add(lift), b.Add(lift), c.Add(lift)
		}
		l.line(a, b)
		l.line(b, c)
		l.line(c, a)
	}
}
