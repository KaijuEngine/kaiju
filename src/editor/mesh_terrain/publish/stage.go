package publish

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/engine/stages"
	physics "kaijuengine.com/engine_entity_data/engine_entity_data_physics"
	"kaijuengine.com/matrix"
)

type entity = stages.EntityDescription

// The terrain root is the artist's placement. Its name, parent, transform,
// components and non-generated children survive every regeneration. The
// generated children keep IDs across mesh revisions and scatter mask edits.
func (s *surface) place(d *authoring.Document) (Result, error) {
	next := d.Clone()
	prefix := s.Root + "/"
	var root *entity
	count := 0
	var visit func([]entity, string) error
	visit = func(list []entity, parent string) error {
		for i := range list {
			e := &list[i]
			count++
			if e.Id == s.Root {
				if root != nil || e.Locked || e.Mesh != "" || e.TemplateId != "" {
					return fmt.Errorf("terrain root %q conflicts with an existing object or is locked", e.Name)
				}
				root = e
			}
			if strings.HasPrefix(e.Id, prefix) && (parent != s.Root || e.Locked) {
				return fmt.Errorf("terrain child %q is reparented or locked", e.Name)
			}
			if err := visit(e.Children, e.Id); err != nil {
				return err
			}
		}
		return nil
	}
	if err := visit(next.Stage.Entities, ""); err != nil {
		return s.Result, err
	}
	if root == nil {
		next.Stage.Entities = append(next.Stage.Entities, entity{Id: s.Root, Name: s.name, Scale: matrix.Vec3One()})
		root = &next.Stage.Entities[len(next.Stage.Entities)-1]
		count++
	}
	old := map[string]entity{}
	children := make([]entity, 0, len(root.Children))
	for _, e := range root.Children {
		if strings.HasPrefix(e.Id, prefix) {
			if _, duplicate := old[e.Id]; duplicate {
				return s.Result, fmt.Errorf("duplicated terrain child ID %q", e.Id)
			}
			old[e.Id] = e
			count--
		} else {
			children = append(children, e)
		}
	}
	if count+s.Sections+s.Foliage > 100_000 {
		return s.Result, errors.New("terrain exceeds Stage entity limit (100000)")
	}
	// Pivot changes shift local vertex coordinates in the GLB. Apply just
	// that delta to the section placement, preserving artist adjustments.
	colliders := map[string]any{}
	for i, id := range s.sectionIDs {
		key := fmt.Sprintf("%ssection/%d", prefix, id)
		e, found := old[key]
		if !found {
			e = entity{Id: key, Name: fmt.Sprintf("Section %d", id+1), Position: s.pivot, Scale: matrix.Vec3One()}
		} else if cc, err := d.Cache.Read(e.Mesh); err == nil && cc.Config.Mesh != nil && len(cc.Config.Mesh.Submeshes) > 0 {
			delta := s.pivot.Subtract(cc.Config.Mesh.Submeshes[0].Position)
			e.Position.AddAssign(matrix.QuaternionFromEuler(e.Rotation).MultiplyVec3(delta.Multiply(e.Scale)))
		}
		delete(old, key)
		if s.collision {
			colliders[key] = map[string]any{"Shape": int(physics.ShapeMesh), "BodyType": int(physics.BodyStatic), "AssetKey": s.Assets[i]}
		} else if generatedCollider(e) {
			colliders[key] = false
		}
		setSurface(&e, s.Assets[i], s.material)
		children = append(children, e)
	}
	// Inserting or deleting a different species must not transfer a child's
	// attached components or references to a different kind of plant.
	keys := make([]string, len(s.species))
	ordinals := make(map[string]int)
	for i, f := range s.species {
		hash := sha256.Sum256([]byte(f.Mesh))
		keys[i] = fmt.Sprintf("%sfoliage/%x/%d/", prefix, hash[:12], ordinals[f.Mesh])
		ordinals[f.Mesh]++
	}
	for _, p := range s.placements {
		f := s.species[p.Species]
		key := fmt.Sprintf("%s%x", keys[p.Species], p.Candidate)
		e, found := old[key]
		if !found {
			e = entity{Id: key, Name: f.Name}
		}
		delete(old, key)
		e.Position, e.Rotation, e.Scale = p.Position, p.Rotation, p.Scale
		setSurface(&e, f.Mesh, f.Material)
		children = append(children, e)
	}
	for _, e := range old {
		if len(e.Children) != 0 || len(e.DataBinding) > 0 && !(len(e.DataBinding) == 1 && generatedCollider(e)) {
			return s.Result, fmt.Errorf("cannot remove terrain child %q with attached children or components", e.Name)
		}
	}
	root.Children = children
	if len(old) > 0 {
		if err := checkRemoved(next.Stage.Entities, old); err != nil {
			return s.Result, err
		}
	}
	// Use the existing authoring schema for inspector defaults, typed mesh
	// references, field validation and preservation of tuned physics values.
	for id, change := range colliders {
		_, err := next.Call("stage.set", map[string]any{"id": id, "components": map[string]any{"rigidbody": change}})
		if err != nil {
			return s.Result, err
		}
	}
	*d = *next
	return s.Result, nil
}

func generatedCollider(e entity) bool {
	return slices.ContainsFunc(e.DataBinding, func(binding stages.EntityDataBinding) bool {
		return binding.RegistraionKey == physics.BindingKey() && fmt.Sprint(binding.Fields["AssetKey"]) == e.Mesh &&
			fmt.Sprint(binding.Fields["Shape"]) == fmt.Sprint(physics.ShapeMesh)
	})
}

func setSurface(e *entity, mesh, material string) {
	e.Mesh = mesh
	if e.Material != material {
		e.Material = material
		e.ShaderData = nil
		e.Textures = nil
	}
}

func checkRemoved(list []entity, removed map[string]entity) error {
	for _, e := range list {
		for _, b := range e.DataBinding {
			for _, value := range b.Fields {
				if target, ok := removed[fmt.Sprint(value)]; ok {
					return fmt.Errorf("terrain child %q is still referenced by %q", target.Name, e.Name)
				}
			}
		}
		if err := checkRemoved(e.Children, removed); err != nil {
			return err
		}
	}
	return nil
}
