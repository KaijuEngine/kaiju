package authoring

import (
	"errors"
	"fmt"
	"slices"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

func number(value any) (matrix.Float, error) {
	var n matrix.Float
	switch x := value.(type) {
	case int:
		n = matrix.Float(x)
	case int64:
		n = matrix.Float(x)
	case float64:
		n = matrix.Float(x)
	case float32:
		n = matrix.Float(x)
	default:
		return 0, errors.New("expected number")
	}
	if matrix.IsNaN(n) || matrix.IsInf(n, 0) {
		return 0, errors.New("expected finite number")
	}
	return n, nil
}

func vector(value any) (matrix.Vec3, error) {
	var result matrix.Vec3
	switch v := value.(type) {
	case matrix.Vec3:
		result = v
	case []any:
		if len(v) != 3 {
			return result, errors.New("expected vec3")
		}
		for i, item := range v {
			n, err := number(item)
			if err != nil {
				return result, err
			}
			result[i] = n
		}
	default:
		return result, errors.New("expected vec3")
	}
	if result.IsNaN() || result.IsInf(0) {
		return result, errors.New("expected finite vec3")
	}
	return result, nil
}

func (d *Document) edit(e *entity, parent *location, a args) error {
	for key, value := range a {
		switch key {
		case "id", "parent", "kind":
		case "position", "rotation", "scale", "worldPosition", "worldRotation", "worldScale":
			// Applied together below.
		case "name":
			s, ok := value.(string)
			if !ok || s == "" {
				return errors.New("non-empty name required")
			}
			e.Name = s
		case "locked":
			b, ok := value.(bool)
			if !ok {
				return errors.New("locked must be a boolean")
			}
			e.Locked = b
		case "material", "mesh":
			id, ok := value.(string)
			if !ok {
				return fmt.Errorf("%s must be an asset ID", key)
			}
			if key == "material" {
				if id != "" && id != assets.MaterialDefinitionBasic && id != assets.MaterialDefinitionPBROpaque {
					cc, err := d.asset(id, "Material")
					if err != nil {
						return err
					}
					id = cc.Id()
				}
				if id != e.Material {
					e.Textures = nil
					e.ShaderData = nil
				}
				e.Material = id
			} else {
				if primitive, ok := primitives[id]; ok {
					id = string(primitive)
				} else if id != "" {
					ref := kaiju_mesh.ParseMeshRef(id)
					cc, err := d.asset(ref.Asset, "Mesh")
					if err != nil {
						return err
					}
					id = kaiju_mesh.MeshRefString(cc.Id(), ref.Key)
				}
				e.Mesh = id
			}
		case "fields", "components", "shader", "textures":
			// Apply after mesh and material so argument order does not matter.
		default:
			return fmt.Errorf("unknown or read-only entity field %q", key)
		}
	}
	if err := d.editComponents(e, a); err != nil {
		return err
	}
	if err := d.editAppearance(e, a); err != nil {
		return err
	}
	for _, k := range []string{"position", "rotation", "scale", "worldPosition", "worldRotation", "worldScale"} {
		v, ok := a[k]
		if !ok {
			continue
		}
		vec, err := vector(v)
		if err != nil {
			return fmt.Errorf("%s: %w", k, err)
		}
		switch k {
		case "position":
			e.Position = vec
		case "rotation":
			e.Rotation = vec
		case "scale":
			e.Scale = vec
		case "worldPosition":
			t := transform(e, parent)
			t.SetWorldPosition(vec)
			e.Position = t.Position()
		case "worldRotation":
			t := transform(e, parent)
			t.SetWorldRotation(vec)
			e.Rotation = t.Rotation()
		case "worldScale":
			t := transform(e, parent)
			t.SetWorldScale(vec)
			e.Scale = t.Scale()
		}
	}
	return nil
}

func withinDepth(e *entity, depth int) bool {
	if depth > 128 {
		return false
	}
	for i := range e.Children {
		if !withinDepth(&e.Children[i], depth+1) {
			return false
		}
	}
	return true
}

// Validate the complete edit before touching either sibling slice. Reparenting
// preserves the serialized transform unless the caller supplies world values.
func (d *Document) put(e entity, old *location, a args) (any, error) {
	var parent *location
	if old != nil {
		if _, ok := a["kind"]; ok {
			return nil, errors.New("kind cannot be changed")
		}
		parent = old.parent
	}
	if value, ok := a["parent"]; ok {
		key, ok := value.(string)
		if !ok {
			return nil, errors.New("parent must be an entity ID")
		}
		parent = nil
		if key != "" {
			var err error
			parent, err = d.find(key)
			if err != nil {
				return nil, err
			}
			if parent.get().Locked {
				return nil, errors.New("parent is locked")
			}
			for p := parent; p != nil; p = p.parent {
				if p.id() == e.Id {
					return nil, errors.New("parent would create a cycle")
				}
			}
		}
	}
	// Lua's arena budget does not count Go entities copied by a subtree
	// duplicate. Bound document growth separately, including template children.
	if old == nil {
		if d.index == nil {
			d.index = make(map[string]entitySlot, len(d.Stage.Entities))
			d.indexTree(d.Stage.Entities, "", 0)
		}
		remaining := 100000 - len(d.index) - 1
		if remaining < 0 || !visit(&e.Children, nil, func(*location) bool { remaining--; return remaining >= 0 }) {
			return nil, errors.New("stage creation limit reached (100000 entities)")
		}
	}
	if old == nil || parent.id() != old.parent.id() {
		depth := 1
		for l := parent; l != nil; l = l.parent {
			depth++
		}
		if !withinDepth(&e, depth) {
			return nil, errors.New("stage hierarchy exceeds 128 levels")
		}
	}
	if err := d.edit(&e, parent, a); err != nil {
		return nil, err
	}
	if err := d.checkShapes(&e); err != nil {
		return nil, err
	}
	if err := d.checkGrid(&e, parent); err != nil {
		return nil, err
	}
	result := entityInfo(&e, parent)
	if old != nil {
		if parent.id() == old.parent.id() {
			*old.get() = e
			return result, nil
		}
		id := parent.id()
		*old.siblings = slices.Delete(*old.siblings, old.index, old.index+1)
		d.index = nil
		// Removing an earlier sibling may have moved the destination itself.
		if id != "" {
			parent, _ = d.find(id)
		}
	}
	list := &d.Stage.Entities
	if parent != nil {
		list = &parent.get().Children
	}
	*list = append(*list, e)
	if d.index != nil {
		i := len(*list) - 1
		d.indexTree((*list)[i:], parent.id(), i)
	}
	return result, nil
}
