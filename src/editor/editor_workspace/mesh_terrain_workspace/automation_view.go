// Copyright (c) 2015-present Brent Farris. MIT License.

package mesh_terrain_workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

// Only the editor thread inspects the live camera, picker and tool preview.
// Return values are snapshots and never borrow slices from the document.
func (w *Workspace) terrainCamera() (*cameras.TurntableCamera, error) {
	v := w.PreviewRenderView()
	if !w.opened || w.session == nil || v == nil || !v.Enabled() || v.Target() == nil {
		return nil, errors.New("open the Terrain tab first")
	}
	w.view.applyPendingFrame()
	return v.Camera().(*cameras.TurntableCamera), nil
}

func (w *Workspace) terrainInteracting() bool {
	v := &w.view
	return w.session.Stroking() || v.drag != nil || v.knot != nil || v.gizmo != nil || w.plants.stroke != nil || v.camera.IsFlyCameraActive()
}

func (w *Workspace) TerrainView() (map[string]any, error) {
	c, err := w.terrainCamera()
	if err != nil {
		return nil, err
	}
	v, s := &w.view, w.previewSession()
	width, height := v.view.Target().Size()
	ready, dirty := w.AutomationPreviewStatus()
	channels := slices.AppendSeq(make([]string, 0, len(s.Mesh.Weights)), maps.Keys(s.Mesh.Weights))
	slices.Sort(channels)
	slot, asset := v.selectedRVT(s)
	visible, writers := v.plantCounts(s, asset)
	result := map[string]any{
		"id": s.Doc.ID, "revision": s.Revision, "trial": w.preview != nil, "dirty": dirty,
		"ready": ready, "busy": w.checkInteraction() != nil, "proposal": w.proposal != nil, "width": width, "height": height,
		"eye": c.Position(), "target": c.LookAt(), "zoom": c.Zoom(),
		"yaw": matrix.Rad2Deg(c.Yaw()), "pitch": matrix.Rad2Deg(c.Pitch()),
		"mode": displayNames[v.mode], "surfaceMode": displayNames[v.surfaceMode()], "modes": slices.Clone(displayNames[:]),
		"channel": v.weightChannel(), "channels": channels,
		"rvtTarget": slot, "rvtTargets": rvtOutputs(s),
		"foliageMainPass": visible, "rvtFoliageWriters": writers,
		"selection":   v.elementState(),
		"diagnostics": v.diagnostics, "diagnosticsActive": w.op.Tool == "inspect",
		"uvSets":             inspectorUVSets(&s.Mesh),
		"inspectorMaterials": slices.Clone(inspectorMaterials), "inspectorIndices": slices.Clone(inspectorIndices),
		"previewSimplify": v.cook.options.enabled, "previewEdgeLength": v.cook.options.edge, "previewMinVertices": v.cook.options.minimum,
		"vertices": len(s.Mesh.Positions), "triangles": len(s.Mesh.Indices) / 3,
	}
	if b, ok := v.picker.tree.Bounds(); ok {
		result["bounds"] = map[string]any{"min": b.Min, "max": b.Max}
	}
	result["previewTriangles"] = len(v.picker.indices) / 3
	result["previewVertices"] = len(v.picker.points)
	if r := v.region; r != nil {
		info := map[string]any{"active": v.activeRegion() != nil}
		if r.bounds != nil {
			info["min"], info["max"] = r.bounds.Min, r.bounds.Max
		}
		if r.section != nil {
			info["section"] = *r.section
		}
		result["region"] = info
	}
	if v.mode == clusters {
		stats := v.view.GeometryStats()
		result["sectionTimes"] = v.cook.stats
		result["clusters"], result["renderedTriangles"] = stats.Clusters, stats.Triangles
		result["residentPages"], result["totalPages"] = stats.ResidentPages, stats.TotalPages
		result["building"] = v.cook.pending != nil
	}
	if v.mode == rvtView {
		result["runtimeVirtualTexture"] = asset
		result["building"] = v.cook.pending != nil
		if !ready && v.cook.pending == nil {
			result["status"] = w.el("status").InnerLabel().Text()
		}
		if stats, ok := v.cook.rvt.stats(w.Host); ok {
			result["rvt"] = stats
		}
	}
	return result, nil
}

// Vectors from JSON, Lua and direct editor calls can have different numeric
// slice types. Decode exact dimensions and reject nulls, overflow and NaNs.
func viewNumbers(name string, raw any, dst ...*matrix.Float) error {
	if len(dst) == 1 {
		raw = []any{raw}
	}
	data, err := json.Marshal(raw)
	var values []*matrix.Float
	if err != nil || json.Unmarshal(data, &values) != nil || len(values) != len(dst) {
		return fmt.Errorf("%s requires %d finite numeric value(s)", name, len(dst))
	}
	for i, p := range values {
		if p == nil || matrix.Abs(*p) > 1e9 {
			return fmt.Errorf("%s requires numbers between -1e9 and 1e9", name)
		}
		*dst[i] = *p
	}
	return nil
}

func (w *Workspace) viewChannel(raw any) (string, error) {
	channel, ok := raw.(string)
	if !ok {
		return "", errors.New("channel must be a weight channel name")
	}
	if _, exists := w.previewSession().Mesh.Weights[channel]; channel != "" && !exists {
		return "", fmt.Errorf("unknown terrain weight channel %q", channel)
	}
	return channel, nil
}

// SetTerrainView changes only the preview, including when viewing a temporary
// tool trial. Validate the entire request before touching the editor camera.
func (w *Workspace) SetTerrainView(args map[string]any) (map[string]any, error) {
	if err := w.checkInteraction(); err != nil {
		return nil, err
	}
	return w.setTerrainView(args)
}

func (w *Workspace) setTerrainView(args map[string]any) (map[string]any, error) {
	c, err := w.terrainCamera()
	if err != nil {
		return nil, err
	}
	if w.terrainInteracting() {
		return nil, errors.New("finish the active terrain interaction before moving the preview")
	}
	v := &w.view
	mode, channel := v.mode, v.channel
	s := w.previewSession()
	_, rvtTarget := v.selectedRVT(s)
	elements, graph := v.elements, v.graph
	diagnostics := v.diagnostics
	options := v.cook.options
	region := v.region
	target, zoom := c.LookAt(), c.Zoom()
	yaw, pitch := matrix.Rad2Deg(c.Yaw()), matrix.Rad2Deg(c.Pitch())
	var eye matrix.Vec3
	var pan, orbit matrix.Vec2
	var frame bool
	for k, raw := range args {
		switch k {
		case "region":
			region, err = v.parseRegion(raw)
		case "previewSimplify", "previewEdgeLength", "previewMinVertices":
			err = options.set(k, raw)
		case "mode":
			name, _ := raw.(string)
			idx := slices.IndexFunc(displayNames[:], func(s string) bool { return strings.EqualFold(s, name) })
			if idx < 0 {
				return nil, fmt.Errorf("choose a terrain display mode from %s", strings.Join(displayNames[:], ", "))
			}
			mode = displayMode(idx)
		case "channel":
			channel, err = w.viewChannel(raw)
		case "rvtTarget":
			ids := rvtOutputs(s)
			data, e := json.Marshal(raw)
			var slot int
			if e != nil || json.Unmarshal(data, &slot) != nil || slot < 1 || slot > len(ids) || ids[slot-1] == "" {
				return nil, errors.New("rvtTarget must select a populated slot from terrain.view().rvtTargets")
			}
			rvtTarget = ids[slot-1]
		case "selection":
			elements, graph, err = v.elementOptions(raw)
		case "diagnostics":
			diagnostics, err = diagnostics.patch(raw)
			if err == nil {
				err = diagnostics.checkUVSet(&w.previewSession().Mesh)
			}
		case "frame":
			var ok bool
			if frame, ok = raw.(bool); !ok {
				return nil, errors.New("frame must be a boolean")
			}
		case "eye":
			err = viewNumbers(k, raw, &eye[0], &eye[1], &eye[2])
		case "target":
			err = viewNumbers(k, raw, &target[0], &target[1], &target[2])
		case "yaw":
			err = viewNumbers(k, raw, &yaw)
		case "pitch":
			err = viewNumbers(k, raw, &pitch)
		case "zoom":
			err = viewNumbers(k, raw, &zoom)
		case "orbit":
			err = viewNumbers(k, raw, &orbit[0], &orbit[1])
		case "pan":
			err = viewNumbers(k, raw, &pan[0], &pan[1])
		default:
			return nil, fmt.Errorf("unknown terrain view option %q", k)
		}
		if err != nil {
			return nil, err
		}
	}
	lookAt := args["eye"] != nil
	reorient := args["yaw"] != nil || args["pitch"] != nil || args["orbit"] != nil
	reposition := lookAt || args["target"] != nil || args["zoom"] != nil
	if frame && reposition {
		return nil, errors.New("frame sets target and zoom, omit eye, target and zoom")
	}
	bounds, ok := v.picker.tree.Bounds()
	if region != v.region {
		var extent matrix.Vec3MinMax
		if region != nil && v.regionAllowed() {
			extent, ok = region.extent, len(region.faces) > 0
		} else {
			m := &w.previewSession().Mesh
			extent, ok = regionExtent(m), len(m.Indices) > 0
		}
		bounds.Min, bounds.Max = extent.Min, extent.Max
	}
	if frame && !ok {
		return nil, errors.New("nothing to frame in the terrain preview")
	}
	if lookAt {
		if args["target"] == nil || reorient || args["zoom"] != nil || args["pan"] != nil {
			return nil, errors.New("supply eye and target together without yaw, pitch, zoom, orbit or pan")
		}
		zoom = eye.Distance(target)
	}
	if (args["zoom"] != nil || lookAt) && zoom <= matrix.Float(c.NearPlane()) {
		return nil, errors.New("camera distance must exceed the near plane")
	}
	if lookAt {
		c.SetPositionAndLookAt(eye, target)
	} else if frame || reposition || reorient || args["pan"] != nil {
		// SetYawPitchZoom also recomputes the target, so restore it last.
		c.SetYawPitchZoom(yaw+orbit[0], pitch+orbit[1], zoom)
		c.SetLookAt(target)
		if frame {
			frameTerrain(c, geometry.AABBFromMinMax(bounds.Min, bounds.Max))
		}
		if pan != (matrix.Vec2{}) {
			c.SetLookAt(c.LookAt().Add(c.Right().Scale(pan[0])).Add(c.Up().Scale(pan[1])))
		}
	}
	if frame || reposition || reorient || args["pan"] != nil {
		v.framePending = false
		if ok {
			box := geometry.AABBFromMinMax(bounds.Min, bounds.Max)
			c.SetFarPlane(max(c.FarPlane(), float32(c.Position().Distance(box.Center)+2*box.Extent.Length())))
		}
	}
	if region != v.region || args["mode"] != nil || args["channel"] != nil || rvtTarget != v.rvtTarget || options != v.cook.options || args["selection"] != nil || args["diagnostics"] != nil {
		v.region = region
		v.diagnostics = diagnostics
		v.elements, v.graph = elements, graph
		v.overlayRevision++
		w.setClusterOptions(options)
		v.mode, v.channel = mode, channel
		v.rvtDoc, v.rvtTarget = s.Doc.ID, rvtTarget
		if args["mode"] != nil && mode == shaded {
			// An explicit Shaded request overrides tool-specific displays
			// until the next manual tool or display choice.
			v.shadingTool = w.op.Tool
		}
		w.label("display", terrainLabel(w.messages(), displayNames[mode]))
		v.refresh()
	}
	v.syncCamera()
	v.drawDiagnostics(false)
	return w.TerrainView()
}

// PickTerrain uses the same front-face BVH and full resolution geometry as
// the sculpt brushes, even if the current display is showing VG clusters.
func (w *Workspace) PickTerrain(args map[string]any) (map[string]any, error) {
	c, err := w.terrainCamera()
	if err != nil {
		return nil, err
	}
	v, s := &w.view, w.previewSession()
	width, height := v.view.Target().Size()
	size := matrix.Vec2{matrix.Float(width), matrix.Float(height)}
	screen := size.Scale(.5)
	limit, channel := matrix.Float(c.FarPlane()), v.weightChannel()
	var ray geometry.Ray
	for k, raw := range args {
		switch k {
		case "screen":
			err = viewNumbers(k, raw, &screen[0], &screen[1])
		case "origin":
			err = viewNumbers(k, raw, &ray.Origin[0], &ray.Origin[1], &ray.Origin[2])
		case "direction":
			err = viewNumbers(k, raw, &ray.Direction[0], &ray.Direction[1], &ray.Direction[2])
		case "limit":
			err = viewNumbers(k, raw, &limit)
		case "channel":
			channel, err = w.viewChannel(raw)
		default:
			return nil, fmt.Errorf("unknown terrain pick option %q", k)
		}
		if err != nil {
			return nil, err
		}
	}
	if limit <= 0 {
		return nil, errors.New("pick limit must be positive")
	}
	if args["origin"] != nil || args["direction"] != nil {
		if args["screen"] != nil || args["origin"] == nil || ray.Direction.LengthSquared() < 1e-18 {
			return nil, errors.New("supply origin and a nonzero direction together without screen")
		}
		ray.Direction = ray.Direction.Normal()
	} else {
		if screen[0] < 0 || screen[0] >= size[0] || screen[1] < 0 || screen[1] >= size[1] {
			return nil, errors.New("screen coordinates must be inside the terrain preview")
		}
		screen[1] = size[1] - screen[1]
		ray = cameras.ViewportRay(c, screen, size)
	}
	hit, ok := v.picker.pick(ray, limit)
	result := map[string]any{
		"hit": ok, "origin": ray.Origin, "direction": ray.Direction,
		"revision": s.Revision, "trial": w.preview != nil,
	}
	if !ok {
		return result, nil
	}
	m := &s.Mesh
	part := 0
	if hit.face < len(m.Sections) {
		part = m.Sections[hit.face]
	}
	result["point"], result["normal"] = hit.point, hit.normal
	if v.graph != nil {
		result["elementMode"] = v.elements.Mode
		result["elementID"] = v.graph.hitID(m, v.elements.Mode, hit)
	}
	result["distance"], result["barycentric"] = ray.Origin.Distance(hit.point), hit.weights
	result["face"], result["hitFace"], result["section"] = hit.face, hit.face+1, part
	var uv matrix.Vec2
	var color matrix.Color
	var normal matrix.Vec3
	weights := make(map[string]matrix.Float, len(m.Weights))
	ids := m.Indices[hit.face*3:][:3]
	for i, b := range hit.weights {
		id := ids[i]
		t, paint := m.Positions[id].XZ(), matrix.ColorWhite()
		if len(m.UVs) != 0 {
			t = m.UVs[id]
		}
		if len(m.Colors) != 0 {
			paint = m.Colors[id]
		}
		uv = uv.Add(t.Scale(b))
		for j := range color {
			color[j] += paint[j] * float32(b)
		}
		if len(m.Normals) != 0 {
			normal = normal.Add(m.Normals[id].Scale(b))
		}
		for key, data := range m.Weights {
			weights[key] += b * data[id]
		}
	}
	if normal.LengthSquared() < 1e-12 {
		normal = hit.normal
	}
	result["indices"], result["vertexNormal"] = slices.Clone(ids), normal.Normal()
	result["uv"], result["color"], result["weights"] = uv, color, weights
	if name := v.diagnostics.UVSet; w.op.Tool == "inspect" && name != "" {
		if _, _, ok := inspectorUVPair(m, name); ok {
			result["activeUV"] = uv
			result["uvSet"] = name
			result["uv"] = matrix.Vec2{weights["UV."+name+".U"], weights["UV."+name+".V"]}
		}
	}
	if weight, ok := weights[channel]; ok {
		result["channel"], result["weight"] = channel, weight
	}
	return result, nil
}
