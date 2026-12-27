// Copyright (c) 2015-present Brent Farris. MIT License.

package mesh_terrain_workspace

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/matrix"
)

var elementModes = []string{"object", "face", "vertex", "edge", "group", "corner", "border"}
var elementActions = []string{"replace", "all", "clear", "invert", "connected", "invertConnected", "expand", "contract", "add", "remove", "toggle"}
var elementEdits = []string{"transform", "delete", "disconnect", "clean", "offset", "extrude", "inset", "outset"}
var gizmoModes = []string{"off", "move", "rotate", "scale"}

// Live selection is transient. Only the resolved element edit goes into the
// document. One-based edge IDs follow the first directed use in face order.
type elementSelection struct {
	Mode   string       `json:"mode"`
	IDs    []int        `json:"ids"`
	Locked bool         `json:"locked"`
	Drag   string       `json:"drag"`
	Frame  string       `json:"frame"`
	Gizmo  string       `json:"gizmo"`
	Snap   matrix.Float `json:"snap"`
}

type elementGraph struct {
	vertices   map[int][]int
	faces      map[int][]int
	neighbours map[int][]int
	edges      [][2]int
	faceEdges  [][3]int
	groups     []int
	borders    map[int]int
}

func sectionID(m *mt.Mesh, i int) int {
	if len(m.Sections) > i {
		return m.Sections[i]
	}
	return 0
}

func newElementGraph(m *mt.Mesh, mode string) *elementGraph {
	g := &elementGraph{vertices: map[int][]int{}, faces: map[int][]int{}, neighbours: map[int][]int{}, borders: map[int]int{}}
	if mode == "object" {
		return g
	}
	link := func(a, b int) {
		if a != b && a > 0 && b > 0 {
			g.neighbours[a] = append(g.neighbours[a], b)
			g.neighbours[b] = append(g.neighbours[b], a)
		}
	}
	n := len(m.Indices) / 3
	g.faceEdges = make([][3]int, n)
	g.groups = make([]int, n)
	lookup := map[[2]int]int{}
	var users [][]int
	var incident = make([][]int, len(m.Positions)+1)
	if mode == "vertex" {
		for i := range m.Positions {
			g.vertices[i+1] = []int{i + 1}
		}
	}
	for f := range n {
		tri := m.Indices[3*f : 3*f+3]
		group := sectionID(m, f) + 1
		g.groups[f] = group
		switch mode {
		case "face":
			g.faces[f+1] = []int{f + 1}
		case "group":
			g.faces[group] = append(g.faces[group], f+1)
		}
		for k, v := range tri {
			a, b := int(v)+1, int(tri[(k+1)%3])+1
			key := [2]int{min(a, b), max(a, b)}
			id := lookup[key]
			if id == 0 {
				g.edges = append(g.edges, key)
				id = len(g.edges)
				lookup[key] = id
				users = append(users, nil)
				if mode == "vertex" {
					link(a, b)
				}
				if mode == "edge" {
					g.vertices[id] = []int{a, b}
					for _, p := range key {
						for _, e := range incident[p] {
							link(e, id)
						}
						incident[p] = append(incident[p], id)
					}
				}
			}
			g.faceEdges[f][k] = id
			users[id-1] = append(users[id-1], f)
		}
	}
	for k, fs := range users {
		a := fs[0]
		boundary := len(fs) != 2
		for _, b := range fs[1:] {
			if mode == "face" {
				link(a+1, b+1)
			}
			if mode == "group" {
				link(g.groups[a], g.groups[b])
			}
			if g.groups[a] != g.groups[b] {
				boundary = true
			}
		}
		if boundary && (mode == "corner" || mode == "border") {
			for _, v := range g.edges[k] {
				incident[v] = append(incident[v], k+1)
			}
		}
	}
	if mode != "corner" && mode != "border" {
		return g
	}
	// A section boundary continues through degree-two vertices unless its
	// direction changes sharply. Endpoints, junctions and bends are corners.
	corners := map[int]bool{}
	for v, list := range incident {
		if len(list) == 0 {
			continue
		}
		if len(list) == 2 {
			direction := func(e int) matrix.Vec3 {
				pair := g.edges[e-1]
				other := pair[0] + pair[1] - v
				return m.Positions[other-1].Subtract(m.Positions[v-1]).Normal()
			}
			if direction(list[0]).Dot(direction(list[1])) < -.7 {
				continue
			}
		}
		corners[v] = true
		if mode == "corner" {
			g.vertices[v] = []int{v}
		}
	}
	for id, pair := range g.edges {
		first := id + 1
		if g.borders[first] != 0 || !slices.Contains(incident[pair[0]], first) {
			continue
		}
		queue := []int{first}
		var ends []int
		vertices := map[int]bool{}
		for len(queue) > 0 {
			e := queue[0]
			queue = queue[1:]
			if g.borders[e] != 0 {
				continue
			}
			g.borders[e] = first
			for _, v := range g.edges[e-1] {
				vertices[v] = true
				if corners[v] {
					ends = append(ends, v)
				} else {
					queue = append(queue, incident[v]...)
				}
			}
		}
		if mode == "border" {
			g.vertices[first] = slices.Sorted(maps.Keys(vertices))
		}
		if mode == "corner" && len(ends) == 2 {
			link(ends[0], ends[1])
		}
	}
	if mode == "border" {
		for v := range corners {
			for j, x := range incident[v] {
				for _, y := range incident[v][:j] {
					link(g.borders[x], g.borders[y])
				}
			}
		}
	}
	return g
}

func (g *elementGraph) hitID(m *mt.Mesh, mode string, h terrainHit) int {
	if h.face < 0 || h.face >= len(g.faceEdges) {
		return 0
	}
	switch mode {
	case "face":
		return h.face + 1
	case "group":
		return g.groups[h.face]
	}
	best, id := matrix.Inf(1), 0
	for k, e := range g.faceEdges[h.face] {
		a := int(m.Indices[h.face*3+k]) + 1
		p := m.Positions[a-1]
		candidate := a
		switch mode {
		case "edge", "border":
			candidate = e
			if mode == "border" {
				candidate = g.borders[e]
			}
			b := int(m.Indices[h.face*3+(k+1)%3]) + 1
			d := m.Positions[b-1].Subtract(p)
			if d.LengthSquared() > 0 {
				p = p.Add(d.Scale(matrix.Clamp(h.point.Subtract(p).Dot(d)/d.LengthSquared(), 0, 1)))
			}
		}
		if dist := h.point.SquareDistance(p); dist < best && g.vertices[candidate] != nil {
			best, id = dist, candidate
		}
	}
	return id
}

func (g *elementGraph) resolve(s elementSelection) *mt.ElementEdit {
	if len(s.IDs) == 0 {
		return nil
	}
	vs, fs := map[int]bool{}, map[int]bool{}
	for _, id := range s.IDs {
		for _, v := range g.vertices[id] {
			vs[v] = true
		}
		for _, f := range g.faces[id] {
			fs[f] = true
		}
	}
	return &mt.ElementEdit{Vertices: slices.Sorted(maps.Keys(vs)), Faces: slices.Sorted(maps.Keys(fs)), Geometry: s.Frame == "geometry"}
}

func (g *elementGraph) change(prior, ids []int, action string) ([]int, error) {
	if !slices.Contains(elementActions, action) {
		return nil, fmt.Errorf("invalid selection action %q", action)
	}
	all := g.vertices
	if len(g.faces) > 0 {
		all = g.faces
	}
	set := map[int]bool{}
	for _, id := range prior {
		if _, ok := all[id]; ok {
			set[id] = true
		}
	}
	if action == "replace" {
		clear(set)
	}
	for _, id := range ids {
		if _, ok := all[id]; !ok {
			return nil, fmt.Errorf("no element with ID %d in this mode", id)
		}
		switch action {
		case "replace", "add":
			set[id] = true
		case "remove":
			delete(set, id)
		case "toggle":
			if set[id] {
				delete(set, id)
			} else {
				set[id] = true
			}
		default:
			return nil, fmt.Errorf("%s does not take element IDs", action)
		}
	}
	switch action {
	case "clear":
		clear(set)
	case "all", "invert":
		for id := range all {
			if action == "invert" && set[id] {
				delete(set, id)
			} else {
				set[id] = true
			}
		}
	case "contract":
		keep := maps.Clone(set)
		for id := range set {
			for _, n := range g.neighbours[id] {
				if !set[n] {
					delete(keep, id)
					break
				}
			}
		}
		set = keep
	case "connected", "expand", "invertConnected":
		result := maps.Clone(set)
		q := slices.Collect(maps.Keys(set))
		for len(q) > 0 {
			id := q[0]
			q = q[1:]
			for _, n := range g.neighbours[id] {
				if !result[n] {
					result[n] = true
					if action != "expand" {
						q = append(q, n)
					}
				}
			}
		}
		if action == "invertConnected" {
			for id := range set {
				delete(result, id)
			}
		}
		set = result
	}
	return slices.Sorted(maps.Keys(set)), nil
}

func decodeViewOptions(raw, dst any) error {
	data, err := json.Marshal(raw)
	if err != nil || len(data) == 0 || data[0] != '{' {
		return errors.New("expected an options table")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func (v *terrainViewport) elementOptions(raw any) (elementSelection, *elementGraph, error) {
	prev := v.elements
	req := struct {
		elementSelection
		Action string `json:"action"`
	}{elementSelection: prev}
	req.IDs = nil
	if err := decodeViewOptions(raw, &req); err != nil {
		return prev, nil, err
	}
	if !slices.Contains(elementModes, req.Mode) || !slices.Contains(gizmoModes, req.Gizmo) || req.Drag != "click" && req.Drag != "path" || req.Frame != "object" && req.Frame != "geometry" || req.Snap < 0 || req.Snap > 1e6 {
		return prev, nil, errors.New("invalid selection mode, gizmo, drag, frame or snap interval")
	}
	if req.Locked && req.IDs != nil {
		return prev, nil, errors.New("unlock selection before picking elements")
	}
	ids := req.IDs
	req.IDs = prev.IDs
	graph := v.graph
	if req.Mode != prev.Mode {
		req.IDs = nil
		graph = nil
	}
	if graph == nil && req.Mode != "object" {
		graph = newElementGraph(&v.w.previewSession().Mesh, req.Mode)
	}
	if req.Action != "" || ids != nil {
		if req.Locked && req.Action != "clear" {
			return prev, nil, errors.New("unlock selection before editing")
		}
		if graph == nil {
			return prev, nil, errors.New("choose a mesh selection mode first")
		}
		if req.Action == "" {
			req.Action = "replace"
		}
		var err error
		req.IDs, err = graph.change(req.IDs, ids, req.Action)
		if err != nil {
			return prev, nil, err
		}
	}
	return req.elementSelection, graph, nil
}

func (v *terrainViewport) syncGraph() {
	s := v.w.previewSession()
	if s == v.graphSession && s.Revision == v.graphRevision {
		return
	}
	if s != v.w.session && v.graphSession == v.w.session {
		// Trial geometry may reuse a face ID for a different triangle.
		// Keep the artist's selection on the accepted mesh until the trial ends.
		before := v.elements
		v.savedSelection, v.savedRevision = &before, v.graphRevision
		v.elements.IDs = nil
	} else if s == v.w.session {
		v.elements.IDs = nil
		if before := v.savedSelection; before != nil && s.Revision == v.savedRevision {
			v.elements.Mode, v.elements.IDs = before.Mode, before.IDs
		}
		v.savedSelection = nil
	}
	v.graphSession, v.graphRevision = s, s.Revision
	v.graph = nil
	if v.elements.Mode != "" && v.elements.Mode != "object" {
		v.graph = newElementGraph(&s.Mesh, v.elements.Mode)
		v.elements.IDs, _ = v.graph.change(v.elements.IDs, nil, "add")
	}
}

func (v *terrainViewport) elementState() map[string]any {
	s := v.elements
	out := map[string]any{"mode": s.Mode, "ids": slices.Clone(s.IDs), "locked": s.Locked, "drag": s.Drag, "frame": s.Frame, "snap": s.Snap, "gizmo": s.Gizmo,
		"modes": slices.Clone(elementModes), "actions": slices.Clone(elementActions), "gizmos": slices.Clone(gizmoModes), "edits": slices.Clone(elementEdits)}
	if v.graph != nil {
		out["count"] = len(v.graph.vertices) + len(v.graph.faces)
		if edit := v.graph.resolve(s); edit != nil {
			out["edit"] = edit
		}
	}
	return out
}
