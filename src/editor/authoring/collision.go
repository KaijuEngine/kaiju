package authoring

import (
	"errors"
	"fmt"

	sprite "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

// Scope the decoded model cache to one placement or fit. Reimporting the
// same asset later in a persistent session must read the new geometry.
type boundsFitter struct {
	doc  *Document
	sets map[string]kaiju_mesh.KaijuMeshSet
}

func newBoundsFitter(d *Document) boundsFitter {
	return boundsFitter{doc: d, sets: make(map[string]kaiju_mesh.KaijuMeshSet)}
}

// autoBounds uses the same local-space fit for detached model placement and
// existing Stage objects. Entity scale and rotation are applied at runtime.
func (f boundsFitter) autoBounds(e *entity) (args, error) {
	return f.fitBounds(e, e.Mesh == "", 0)
}

// A Stage sprite has a component rather than a mesh ID. Its first frame
// determines the quad at load time, including the pivot of an atlas region.
// Nine-slice uses the same outside corners. Flips affect only UVs.
func (d *Document) spriteQuad(fields args) ([]rendering.Vertex, []uint32, error) {
	var cfg sprite.SpriteEntityData
	if err := decodeViaJSON(fields, &cfg); err != nil {
		return nil, nil, err
	}
	w, h := cfg.Width, cfg.Height
	pivot := [2]float32{.5, .5}
	if cfg.TextureId != "" && (w <= 0 || h <= 0 || cfg.SpriteKey != "" || cfg.ClipName != "") {
		cc, err := d.resolveTexture(args{"id": string(cfg.TextureId)})
		if err != nil {
			return nil, nil, err
		}
		meta := cc.Config.Texture
		key := cfg.SpriteKey
		if clip, ok := meta.AnimationByName(cfg.ClipName); ok && len(clip.Frames) > 0 {
			key = clip.Frames[0].SpriteKey
		}
		var px, py int
		if rect, ok := meta.SpriteByKey(key); ok && rect.Width > 0 && rect.Height > 0 {
			px, py, pivot = rect.Width, rect.Height, rect.EffectivePivot()
		} else if w <= 0 || h <= 0 {
			px, py = d.textureDimensions(cc)
		}
		if w <= 0 {
			w = float32(px) / meta.EffectivePPU()
		}
		if h <= 0 {
			h = float32(py) / meta.EffectivePPU()
		}
		if w <= 0 || h <= 0 {
			return nil, nil, fmt.Errorf("cannot determine sprite size from %q", cc.Path)
		}
	}
	if w <= 0 || h <= 0 {
		return nil, nil, nil // Unassigned sprite without an authored size.
	}
	verts, indices := rendering.MeshSpriteQuadData(w, h, pivot, 0, 0, 1, 1, cfg.PlaneXZ, cfg.FlipX, cfg.FlipY)
	return verts, indices, nil
}

func (f boundsFitter) meshBounds(e *entity, descendants bool, world *matrix.Transform) (matrix.Vec3MinMax, error) {
	basis := matrix.Mat4Identity()
	if world != nil {
		basis = world.WorldMatrix()
	}
	bounds := matrix.NewVec3MinMax()
	found := false
	var include func(*entity, matrix.Mat4) error
	include = func(node *entity, local matrix.Mat4) error {
		add := func(verts []rendering.Vertex, indices []uint32) error {
			for _, index := range indices {
				p := local.TransformPoint(verts[index].Position)
				if p.IsNaN() || p.IsInf(0) {
					return fmt.Errorf("non-finite vertex on %q", node.Name)
				}
				bounds.Min = matrix.Vec3Min(bounds.Min, p)
				bounds.Max = matrix.Vec3Max(bounds.Max, p)
				found = true
			}
			return nil
		}
		if node.Mesh != "" {
			verts, indices, ok := rendering.BuiltInMeshData(node.Mesh)
			if !ok {
				mesh, err := f.doc.projectMeshCached(node.Mesh, f.sets)
				if err != nil {
					return fmt.Errorf("bounds for %q: %w", node.Name, err)
				}
				verts, indices = mesh.Verts, mesh.Indexes
			}
			if err := add(verts, indices); err != nil {
				return err
			}
		}
		// Sprite artwork contributes to Stage layout, not local collider fits.
		if world != nil {
			for _, b := range node.DataBinding {
				if componentNames[b.RegistraionKey] != "sprite" {
					continue
				}
				verts, indices, err := f.doc.spriteQuad(b.Fields)
				if err != nil {
					return fmt.Errorf("sprite bounds for %q: %w", node.Name, err)
				}
				if err := add(verts, indices); err != nil {
					return err
				}
			}
		}
		if descendants {
			for i := range node.Children {
				child := &node.Children[i]
				m := transform(child, nil).Matrix()
				m.MultiplyAssign(local)
				if world != nil {
					// Stage loads with SetPosition, a world-axis offset from the
					// parent. Only rotation and scale compose in local axes.
					m.SetTranslation(local.ExtractPosition().Add(child.Position))
				}
				if err := include(child, m); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := include(e, basis); err != nil {
		return bounds, err
	}
	if !found {
		if world != nil {
			return bounds, errors.New("no mesh geometry or sized sprites to measure")
		}
		return bounds, errors.New("no indexed mesh geometry to fit")
	}
	return bounds, nil
}

// StageBounds measures indexed mesh geometry and sprite quads.
// Transform vertices before fitting so a rotated object has tight world bounds.
func (d *Document) StageBounds(a args) (args, error) {
	id, _ := a["id"].(string)
	l, err := d.find(id)
	if err != nil {
		return nil, err
	}
	descendants := true
	for k, v := range a {
		switch k {
		case "id":
		case "descendants":
			var ok bool
			if descendants, ok = v.(bool); !ok {
				return nil, errors.New("descendants must be a boolean")
			}
		default:
			return nil, fmt.Errorf("unknown bounds option %q", k)
		}
	}
	b, err := newBoundsFitter(d).meshBounds(l.get(), descendants, l.transform())
	if err != nil {
		return nil, err
	}
	size := b.Max.Subtract(b.Min)
	if size.IsInf(0) {
		return nil, errors.New("non-finite bounds size")
	}
	return args{"id": l.id(), "min": b.Min, "max": b.Max, "size": size, "center": b.Min.Add(size.Scale(.5))}, nil
}

func (f boundsFitter) fitBounds(e *entity, descendants bool, padding matrix.Float) (args, error) {
	bounds, err := f.meshBounds(e, descendants, nil)
	if err != nil {
		return nil, err
	}
	center := bounds.Min.Scale(.5).Add(bounds.Max.Scale(.5))
	size := bounds.Max.Subtract(bounds.Min).Add(matrix.NewVec3XYZ(padding * 2))
	if size.IsInf(0) || size[0] <= 0 || size[2] <= 0 || size[1] <= 0 {
		return nil, errors.New("bounds must have finite positive dimensions (use padding for a flat mesh)")
	}
	return args{"rigidbody": args{"Shape": 0, "Extent": size.Scale(.5), "BoxOffset": center}}, nil
}

// GenerateCollision previews or applies a box collider as one
// normal Stage edit. Re-fitting preserves unrelated material and body fields.
func (d *Document) GenerateCollision(a args, apply bool) (args, error) {
	id, _ := a["id"].(string)
	l, err := d.find(id)
	if err != nil {
		return nil, err
	}
	e := l.get()
	descendants := e.Mesh == ""
	var replace bool
	var padding matrix.Float
	for key, v := range a {
		switch key {
		case "id":
		case "type":
			if v != "box" {
				return nil, errors.New("type must be box")
			}
		case "padding":
			padding, err = number(v)
			if err != nil || padding < 0 {
				return nil, errors.New("padding must be finite and nonnegative")
			}
		case "descendants", "replace":
			b, ok := v.(bool)
			if !ok {
				return nil, fmt.Errorf("%s must be a boolean", key)
			}
			if key == "descendants" {
				descendants = b
			} else {
				replace = b
			}
		default:
			return nil, fmt.Errorf("unknown collision option %q", key)
		}
	}
	components, err := newBoundsFitter(d).fitBounds(e, descendants, padding)
	if err != nil {
		return nil, err
	}
	existing := []string{}
	for _, b := range e.DataBinding {
		name := componentNames[b.RegistraionKey]
		if components[name] != nil {
			existing = append(existing, name)
		}
	}
	if apply {
		if len(existing) > 0 && !replace {
			return nil, fmt.Errorf("%q already has %v, review stage.plan_collision and use replace=true to refit", e.Name, existing)
		}
		if _, err := d.Call("stage.set", args{"id": e.Id, "components": components}); err != nil {
			return nil, err
		}
	}
	return args{"id": e.Id, "components": components, "existing": existing, "locked": e.Locked}, nil
}
