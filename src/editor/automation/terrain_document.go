package automation

import (
	"errors"
	"fmt"
	"strings"

	mt "kaijuengine.com/editor/mesh_terrain"
)

const terrainInspectHelp = "kaiju.terrain.inspect() returns the current draft's revision, evaluated counts, channel names, foliageCounts, ordered layers with parent, effectiveLocked, effectiveHidden, operations and embedded input sizes in sources. Supply path to inspect a saved source independently. Use terrain.inspect{detail='topology'}.detail for Mesh Inspector counts (sections, edges, boundaryEdges, nonManifoldEdges), min, max, size and pivot without pagination. Use terrain.inspect{detail='operation',layer=1,index=1}.detail for one operation, 'source' for its mesh or 'raster' for image samples. Use 'base' for legacy base geometry or 'surface' for the evaluated mesh. 'pins' and 'placements' take a 1-based species index. Layer defaults to active. Pages accept offset (0-based) and limit (default 128, max 1024). Mesh pages contain vertices and triangles with 1-based vertex references."

const terrainPatchHelp = "kaiju.terrain.patch{revision=d.revision,edits={{op='select',name='Sculpt'},{op='update',index=1,strength=2}}} edits the draft as one undo step. Select a layer by unique name or 1-based depth-first index. Add a layer with op='add',name='Hills'. Use layer to change name/opacity/mask/invertMask/blend/hidden/locked. Other actions include up/down/nest/unnest/group/ungroup/merge/duplicate/delete/lock/hide. Append with op='tool',tool='noise',label='Peaks',strength=1. Options include mesh or texture ID, image='Imports/map.r16' with r16Width and r16Height, PNG or JPEG. Use update to preserve omitted fields including nested brush controls, mesh and raster. Optional clear={'source','raster','points','brush','brush.planeOrigin','brush.sphereCenter','brush.slope'}. Use replace for an entire operation. update/replace/remove and operation (action up/down/duplicate/hide/delete) take index or targetLabel. Use foliage with a species table to append, or supply name or index to update. editFoliage takes a species selector and edit={action='single',center={1,0,2}}. Use edit={action='reset',candidates={pin.candidate}} to remove a stored pin or exclusion by ID, including on hidden species. Read pins with terrain.inspect{detail='pins',index=1}.detail.pins. removeFoliage takes a species selector. settings takes name, material and collision. For Material Studio use tool='attribute',channel='grass',brush={action='pack',channels='r'}."

func uniqueTerrainIndex(n int, get func(int) string, key, kind string) (int, error) {
	if strings.TrimSpace(key) == "" {
		return -1, fmt.Errorf("provide a nonempty %s", kind)
	}
	match := -1
	for i := range n {
		if get(i) != key {
			continue
		}
		if match >= 0 {
			return -1, fmt.Errorf("ambiguous %s %q, use index", kind, key)
		}
		match = i
	}
	if match < 0 {
		return -1, fmt.Errorf("unknown %s %q", kind, key)
	}
	return match, nil
}

func speciesIndex(species []mt.Foliage, name string) (int, error) {
	return uniqueTerrainIndex(len(species), func(i int) string { return species[i].Name }, name, "species name")
}

// encoding/json pads or truncates fixed arrays. Reject an incomplete vector
// before it can overwrite an artist's brush, spline or imported mesh.
func validateTerrainVectors(a Args) error {
	check := func(key string, v any, n int) error {
		values, ok := v.([]any)
		if !ok || len(values) != n {
			return fmt.Errorf("%s needs exactly %d coordinates", key, n)
		}
		for _, item := range values {
			if item == nil {
				return fmt.Errorf("%s needs numeric coordinates", key)
			}
		}
		return nil
	}
	for key, value := range a {
		switch strings.ToLower(key) {
		case "center", "normal", "size", "rotation", "scale", "delta", "pivot", "planeorigin", "spherecenter":
			if err := check(key, value, 3); err != nil {
				return err
			}
		case "color":
			if err := check(key, value, 4); err != nil {
				return err
			}
		case "points", "positions", "normals", "colors", "uvs":
			n := 3
			if strings.EqualFold(key, "colors") {
				n = 4
			}
			if strings.EqualFold(key, "uvs") {
				n = 2
			}
			rows, _ := value.([]any)
			for _, row := range rows {
				if err := check(key, row, n); err != nil {
					return err
				}
			}
		case "source", "brush":
			if nested, ok := value.(Args); ok {
				if err := validateTerrainVectors(nested); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// Resolve selectors anew for every edit. Earlier edits in the same patch
// may have reordered layers, operations or species.
func resolveTerrainIndex(s *mt.Session, op string, a Args) error {
	key := "name"
	switch op {
	case "select", "foliage", "editFoliage", "removeFoliage":
	case "update", "remove", "replace", "operation":
		key = "targetLabel"
	default:
		return nil
	}
	raw, provided := a[key]
	if !provided {
		return nil
	}
	if _, has := a["index"]; has {
		return fmt.Errorf("choose index or %s", key)
	}
	name, _ := raw.(string)
	var i int
	var err error
	switch op {
	case "select":
		layers := s.Layers()
		i, err = uniqueTerrainIndex(len(layers), func(i int) string { return layers[i].Name }, name, "layer name")
	case "foliage", "editFoliage", "removeFoliage":
		i, err = speciesIndex(s.Doc.Foliage, name)
	default:
		layer := s.Layer(s.Active)
		if layer == nil {
			return errors.New("select a layer first")
		}
		i, err = uniqueTerrainIndex(len(layer.Operations), func(i int) string { return layer.Operations[i].Label }, name, "operation label")
	}
	if err != nil {
		return err
	}
	delete(a, key)
	a["index"] = i + 1
	return nil
}

// Patch only the selected controls. Decoding directly into a shallow copy
// could overwrite shared points, brush anchors or immutable image buffers.
func updateTerrainOperation(d *Document, s *mt.Session, index int, a Args) error {
	if s.LayerLocked(s.Active) {
		return errors.New("select an unlocked layer")
	}
	layer := s.Layer(s.Active)
	if index < 0 || index >= len(layer.Operations) {
		return errors.New("select an operation")
	}
	if len(a) == 0 {
		return errors.New("provide operation fields to update")
	}
	original := layer.Operations[index]
	mesh, raster := original.Source, original.Raster
	original.Source, original.Raster = nil, nil
	var prior mt.Operation
	if err := materialDecode(original, &prior); err != nil {
		return err
	}
	if raw, ok := a["clear"]; ok {
		var keys []string
		if err := materialDecode(raw, &keys); err != nil || len(keys) == 0 {
			return errors.New("clear requires a list of fields")
		}
		delete(a, "clear")
		for _, key := range keys {
			switch key {
			case "source":
				mesh = nil
			case "raster":
				raster = nil
			case "points":
				prior.Points = nil
			case "brush":
				prior.Brush = mt.BrushOptions{}
			case "brush.planeOrigin":
				prior.Brush.PlaneOrigin = nil
			case "brush.sphereCenter":
				prior.Brush.SphereCenter = nil
			case "brush.slope":
				prior.Brush.Slope = nil
			default:
				return fmt.Errorf("unsupported clear field %q", key)
			}
		}
	}
	next, err := decodeTerrainTool(d, a, prior)
	if err != nil {
		return err
	}
	if next.Tool != original.Tool {
		return errors.New("use replace to change the tool")
	}
	if next.Source == nil {
		next.Source = mesh
	}
	if next.Raster == nil {
		next.Raster = raster
	}
	return s.OperationAction(index, "update", next)
}

func meshDescription(m *mt.Mesh) Args {
	return Args{"vertices": len(m.Positions), "triangles": len(m.Indices) / 3, "pivot": m.Pivot}
}

func terrainInput(index int, op mt.Operation) Args {
	a := Args{"index": index}
	if op.Source != nil {
		a["source"] = meshDescription(op.Source)
	}
	if r := op.Raster; r != nil {
		a["raster"] = Args{"width": r.Width, "height": r.Height, "samples": len(r.Values)}
	}
	return a
}

type terrainInspection struct {
	Path, Detail                string
	Layer, Index, Offset, Limit int
}

func (o terrainInspection) page(n int) (int, int) {
	start := min(o.Offset, n)
	return start, min(n, start+o.Limit)
}

func (t *terrainDraft) inspect(d *Document, a Args) (Args, error) {
	o := terrainInspection{Limit: 128}
	if err := materialDecode(a, &o); err != nil {
		return nil, err
	}
	s, err := t.read(d, o.Path)
	if err != nil {
		return nil, err
	}
	if o.Detail == "" {
		if err := materialOptions("terrain.inspect", a, "path"); err != nil {
			return nil, err
		}
		return terrainInspect(s), nil
	}
	if o.Detail == "topology" {
		if err := materialOptions("terrain.inspect", a, "path", "detail"); err != nil {
			return nil, err
		}
		out := terrainSummary(s)
		out["detail"] = mt.InspectMesh(&s.Mesh)
		return out, nil
	}
	if o.Offset < 0 || o.Limit < 1 || o.Limit > 1024 {
		return nil, errors.New("provide nonnegative offset and limit in 1..1024")
	}
	out := terrainSummary(s)
	page := Args{"offset": o.Offset, "limit": o.Limit}
	out["detail"] = page
	switch o.Detail {
	case "surface", "base":
		if o.Layer != 0 || o.Index != 0 {
			return nil, errors.New("surface and base take no layer or index")
		}
		m := &s.Mesh
		if o.Detail == "base" {
			m = &s.Doc.Base
		}
		o.meshPage(m, page)
	case "operation", "source", "raster":
		if _, given := a["layer"]; !given {
			o.Layer = s.Active + 1
		}
		l := s.Layer(o.Layer - 1)
		if l == nil || o.Index < 1 || o.Index > len(l.Operations) {
			return nil, errors.New("choose a valid 1-based layer and operation index")
		}
		op := l.Operations[o.Index-1]
		for key, value := range terrainInput(o.Index, op) {
			page[key] = value
		}
		page["layer"] = o.Layer
		switch o.Detail {
		case "operation":
			op.Source, op.Raster = nil, nil
			page["operation"] = op
		case "source":
			if op.Source == nil {
				return nil, errors.New("operation has no source mesh")
			}
			o.meshPage(op.Source, page)
		case "raster":
			if op.Raster == nil {
				return nil, errors.New("operation has no raster")
			}
			start, end := o.page(len(op.Raster.Values))
			page["values"] = op.Raster.Values[start:end]
			page["total"] = len(op.Raster.Values)
		}
	case "pins", "placements":
		if o.Layer != 0 || o.Index < 1 || o.Index > len(s.Doc.Foliage) {
			return nil, errors.New("choose a valid 1-based species index without a layer")
		}
		page["index"] = o.Index
		if o.Detail == "pins" {
			pins := s.Doc.Foliage[o.Index-1].Pins
			start, end := o.page(len(pins))
			list := make([]Args, 0, end-start)
			for _, pin := range pins[start:end] {
				corners := pin.Corners
				for i := range corners {
					corners[i]++
				}
				position, attached := pin.Anchor(&s.Mesh)
				entry := Args{"candidate": pin.Candidate, "hidden": pin.Hidden, "face": pin.Face + 1, "corners": corners, "weights": pin.Weights, "manual": pin.Manual(), "attached": attached}
				if attached {
					entry["position"] = position
				}
				list = append(list, entry)
			}
			page["pins"], page["total"] = list, len(pins)
		} else {
			list := []mt.Placement{}
			total := 0
			for _, p := range s.Placements {
				if p.Species != o.Index-1 {
					continue
				}
				if total >= o.Offset && len(list) < o.Limit {
					p.Species++
					list = append(list, p)
				}
				total++
			}
			page["placements"], page["total"] = list, total
		}
	default:
		return nil, fmt.Errorf("unknown terrain detail %q", o.Detail)
	}
	return out, nil
}

func (o terrainInspection) meshPage(m *mt.Mesh, page Args) {
	start, end := o.page(len(m.Positions))
	vertices := make([]Args, 0, end-start)
	for i := start; i < end; i++ {
		v := Args{"index": i + 1, "position": m.Positions[i]}
		if len(m.Normals) > 0 {
			v["normal"] = m.Normals[i]
		}
		if len(m.NormalGroups) > 0 {
			v["normalGroup"] = m.NormalGroups[i]
		}
		if len(m.Colors) > 0 {
			v["color"] = m.Colors[i]
		}
		if len(m.UVs) > 0 {
			v["uv"] = m.UVs[i]
		}
		weights := Args{}
		for name, values := range m.Weights {
			weights[name] = values[i]
		}
		v["weights"] = weights
		vertices = append(vertices, v)
	}
	start, end = o.page(len(m.Indices) / 3)
	faces := make([]Args, 0, end-start)
	for i := start; i < end; i++ {
		section := 0
		if len(m.Sections) > 0 {
			section = m.Sections[i]
		}
		f := m.Indices[3*i : 3*i+3]
		faces = append(faces, Args{"index": i + 1, "section": section, "corners": [3]uint32{f[0] + 1, f[1] + 1, f[2] + 1}})
	}
	page["mesh"] = meshDescription(m)
	page["vertices"], page["triangles"] = vertices, faces
}
