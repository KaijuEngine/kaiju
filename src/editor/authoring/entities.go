package authoring

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"uuid"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

type args = map[string]any
type entity = stages.EntityDescription

var primitives = map[string]rendering.PrimitiveMesh{
	"cube":     rendering.PrimitiveMeshTexturableCube,
	"sphere":   rendering.PrimitiveMeshSphere,
	"plane":    rendering.PrimitiveMeshPlane,
	"capsule":  rendering.PrimitiveMeshCapsule,
	"cylinder": rendering.PrimitiveMeshCylinder,
	"cone":     rendering.PrimitiveMeshCone,
	"arrow":    rendering.PrimitiveMeshArrow,
}

// StageKinds includes aliases added by package initializers (e.g. joints).
func StageKinds() []string {
	kinds := []string{"entity", "mesh", "template"}
	kinds = slices.AppendSeq(kinds, maps.Keys(primitives))
	kinds = slices.AppendSeq(kinds, maps.Keys(componentTypes))
	slices.Sort(kinds)
	return kinds
}

func newEntity(kind string) (entity, error) {
	e := entity{Id: uuid.NewV4().String(), Scale: matrix.Vec3One()}
	if kind == "" {
		kind = "entity"
	}
	if kind == "mesh" {
		e.Material = assets.MaterialDefinitionBasic
	} else if typ, ok := componentTypes[kind]; ok {
		binding, err := initialBinding(typ)
		if err != nil {
			return e, err
		}
		e.DataBinding = []stages.EntityDataBinding{binding}
	} else if kind != "entity" {
		primitive, ok := primitives[kind]
		if !ok {
			return e, fmt.Errorf("unknown entity kind %q", kind)
		}
		e.Mesh = string(primitive)
		e.Material = assets.MaterialDefinitionPBROpaque
	}
	e.Name = strings.ToUpper(kind[:1]) + kind[1:]
	return e, nil
}

func entityKind(e *entity) string {
	if e.Mesh != "" {
		for k, m := range primitives {
			if string(m) == e.Mesh {
				return k
			}
		}
		return "mesh"
	}
	for _, b := range e.DataBinding {
		if kind := componentNames[b.RegistraionKey]; kind != "" {
			return kind
		}
	}
	return "entity"
}

// A location is valid only until the next structural edit of the tree.
type location struct {
	siblings *[]entity
	index    int
	parent   *location
}

func (l *location) get() *entity { return &(*l.siblings)[l.index] }
func (l *location) id() string {
	if l == nil {
		return ""
	}
	return l.get().Id
}

func visit(list *[]entity, parent *location, fn func(*location) bool) bool {
	for i := range *list {
		l := location{list, i, parent}
		if !fn(&l) || !visit(&l.get().Children, &l, fn) {
			return false
		}
	}
	return true
}

// Store an index and parent ID instead of a pointer into a growable slice.
// Appending siblings may reallocate their backing storage, but these paths
// remain valid until an entity is removed or moved.
type entitySlot struct {
	parent string
	index  int
}

func (d *Document) indexTree(list []entity, parent string, offset int) {
	for i := range list {
		e := &list[i]
		d.index[e.Id] = entitySlot{parent, i + offset}
		d.indexTree(e.Children, e.Id, 0)
	}
}

func (d *Document) locate(slot entitySlot) *location {
	l := &location{siblings: &d.Stage.Entities, index: slot.index}
	if slot.parent != "" {
		l.parent = d.locate(d.index[slot.parent])
		l.siblings = &l.parent.get().Children
	}
	return l
}

func (d *Document) find(key string) (*location, error) {
	if key == "" {
		return nil, errors.New("entity id or name required")
	}
	if d.index == nil {
		d.index = make(map[string]entitySlot, len(d.Stage.Entities))
		d.indexTree(d.Stage.Entities, "", 0)
	}
	if slot, ok := d.index[key]; ok {
		return d.locate(slot), nil
	}
	var found *location
	var ambiguous bool
	visit(&d.Stage.Entities, nil, func(l *location) bool {
		e := l.get()

		if e.Name == key {
			ambiguous = found != nil
			found = l
		}
		return true
	})
	if ambiguous {
		return nil, fmt.Errorf("ambiguous entity %q, specify its ID", key)
	}
	if found == nil {
		return nil, fmt.Errorf("entity %q not found", key)
	}
	return found, nil
}

func (l *location) transform() *matrix.Transform {
	if l == nil {
		return nil
	}
	return transform(l.get(), l.parent)
}

func transform(e *entity, parent *location) *matrix.Transform {
	t := new(matrix.Transform)
	t.SetupRawTransform()
	t.SetParent(parent.transform())
	t.SetPosition(e.Position)
	t.SetRotation(e.Rotation)
	t.SetScale(e.Scale)
	return t
}

// Expose the same structured parameter table in stage.components and
// stage.get while keeping the serialized binding's JSON string intact.
func componentFields(name string, source args) args {
	fields := cloneValue(source).(args)
	if name == "effect" || name == "motion" {
		if raw, ok := fields["Parameters"].(string); ok {
			values := args{}
			if raw == "" || json.Unmarshal([]byte(raw), &values) == nil {
				fields["Parameters"] = values
			}
		}
	}
	return fields
}

func entityInfo(e *entity, parent *location) args {
	v := args{"id": e.Id, "parent": parent.id(), "kind": entityKind(e), "name": e.Name, "mesh": e.Mesh,
		"material": e.Material, "locked": e.Locked, "position": e.Position, "rotation": e.Rotation, "scale": e.Scale,
		"template": e.TemplateId, "textures": slices.Clone(e.Textures), "children": len(e.Children)}
	v["worldPosition"], v["worldRotation"], v["worldScale"] = e.Position, e.Rotation, e.Scale
	if parent != nil {
		t := transform(e, parent)
		v["worldPosition"], v["worldRotation"], v["worldScale"] = t.WorldPosition(), t.WorldRotation(), t.WorldScale()
	}
	components, shader := args{}, args{}
	for _, b := range e.DataBinding {
		if name := componentNames[b.RegistraionKey]; name != "" {
			components[name] = componentFields(name, b.Fields)
			if name == v["kind"] {
				v["fields"] = components[name]
			}
		} else {
			components[b.RegistraionKey] = cloneValue(b.Fields)
		}
	}
	for _, field := range e.ShaderData {
		// Dynamic snapshots also contain hidden and inactive values. Only
		// describeAppearance can select the controls for this shader build.
		if field.Index < 0 {
			continue
		}
		shader[field.Name] = cloneValue(field.Value)
	}
	v["components"], v["shader"] = components, shader
	return v
}

func matches(query, name string) bool {
	if query == "" {
		return true
	}
	query, name = strings.ToLower(query), strings.ToLower(name)
	if strings.ContainsAny(query, "*?[") {
		matched, _ := path.Match(query, name)
		return matched
	}
	return strings.Contains(name, query)
}

// Call only changes in-memory stage data. Saving and undo boundaries are
// controlled by the session, never by individual operations.
func (d *Document) Call(name string, a map[string]any) (any, error) {
	key, _ := a["id"].(string)
	if key == "" && (name == "stage.get" || name == "assets.get") {
		key, _ = a["name"].(string)
	}
	query, validQuery := a["query"].(string)
	kind, _ := a["kind"].(string)
	limit := 0
	if a["limit"] != nil {
		n, err := number(a["limit"])
		if err != nil || n <= 0 || matrix.Float(int(n)) != n {
			return nil, errors.New("limit must be a positive integer")
		}
		limit = int(n)
	}
	switch name {
	case "stage.components":
		if a["query"] != nil && !validQuery {
			return nil, errors.New("query must be a string")
		}
		if strings.ContainsAny(query, "*?[") {
			if _, err := path.Match(query, ""); err != nil {
				return nil, fmt.Errorf("invalid component query: %w", err)
			}
		}
		return d.componentSpecs(query, limit)
	case "stage.summary":
		count := 0
		kinds := map[string]int{}
		visit(&d.Stage.Entities, nil, func(l *location) bool { count++; kinds[entityKind(l.get())]++; return true })
		return args{"name": d.Name, "id": d.Stage.Id, "count": count, "kinds": kinds, "roots": len(d.Stage.Entities)}, nil
	case "stage.get":
		l, err := d.find(key)
		if err != nil {
			return nil, err
		}
		info := entityInfo(l.get(), l.parent)
		d.describeAppearance(l.get(), info)
		return info, nil
	case "stage.list":
		var center matrix.Vec3
		var radius matrix.Float
		if a["radius"] != nil || a["center"] != nil {
			var err error
			if center, err = vector(a["center"]); err != nil {
				return nil, fmt.Errorf("center: %w", err)
			}
			if radius, err = number(a["radius"]); err != nil || radius < 0 {
				return nil, errors.New("radius must be nonnegative")
			}
		}
		items := []args{}
		visit(&d.Stage.Entities, nil, func(l *location) bool {
			e := l.get()
			if (kind == "" || entityKind(e) == kind) && matches(query, e.Name) {
				v := entityInfo(e, l.parent)
				if a["radius"] == nil || v["worldPosition"].(matrix.Vec3).Distance(center) <= radius {
					items = append(items, v)
				}
			}
			return limit == 0 || len(items) < limit
		})
		return items, nil
	case "stage.create":
		if _, ok := a["id"]; ok {
			return nil, errors.New("entity IDs are generated by the editor")
		}
		if kind == "mesh" {
			if id, ok := a["mesh"].(string); !ok || id == "" {
				return nil, errors.New("mesh creation requires a mesh asset")
			}
		}
		if kind == "template" {
			id, _ := a["template"].(string)
			e, err := d.instantiate(id)
			if err != nil {
				return nil, err
			}
			a = maps.Clone(a)
			delete(a, "template")
			return d.put(e, nil, a)
		}
		e, err := newEntity(kind)
		if err != nil {
			return nil, err
		}
		return d.put(e, nil, a)
	case "stage.set", "stage.delete", "stage.duplicate":
		l, err := d.find(key)
		if err != nil {
			return nil, err
		}
		e := l.get()
		if e.Locked && !(name == "stage.set" && a["locked"] == false) {
			return nil, fmt.Errorf("entity %q is locked", e.Name)
		}
		switch name {
		case "stage.delete":
			removed := map[string]bool{e.Id: true}
			if !visit(&e.Children, l, func(child *location) bool {
				removed[child.id()] = true
				return !child.get().Locked
			}) {
				return nil, errors.New("cannot delete a locked descendant")
			}
			if err := d.detachSilhouettes(removed); err != nil {
				return nil, err
			}
			*l.siblings = slices.Delete(*l.siblings, l.index, l.index+1)
			d.index = nil
			return true, nil
		case "stage.duplicate":
			copy := cloneEntities([]entity{*e})[0]
			d.regenerateIDs(&copy)
			if _, ok := a["parent"]; !ok {
				a = maps.Clone(a)
				a["parent"] = l.parent.id()
			}
			return d.put(copy, nil, a)
		default:
			return d.put(*e, l, a)
		}
	case "assets.get":
		cc, err := d.asset(key, kind)
		if err != nil {
			return nil, err
		}
		return d.assetDetails(cc)
	case "assets.list":
		if d.Cache == nil {
			return nil, errors.New("project assets unavailable")
		}
		items := []args{}
		for _, cc := range d.Cache.List() {
			if (kind == "" || cc.MatchesType(kind)) && (matches(query, cc.Config.Name) || matches(query, cc.Path)) {
				items = append(items, assetInfo(cc))
				if len(items) == limit {
					break
				}
			}
		}
		return items, nil
	default:
		return nil, fmt.Errorf("unknown authoring operation %q", name)
	}
}
