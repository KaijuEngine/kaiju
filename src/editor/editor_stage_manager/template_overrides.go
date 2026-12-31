package editor_stage_manager

import (
	"encoding/json"
	"reflect"

	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/stages"
)

// Read the common ancestor before replacing it. The selected instance
// publishes its values. Siblings may have their own component field edits.
func (m *StageManager) overwriteTemplate(target *StageEntity, proj *project.Project) error {
	id := target.StageData.Description.TemplateId
	base, err := proj.ReadEntityTemplate(id)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(m.entityToTemplate(target))
	if err != nil {
		return err
	}
	if err = proj.CacheDatabase().WriteDocument(proj.FileSystem(), id, raw); err != nil {
		return err
	}
	return m.updateExistingTemplateInstances(target, m.host, proj, id, &base)
}

// Instance IDs are unique, so compare bindings in the new instance's ID
// space. Keep ordinary strings intact, even when they look like IDs.
func mergeTemplateOverrides(base, local, next *stages.EntityDescription, proj *project.Project) error {
	type node = stages.EntityDescription
	type match struct{ old, live, dst *node }
	// Child names and occurrence distinguish repeated siblings. The root
	// itself may have a different name in each instance.
	index := func(n *node) map[string][]*node {
		out := map[string][]*node{}
		for i := range n.Children {
			child := &n.Children[i]
			out[child.Name] = append(out[child.Name], child)
		}
		return out
	}
	matches := []match{{base, local, next}}
	oldIDs, liveIDs := map[engine.EntityId]engine.EntityId{}, map[engine.EntityId]engine.EntityId{}
	// A reference to a removed child must never point at a destroyed entity.
	var clearIDs func(*node, map[engine.EntityId]engine.EntityId)
	clearIDs = func(n *node, ids map[engine.EntityId]engine.EntityId) {
		if n.Id != "" {
			ids[engine.EntityId(n.Id)] = ""
		}
		for i := range n.Children {
			clearIDs(&n.Children[i], ids)
		}
	}
	clearIDs(base, oldIDs)
	clearIDs(local, liveIDs)
	for j := 0; j < len(matches); j++ {
		pair := matches[j]
		if pair.old.Id != "" {
			oldIDs[engine.EntityId(pair.old.Id)] = engine.EntityId(pair.dst.Id)
		}
		liveIDs[engine.EntityId(pair.live.Id)] = engine.EntityId(pair.dst.Id)
		old, live := index(pair.old), index(pair.live)
		for i := range pair.dst.Children {
			child := &pair.dst.Children[i]
			a, b := old[child.Name], live[child.Name]
			if len(a) == 0 || len(b) == 0 {
				continue
			}
			matches = append(matches, match{a[0], b[0], child})
			old[child.Name], live[child.Name] = a[1:], b[1:]
		}
	}
	// Take a detached copy, normalizing typed inspector values to the same
	// representation used by saved templates. Do not mutate the shared base.
	fields := func(n *node, ids map[engine.EntityId]engine.EntityId) ([]stages.EntityDataBinding, error) {
		var d node
		raw, err := json.Marshal(n.DataBinding)
		if err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &d.DataBinding); err != nil {
			return nil, err
		}
		stages.RewriteEntityIdReferences(&d, ids)
		rewriteProjectEntityIdReferences(&d, proj, ids)
		return d.DataBinding, nil
	}
	for _, pair := range matches {
		if len(pair.dst.DataBinding) == 0 {
			continue
		}
		old, err := fields(pair.old, oldIDs)
		if err != nil {
			return err
		}
		live, err := fields(pair.live, liveIDs)
		if err != nil {
			return err
		}
		// Components can repeat. Pair by registration key and occurrence,
		// never merge fields across a schema migration.
		group := func(rows []stages.EntityDataBinding) map[string][]stages.EntityDataBinding {
			byKey := map[string][]stages.EntityDataBinding{}
			for _, r := range rows {
				byKey[r.RegistraionKey] = append(byKey[r.RegistraionKey], r)
			}
			return byKey
		}
		prev, edited := group(old), group(live)
		for _, binding := range pair.dst.DataBinding {
			key := binding.RegistraionKey
			a, b := prev[key], edited[key]
			if len(a) == 0 || len(b) == 0 {
				continue
			}
			prev[key], edited[key] = a[1:], b[1:]
			if binding.Version != a[0].Version || binding.Version != b[0].Version {
				continue
			}
			mergeTemplateField(a[0].Fields, b[0].Fields, binding.Fields)
		}
	}
	return nil
}

// Only fields in all three versions can carry a local override. Parallel
// edits to different leaves compose. A local edit wins on a scalar conflict.
// Lists have no stable element identity. If their length changed, treat a
// locally edited list as a unit instead of attaching edits to shifted rows.
func mergeTemplateField(base, local, next any) any {
	if reflect.DeepEqual(base, local) {
		return next
	}
	switch dst := next.(type) {
	case map[string]any:
		a, aok := base.(map[string]any)
		b, bok := local.(map[string]any)
		if aok && bok {
			for k, v := range dst {
				x, xok := a[k]
				y, yok := b[k]
				if xok && yok {
					dst[k] = mergeTemplateField(x, y, v)
				}
			}
			return dst
		}
	case []any:
		a, aok := base.([]any)
		b, bok := local.([]any)
		if aok && bok && len(a) == len(b) && len(a) == len(dst) {
			for i := range dst {
				dst[i] = mergeTemplateField(a[i], b[i], dst[i])
			}
			return dst
		}
	}
	return local
}
