// Copyright (c) 2015-present Brent Farris. MIT License.

package mesh_terrain_workspace

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

const inspectorChecker = "mesh-terrain-inspector-checker"

var inspectorMaterials = []string{"original", "flatShaded", "grey", "transparent", "tangentNormal", "vertexColor", "groupColor", "checkerboard", "override"}
var inspectorIndices = []string{"none", "vertex", "triangle", "group", "edge"}

type inspectorOptions struct {
	Wireframe      bool         `json:"wireframe"`
	BoundaryEdges  bool         `json:"boundaryEdges"`
	BowtieVertices bool         `json:"bowtieVertices"`
	PolygonBorders bool         `json:"polygonBorders"`
	UVSeams        bool         `json:"uvSeams"`
	UVSet          string       `json:"uvSet"`
	UVBowties      bool         `json:"uvBowties"`
	MissingUVs     bool         `json:"missingUVs"`
	NormalSeams    bool         `json:"normalSeams"`
	TangentSeams   bool         `json:"tangentSeams"`
	NormalVectors  bool         `json:"normalVectors"`
	TangentVectors bool         `json:"tangentVectors"`
	DrawHidden     bool         `json:"drawHidden"`
	NormalLength   matrix.Float `json:"normalLength"`
	TangentLength  matrix.Float `json:"tangentLength"`
	Indices        string       `json:"indices"`
	Material       string       `json:"material"`
	FlatShading    bool         `json:"flatShading"`
	CheckerDensity matrix.Float `json:"checkerDensity"`
	Opacity        matrix.Float `json:"opacity"`
	Tint           matrix.Vec3  `json:"tint"`
	TwoSided       bool         `json:"twoSided"`
	Override       string       `json:"override"`
}

func defaultDiagnostics() inspectorOptions {
	return inspectorOptions{Wireframe: true, BoundaryEdges: true, BowtieVertices: true, DrawHidden: true, NormalLength: .05, TangentLength: .05, Indices: "none", Material: "original", CheckerDensity: 50, Opacity: .65, Tint: matrix.Vec3{.0606, .309, .842}, TwoSided: true}
}
func (o inspectorOptions) patch(raw any) (inspectorOptions, error) {
	if err := decodeViewOptions(raw, &o); err != nil {
		return o, err
	}
	if m, ok := raw.(map[string]any); ok && m["tint"] != nil {
		if err := viewNumbers("tint", m["tint"], &o.Tint[0], &o.Tint[1], &o.Tint[2]); err != nil {
			return o, err
		}
	}
	if !slices.Contains(inspectorMaterials, o.Material) || !slices.Contains(inspectorIndices, o.Indices) {
		return o, errors.New("unknown Mesh Inspector material or index display")
	}
	if o.Material == "override" && strings.TrimSpace(o.Override) == "" {
		return o, errors.New("provide an override material ID first")
	}
	if o.NormalLength < 0 || o.NormalLength > 1e6 || o.TangentLength < 0 || o.TangentLength > 1e6 || o.CheckerDensity <= 0 || o.CheckerDensity > 1e6 || o.Opacity < 0 || o.Opacity > 1 {
		return o, errors.New("check lengths, positive checker density and opacity in [0, 1]")
	}
	for _, c := range o.Tint {
		if c < 0 || c > 1 {
			return o, errors.New("tint components must be in [0, 1]")
		}
	}
	return o, nil
}

func (o inspectorOptions) surface(m *mt.Mesh, verts []rendering.Vertex, indices []uint32, material string) ([]rendering.Vertex, []uint32, string) {
	switch o.Material {
	case "override":
		material = o.Override
	case "grey":
		verts, indices = previewGeometry(m, grey, "")
		material = assets.MaterialDefinitionUnlit
	case "groupColor":
		verts, indices = previewGeometry(m, sections, "")
		material = assets.MaterialDefinitionUnlit
	case "vertexColor":
		verts, indices = previewGeometry(m, paint, "")
		material = assets.MaterialDefinitionUnlit
	case "flatShaded":
		material = assets.MaterialDefinitionPBROpaque
	case "transparent":
		material = assets.MaterialDefinitionUnlitTransparent
		for i := range verts {
			verts[i].Color = matrix.Color{float32(o.Tint[0]), float32(o.Tint[1]), float32(o.Tint[2]), float32(o.Opacity)}
		}
		if o.TwoSided {
			indices = slices.Clone(indices)
			n := len(indices)
			for k := 0; k < n; k += 3 {
				indices = append(indices, indices[k+2], indices[k+1], indices[k])
			}
		}
	case "checkerboard":
		material = inspectorChecker
		for i := range verts {
			verts[i].Color = matrix.ColorWhite()
			verts[i].UV0 = verts[i].UV0.Scale(o.CheckerDensity * .5)
		}
	case "tangentNormal":
		// Encode the face normal relative to each corner's tangent frame.
		verts, indices = flatPaintPreview(verts, indices)
		for k, id := range m.Indices {
			n := verts[k].Normal
			base, t := m.Normals[id], verts[k].Tangent.AsVec3()
			b := base.Cross(t).Scale(verts[k].Tangent[3])
			verts[k].Color = matrix.Color{float32(.5 + .5*n.Dot(t)), float32(.5 + .5*n.Dot(b)), float32(.5 + .5*n.Dot(base)), 1}
		}
		material = assets.MaterialDefinitionUnlit
	}
	if o.FlatShading || o.Material == "flatShaded" {
		verts, indices = flatPaintPreview(verts, indices)
	}
	return verts, indices, material
}

// Named UV snapshots are pairs of vertex weights. Reject orphan channels
// and mismatched lengths, which can occur while previewing earlier layers.
func inspectorUVPair(m *mt.Mesh, name string) (u, v []matrix.Float, ok bool) {
	if name == "" {
		return nil, nil, false
	}
	u, haveU := m.Weights["UV."+name+".U"]
	v, haveV := m.Weights["UV."+name+".V"]
	return u, v, haveU && haveV && len(u) == len(m.Positions) && len(v) == len(m.Positions)
}

func inspectorUVSets(m *mt.Mesh) []string {
	names := []string{}
	for k := range m.Weights {
		name, ok := strings.CutPrefix(k, "UV.")
		if !ok {
			continue
		}
		name, ok = strings.CutSuffix(name, ".U")
		if !ok {
			continue
		}
		if _, _, ok := inspectorUVPair(m, name); ok {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// Copy only the UV stream. The shader, tangents and overlay scanner read
// the same preview while the document and its immutable snapshots stay put.
func (o inspectorOptions) uvPreview(m mt.Mesh) mt.Mesh {
	u, v, ok := inspectorUVPair(&m, o.UVSet)
	if !ok {
		return m
	}
	m.UVs = make([]matrix.Vec2, len(u))
	for i := range u {
		m.UVs[i] = matrix.Vec2{u[i], v[i]}
	}
	return m
}

func (o inspectorOptions) checkUVSet(m *mt.Mesh) error {
	if o.UVSet != "" {
		if _, _, ok := inspectorUVPair(m, o.UVSet); !ok {
			return fmt.Errorf("UV set %q needs both U and V for every vertex", o.UVSet)
		}
	}
	return nil
}

func (v *terrainViewport) syncDiagnostics() {
	m := &v.w.previewSession().Mesh
	if v.diagnostics.checkUVSet(m) != nil {
		v.diagnostics.UVSet = ""
		v.overlayRevision++
	}
	if v.w.op.Tool != "inspect" {
		return
	}
	w, o := v.w, v.diagnostics
	sets := inspectorUVSets(m)
	uv := w.el("diaguvSet").UI.ToSelect()
	uv.ClearOptions()
	uv.AddOption(v.w.messages().Label("editor.terrain.activeUV0", "Active UV0"), "")
	for _, name := range sets {
		uv.AddOption(name, name)
	}
	uv.PickOptionWithoutEvent(slices.Index(sets, o.UVSet) + 1)
	w.showSurfaceSelection()
	w.viewSelect("diagmaterial", inspectorMaterials, o.Material)
	w.viewSelect("diagindices", inspectorIndices, o.Indices)
	for k, b := range map[string]bool{
		"wireframe": o.Wireframe, "boundaryEdges": o.BoundaryEdges, "bowtieVertices": o.BowtieVertices, "polygonBorders": o.PolygonBorders, "uvSeams": o.UVSeams, "uvBowties": o.UVBowties, "missingUVs": o.MissingUVs,
		"normalSeams": o.NormalSeams, "tangentSeams": o.TangentSeams, "normalVectors": o.NormalVectors, "tangentVectors": o.TangentVectors, "drawHidden": o.DrawHidden, "flatShading": o.FlatShading, "twoSided": o.TwoSided,
	} {
		w.el("diag" + k).UI.ToCheckbox().SetCheckedWithoutEvent(b)
	}
	for k, n := range map[string]matrix.Float{"normalLength": o.NormalLength, "tangentLength": o.TangentLength, "checkerDensity": o.CheckerDensity, "opacity": o.Opacity} {
		w.el("diag" + k).UI.ToInput().SetTextWithoutEvent(cameraText(n))
	}
	w.el("diagoverride").UI.ToInput().SetTextWithoutEvent(o.Override)
	w.el("diagtint").UI.ToInput().SetTextWithoutEvent(fmt.Sprintf("%g %g %g", o.Tint[0], o.Tint[1], o.Tint[2]))
	w.show("transparentSettings", o.Material == "transparent", "group")
}

func (v *terrainViewport) diagnosticControl(e *document.Element) {
	key := e.Attribute("data-action")
	var value any
	switch key {
	case "reset":
		v.diagnostics = defaultDiagnostics()
	case "material", "indices", "uvSet":
		value = e.UI.ToSelect().Value()
	case "override":
		value = e.UI.ToInput().Text()
	case "normalLength", "tangentLength", "opacity", "checkerDensity":
		n, err := strconv.ParseFloat(e.UI.ToInput().Text(), 32)
		if err != nil {
			v.w.status(v.w.messages().Label("editor.terrain.enterAValidNumber", "Enter a valid number."))
			v.syncDiagnostics()
			return
		}
		value = n
	case "tint":
		var c matrix.Vec3
		s := e.UI.ToInput().Text()
		if _, err := fmt.Sscan(s, &c[0], &c[1], &c[2]); err != nil || len(strings.Fields(s)) != 3 {
			v.w.status(v.w.messages().Label("editor.terrain.enterThreeRGBValues", "Enter three RGB values."))
			v.syncDiagnostics()
			return
		}
		value = c
	default:
		value = e.UI.ToCheckbox().IsChecked()
	}
	if value != nil {
		next, err := v.diagnostics.patch(map[string]any{key: value})
		if err == nil {
			err = next.checkUVSet(&v.w.previewSession().Mesh)
		}
		if err != nil {
			v.w.status(v.w.terrainDiagnostic(err))
			v.syncDiagnostics()
			return
		}
		v.diagnostics = next
	}
	if v.diagnostics.Material != "original" {
		v.mode = shaded
		v.w.label("display", terrainLabel(v.w.messages(), displayNames[v.mode]))
	}
	v.overlayRevision++
	v.refresh()
}
