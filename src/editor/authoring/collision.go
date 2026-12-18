package authoring

import (
	"errors"
	"fmt"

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

func (f boundsFitter) meshBounds(e *entity, descendants bool, world *matrix.Transform) (matrix.Vec3MinMax, error) {
	basis := matrix.Mat4Identity()
	if world != nil {
		basis = world.WorldMatrix()
	}
	bounds := matrix.NewVec3MinMax()
	found := false
	var include func(*entity, matrix.Mat4) error
	include = func(node *entity, local matrix.Mat4) error {
		for _, b := range node.DataBinding {
			if componentNames[b.RegistraionKey] == "tileLayer" {
				_, s, err := f.doc.tileLayerAt(node.Id)
				if err != nil {
					return err
				}
				if lo, hi, ok := s.grid.Bounds(s.doc, s.cells); ok {
					for _, x := range []matrix.Float{lo[0], hi[0]} {
						for _, y := range []matrix.Float{lo[1], hi[1]} {
							p := local.TransformPoint(matrix.Vec3{x, y, 0})
							if p.IsNaN() || p.IsInf(0) {
								return fmt.Errorf("non-finite tile bounds on %q", node.Name)
							}
							bounds.Min = matrix.Vec3Min(bounds.Min, p)
							bounds.Max = matrix.Vec3Max(bounds.Max, p)
							found = true
						}
					}
				}
				continue
			}
			if componentNames[b.RegistraionKey] != "sprite" {
				continue
			}
			verts, _, err := f.doc.SpriteGeometry(b)
			if err != nil {
				return fmt.Errorf("bounds for %q: %w", node.Name, err)
			}
			for _, vertex := range verts {
				p := local.TransformPoint(vertex.Position)
				if p.IsNaN() || p.IsInf(0) {
					return fmt.Errorf("non-finite sprite vertex on %q", node.Name)
				}
				bounds.Min = matrix.Vec3Min(bounds.Min, p)
				bounds.Max = matrix.Vec3Max(bounds.Max, p)
				found = true
			}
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
			for _, index := range indices {
				p := local.TransformPoint(verts[index].Position)
				if p.IsNaN() || p.IsInf(0) {
					return fmt.Errorf("non-finite vertex on %q", node.Name)
				}
				bounds.Min = matrix.Vec3Min(bounds.Min, p)
				bounds.Max = matrix.Vec3Max(bounds.Max, p)
				found = true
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
		return bounds, errors.New("no indexed mesh geometry to fit")
	}
	return bounds, nil
}

// StageBounds measures the actual indexed geometry, including flat surfaces.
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
