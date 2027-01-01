package vfxdoc

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"maps"
	"reflect"
	"slices"
	"strings"

	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

// Locks protect the resolved layer, including changes inherited from a recipe.
// Unlocking must be a separate edit. History navigation can always restore a revision.
func checkLocked(before, after *vfx.Effect) error {
	for _, l := range before.Layers {
		if !l.Locked {
			continue
		}
		next, ok := after.Layer(l.Name)
		if ok {
			l.Locked = next.Locked
			if reflect.DeepEqual(l, *next) {
				continue
			}
		}
		return localization.Errorf("unlock layer %q before editing it", l.Name)
	}
	return nil
}

func CheckLocks(before, after []byte) error {
	a, err := vfx.Decode(before)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(a.Layers, func(l vfx.Layer) bool { return l.Locked }) {
		return nil
	}
	b, err := vfx.Decode(after)
	if err != nil {
		return err
	}
	return checkLocked(&a, &b)
}

// ShareRecipe promotes the current layer to a local template or publishes a
// new default from an existing instance. Sibling overrides keep precedence.
func (d *Document) ShareRecipe(index int, name string, update bool) error {
	if index < 0 || index >= len(d.source.Layers) {
		return localization.Errorf("select a layer first")
	}
	s := d.source
	l := s.Layers[index]
	if update {
		name = l.Recipe
		if _, ok := s.Recipes[name]; !ok {
			return localization.Errorf("select a layer linked to a local recipe")
		}
	} else if _, ok := s.Recipes[name]; ok {
		return localization.Errorf("recipe %q already exists", name)
	}
	if d.effect.Layers[index].Locked {
		return localization.Errorf("unlock layer %q first", l.Name)
	}
	def := d.effect.Layers[index]
	group := def.Group
	def.Group = ""
	raw, err := json.Marshal(def, json.OmitZeroStructFields(true))
	if err != nil {
		return err
	}
	var fields map[string]jsontext.Value
	if err = json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	delete(fields, "name")
	s.Recipes = maps.Clone(s.Recipes)
	if s.Recipes == nil {
		s.Recipes = make(map[string]jsontext.Value)
	}
	s.Recipes[name], err = json.Marshal(fields, json.Deterministic(true))
	if err != nil {
		return err
	}
	s.Layers = slices.Clone(s.Layers)
	instance := layer{Name: l.Name, Recipe: name}
	if group != "" {
		value, err := json.Marshal(group)
		if err != nil {
			return err
		}
		instance.Overrides = map[string]jsontext.Value{"group": value}
	}
	s.Layers[index] = instance
	return d.commit(s)
}

func (d *Document) DetachRecipe(index int) error {
	if index < 0 || index >= len(d.source.Layers) || d.source.Layers[index].Recipe == "" {
		return localization.Errorf("select a recipe instance")
	}
	if d.effect.Layers[index].Locked {
		return localization.Errorf("unlock the layer first")
	}
	raw, err := json.Marshal(d.effect.Layers[index], json.OmitZeroStructFields(true))
	if err != nil {
		return err
	}
	var standalone layer
	if err = json.Unmarshal(raw, &standalone); err != nil {
		return err
	}
	s := d.source
	s.Layers = slices.Clone(s.Layers)
	s.Layers[index] = standalone
	return d.commit(s)
}

// Compose copies a complete child or one layer and its transitive dependencies.
// Resolve recipes once so subsequent changes to an external file cannot silently
// modify this asset. Group names namespace markers, parameters and layer links.
func (d *Document) Compose(child *vfx.Effect, selected, group string) error {
	if child == nil || strings.TrimSpace(group) == "" {
		return localization.Errorf("choose a source and folder name")
	}
	names := map[string]bool{}
	var include func(string) error
	include = func(name string) error {
		if names[name] {
			return nil
		}
		l, ok := child.Layer(name)
		if !ok {
			return localization.Errorf("unknown layer %q", name)
		}
		names[name] = true
		for _, e := range l.Events {
			if e.Source != "" {
				if err := include(e.Source); err != nil {
					return err
				}
			}
		}
		switch kind, other, _ := strings.Cut(l.Attach, ":"); kind {
		case "layer", "particle", "end":
			return include(other)
		}
		return nil
	}
	if selected != "" {
		if err := include(selected); err != nil {
			return err
		}
	}
	prefix := group + "/"
	qualify := func(name string) string {
		if name == "" {
			return ""
		}
		return prefix + name
	}
	markers := map[string]matrix.Float{}
	params := map[string]bool{}
	mark := func(name string) string {
		if name != "" {
			markers[qualify(name)] = child.Markers[name]
		}
		return qualify(name)
	}
	var layers []vfx.Layer
	for _, original := range child.Layers {
		if selected != "" && !names[original.Name] {
			continue
		}
		l := original.Clone(qualify(original.Name))
		if _, exists := d.effect.Layer(l.Name); exists {
			return localization.Errorf("layer %q already exists, choose a different folder", l.Name)
		}
		l.Group = group
		if original.Group != "" {
			l.Group = qualify(original.Group)
		}
		l.Emission.At = mark(l.Emission.At)
		for i, b := range l.Emission.Bursts {
			l.Emission.Bursts[i].At = mark(b.At)
		}
		for i, e := range l.Events {
			l.Events[i].Source = qualify(e.Source)
		}
		for i, b := range l.Bindings {
			params[b.Parameter] = true
			l.Bindings[i].Parameter = qualify(b.Parameter)
		}
		switch kind, name, _ := strings.Cut(l.Attach, ":"); kind {
		case "layer", "particle", "end":
			l.Attach = kind + ":" + qualify(name)
		}
		layers = append(layers, l)
	}
	if selected == "" {
		for k := range child.Markers {
			mark(k)
		}
	}
	for k := range markers {
		if _, ok := d.effect.Markers[k]; ok {
			return localization.Errorf("marker %q already exists", k)
		}
	}
	return d.Edit(func(e *vfx.Effect) {
		maps.Copy(e.Markers, markers)
		for _, p := range child.Parameters {
			if selected == "" || params[p.Name] {
				p.Name = qualify(p.Name)
				e.Parameters = append(e.Parameters, p)
			}
		}
		e.Add(layers...)
	})
}
