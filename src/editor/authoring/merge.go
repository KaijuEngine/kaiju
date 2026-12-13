package authoring

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"

	"kaijuengine.com/engine"
)

// Compare each entity once by stable ID. Represent a move as a change to the
// child's parent, independent of unrelated edits to either parent's subtree.
type record struct {
	data   entity
	parent string
}
type snapshot struct {
	order []string
	rows  map[string]record
}

func flatten(d *Document) snapshot {
	s := snapshot{rows: map[string]record{}}
	visit(&d.Stage.Entities, nil, func(l *location) bool {
		e := *l.get()
		e.Children = nil
		e.RawDataBinding = nil
		s.order = append(s.order, e.Id)
		s.rows[e.Id] = record{data: e, parent: l.parent.id()}
		return true
	})
	return s
}

// Changes reports IDs in hierarchy order, excluding unchanged ancestors.
func Changes(base, proposed *Document) map[string][]string {
	return diff(flatten(base), flatten(proposed))
}

func diff(base, proposal snapshot) map[string][]string {
	changes := map[string][]string{"added": {}, "modified": {}, "removed": {}}
	for _, id := range proposal.order {
		if old, ok := base.rows[id]; !ok {
			changes["added"] = append(changes["added"], id)
		} else if !reflect.DeepEqual(old, proposal.rows[id]) {
			changes["modified"] = append(changes["modified"], id)
		}
	}
	for _, id := range base.order {
		if _, ok := proposal.rows[id]; !ok {
			changes["removed"] = append(changes["removed"], id)
		}
	}
	return changes
}

// Merge overlays the requested changes onto current without mutating any of
// the input documents. A nil selection accepts all changes. Dependencies are
// never silently added or removed to satisfy a partial selection.
func Merge(base, proposed, current *Document, onlyIDs []string) (*Document, error) {
	if base == nil || proposed == nil || current == nil {
		return nil, errors.New("missing variation or stage")
	}
	if base.Stage.Id != proposed.Stage.Id || base.Stage.Id != current.Stage.Id || base.Files != current.Files {
		return nil, errors.New("variation belongs to another project or stage")
	}
	b, p, c := flatten(base), flatten(proposed), flatten(current)
	for _, s := range []snapshot{b, p, c} {
		if _, blank := s.rows[""]; blank || len(s.rows) != len(s.order) {
			return nil, errors.New("invalid or duplicate entity IDs")
		}
	}
	all := diff(b, p)
	changed := slices.Concat(all["added"], all["modified"], all["removed"])
	if onlyIDs != nil {
		allowed := map[string]bool{}
		for _, id := range changed {
			allowed[id] = true
		}
		for _, id := range onlyIDs {
			if !allowed[id] {
				return nil, fmt.Errorf("no proposed change for %q", id)
			}
			allowed[id] = false
		}
		changed = onlyIDs
	}
	rows := maps.Clone(c.rows)
	for _, id := range changed {
		old, was := b.rows[id]
		want, keep := p.rows[id]
		now, exists := c.rows[id]
		switch {
		case exists == keep && reflect.DeepEqual(now, want):
			continue // another edit already produced this result
		case exists != was:
			return nil, fmt.Errorf("conflict: entity %q was created or deleted", id)
		case !keep:
			if !reflect.DeepEqual(now, old) {
				return nil, fmt.Errorf("conflict: %q changed before deletion", id)
			}
			delete(rows, id)
		case !was:
			rows[id] = want
		default:
			merged, err := mergeRecord(old, want, now)
			if err != nil {
				return nil, err
			}
			rows[id] = merged
		}
	}
	entities, err := assemble(rows, c, p)
	if err != nil {
		return nil, err
	}
	result := *current
	result.Stage.Entities = cloneEntities(entities)
	result.index = nil
	result.sample = nil
	return &result, nil
}

// Merge independent properties of the same object. A material, its texture
// slots and shader parameters must stay together as a single edit.
func mergeRecord(old, want, now record) (record, error) {
	conflict := func(field string) (record, error) {
		return record{}, fmt.Errorf("conflict on %q (%s)", old.data.Id, field)
	}
	if now.data.Locked && !old.data.Locked {
		return conflict("locked")
	}
	if want.parent != old.parent {
		if now.parent != old.parent && now.parent != want.parent {
			return conflict("parent")
		}
		now.parent = want.parent
	}
	appearance := func(e entity) []any { return []any{e.Material, e.Textures, e.ShaderData} }
	if !reflect.DeepEqual(appearance(old.data), appearance(want.data)) && !reflect.DeepEqual(appearance(old.data), appearance(now.data)) && !reflect.DeepEqual(appearance(want.data), appearance(now.data)) {
		return conflict("material")
	}
	src, edit, dest := reflect.ValueOf(old.data), reflect.ValueOf(want.data), reflect.ValueOf(&now.data).Elem()
	for i := 0; i < src.NumField(); i++ {
		before, value, current := src.Field(i).Interface(), edit.Field(i).Interface(), dest.Field(i).Interface()
		if reflect.DeepEqual(value, before) || reflect.DeepEqual(value, current) {
			continue
		}
		if !reflect.DeepEqual(before, current) {
			return conflict(src.Type().Field(i).Name)
		}
		dest.Field(i).Set(edit.Field(i))
	}
	return now, nil
}

func assemble(rows map[string]record, current, proposal snapshot) ([]entity, error) {
	children := map[string][]string{}
	seen := map[string]bool{}
	// Retain current sibling order. Append additions and moves in proposal order.
	for _, s := range []snapshot{current, proposal} {
		for _, id := range s.order {
			r, ok := rows[id]
			if !ok || seen[id] || s.rows[id].parent != r.parent {
				continue
			}
			if _, ok := rows[r.parent]; r.parent != "" && !ok {
				return nil, fmt.Errorf("missing parent %q required by %q", r.parent, id)
			}
			if err := checkLinks(r.data, rows); err != nil {
				return nil, err
			}
			children[r.parent] = append(children[r.parent], id)
			seen[id] = true
		}
	}
	count := 0
	var gather func(string) []entity
	gather = func(parent string) []entity {
		var entities []entity
		for _, id := range children[parent] {
			e := rows[id].data
			e.Children = gather(id)
			entities = append(entities, e)
			count++
		}
		return entities
	}
	entities := gather("")
	if count != len(rows) {
		return nil, errors.New("merge creates a hierarchy cycle")
	}
	return entities, nil
}

func checkLinks(e entity, rows map[string]record) error {
	for _, binding := range e.DataBinding {
		typ := reflect.TypeOf(componentTypes[componentNames[binding.RegistraionKey]])
		for name, value := range binding.Fields {
			var id string
			switch v := value.(type) {
			case engine.EntityId:
				id = string(v)
			case string:
				if typ == nil {
					continue
				}
				if field, ok := typ.FieldByName(name); ok && field.Type == reflect.TypeFor[engine.EntityId]() {
					id = v
				}
			}
			if _, ok := rows[id]; id != "" && !ok {
				return fmt.Errorf("missing entity %q referenced by %s.%s", id, e.Name, name)
			}
		}
	}
	return nil
}
