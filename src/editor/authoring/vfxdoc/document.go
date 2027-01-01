// Package vfxdoc edits .vfx sources independently of the workspace and GPU.
package vfxdoc

import (
	"bytes"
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

// Keep the authored overrides alongside the expanded effect. Re-encoding the
// effect itself would flatten every recipe and lose source-only metadata.
type source struct {
	Schema     jsontext.Value            `json:"$schema,omitzero"`
	Version    int                       `json:"version"`
	Name       string                    `json:"name"`
	Seed       *uint64                   `json:"seed,omitzero"`
	Wind       *matrix.Vec3              `json:"wind,omitzero"`
	Markers    map[string]matrix.Float   `json:"markers,omitzero"`
	Parameters []vfx.Parameter           `json:"parameters,omitempty"`
	Recipes    map[string]jsontext.Value `json:"recipes,omitzero"`
	Layers     []layer                   `json:"layers"`
}

type layer struct {
	Name      string                    `json:"name"`
	Recipe    string                    `json:"recipe,omitempty"`
	Overrides map[string]jsontext.Value `json:",embed"`
}

type revision struct {
	source source
	effect vfx.Effect
	plan   *vfx.Plan
}

// Only keep source bytes in the history. Baked lookup tables, motion plans
// and expanded recipes are needed by the current preview alone.
const historyLimit = 64

type Document struct {
	revision
	history [][]byte
	pos     int
	saved   []byte
	check   func(*vfx.Plan) error
	moveErr error
}

func New(data []byte) (*Document, error) {
	data = bytes.Clone(data)
	r, err := decode(data)
	if err != nil {
		return nil, err
	}
	return &Document{revision: r, history: [][]byte{data}, saved: data}, nil
}

// NewDraft starts a source that has never been saved. Replacing it must
// trigger the same unsaved-work checks as a hand-edited document.
func NewDraft(data []byte) (*Document, error) {
	d, err := New(data)
	if err == nil {
		d.saved = nil
	}
	return d, err
}

func decode(data []byte) (revision, error) {
	var r revision
	var err error
	if r.effect, r.plan, err = vfx.DecodePlan(data); err != nil {
		return r, err
	}
	if err := json.Unmarshal(data, &r.source); err != nil {
		return r, err
	}
	if r.effect.Markers == nil {
		r.effect.Markers = make(map[string]matrix.Float)
	}
	return r, nil
}

// Effect and Data borrow the current revision. Callers must not mutate them.
func (d *Document) Effect() *vfx.Effect { return &d.effect }
func (d *Document) Data() []byte        { return d.history[d.pos] }
func (d *Document) Plan() *vfx.Plan     { return d.plan }
func (d *Document) Dirty() bool         { return !bytes.Equal(d.saved, d.Data()) }
func (d *Document) MarkSaved()          { d.saved = d.Data() }
func (d *Document) CanUndo() bool       { return d.pos > 0 }
func (d *Document) CanRedo() bool       { return d.pos+1 < len(d.history) }
func (d *Document) Undo() bool          { return d.restore(d.pos - 1) }
func (d *Document) Redo() bool          { return d.restore(d.pos + 1) }

// Err reports why the most recent Undo or Redo failed. At either end of
// history, a move returns false with a nil error.
func (d *Document) Err() error { return d.moveErr }

// SetCheck lets the editor bind the candidate plan before publishing an
// edit, undo or redo. Returning an error leaves the old revision in place.
func (d *Document) SetCheck(check func(*vfx.Plan) error) { d.check = check }

func (d *Document) prepare(data []byte) (revision, error) {
	r, err := decode(data)
	if err == nil && d.check != nil {
		err = d.check(r.plan)
	}
	return r, err
}

func (d *Document) restore(pos int) bool {
	d.moveErr = nil
	if pos < 0 || pos >= len(d.history) {
		return false
	}
	r, err := d.prepare(d.history[pos])
	if err != nil {
		d.moveErr = err
		return false
	}
	d.revision, d.pos = r, pos
	return true
}

func (d *Document) commit(s source) error {
	data, err := json.Marshal(s, json.Deterministic(true), jsontext.WithIndent("  "))
	if err != nil {
		return err
	}
	return d.commitBytes(append(data, '\n'))
}

// WithSource prepares a single undo step without changing the live document
// or calling its playback binder. The caller binds the returned plan before
// publishing it. Old revisions are immutable and can be shared.
func (d *Document) WithSource(data []byte) (*Document, error) {
	next := *d
	next.history = slices.Clone(d.history)
	next.check = nil
	if err := next.commitBytes(bytes.Clone(data)); err != nil {
		return nil, err
	}
	next.check = d.check
	return &next, nil
}

func (d *Document) commitBytes(data []byte) error {
	if bytes.Equal(data, d.Data()) {
		return nil
	}
	r, err := decode(data)
	if err == nil {
		err = checkLocked(&d.effect, &r.effect)
	}
	if err == nil && d.check != nil {
		err = d.check(r.plan)
	}
	if err != nil {
		return err
	}
	clear(d.history[d.pos+1:])
	d.history = append(d.history[:d.pos+1], data)
	if len(d.history) > historyLimit+1 {
		d.history = slices.Delete(d.history, 0, 1)
	}
	d.revision, d.pos = r, len(d.history)-1
	return nil
}

// Edit records one atomic undo step. Failed and unchanged edits leave both
// the playing plan and redo history untouched. Layers follow their names
// across moves. Rename a layer in place and use Duplicate to copy a recipe.
func (d *Document) Edit(change func(*vfx.Effect)) error {
	e := d.effect
	e.Markers = maps.Clone(e.Markers)
	e.Parameters = slices.Clone(e.Parameters)
	e.Layers = nil
	e.Add(d.effect.Layers...)
	change(&e)
	if reflect.DeepEqual(e, d.effect) {
		return nil
	}
	s := d.source
	s.Version, s.Name = e.Version, e.Name
	s.Parameters = e.Parameters
	if e.Seed != d.effect.Seed {
		s.Seed = &e.Seed
	}
	if e.Wind != d.effect.Wind {
		s.Wind = &e.Wind
	}
	if !maps.Equal(e.Markers, d.effect.Markers) {
		s.Markers = e.Markers
	}
	index := make(map[string]int, len(s.Layers))
	for i, l := range s.Layers {
		index[l.Name] = i
	}
	s.Layers = make([]layer, len(e.Layers))
	for i, next := range e.Layers {
		j, found := index[next.Name]
		if !found && len(e.Layers) == len(d.effect.Layers) {
			_, stillPresent := e.Layer(d.effect.Layers[i].Name)
			j, found = i, !stillPresent
		}
		var previous vfx.Layer
		l := layer{Name: next.Name}
		if found {
			previous = d.effect.Layers[j]
			old := d.source.Layers[j]
			if reflect.DeepEqual(previous, next) {
				s.Layers[i] = old
				continue
			}
			l.Recipe = old.Recipe
			l.Overrides = maps.Clone(old.Overrides)
			// Removing a local flipbook field would silently reveal the
			// recipe's original sheet, even if the instance had its own.
			if raw := s.Recipes[l.Recipe]; raw != nil && previous.Appearance.Flipbook != (vfx.Flipbook{}) && next.Appearance.Flipbook == (vfx.Flipbook{}) {
				var base vfx.Layer
				if err := json.Unmarshal(raw, &base); err != nil {
					return err
				}
				if base.Appearance.Flipbook != (vfx.Flipbook{}) {
					return localization.Errorf("layer %q: cannot clear a flipbook inherited from recipe %q", next.Name, l.Recipe)
				}
			}
		}
		if l.Overrides == nil {
			l.Overrides = make(map[string]jsontext.Value)
		}
		previous.Name = next.Name
		if err := patch(l.Overrides, previous, next); err != nil {
			return localization.Errorf("layer %q: %w", next.Name, err)
		}
		s.Layers[i] = l
	}
	return d.commit(s)
}

// RenameParameter changes explicit and inherited references in one undo
// step. Editing expanded layers alone would leave even unused recipes broken.
func (d *Document) RenameParameter(old, name string) error {
	if old == name {
		return nil
	}
	s := d.source
	i := slices.IndexFunc(s.Parameters, func(p vfx.Parameter) bool { return p.Name == old })
	if i < 0 {
		return localization.Errorf("unknown parameter %q", old)
	}
	s.Parameters = slices.Clone(s.Parameters)
	s.Parameters[i].Name = name
	rename := func(fields map[string]jsontext.Value) (bool, error) {
		raw, ok := fields["bindings"]
		if !ok {
			return false, nil
		}
		var bindings []vfx.Binding
		if err := json.Unmarshal(raw, &bindings); err != nil {
			return false, err
		}
		changed := false
		for i := range bindings {
			if bindings[i].Parameter == old {
				bindings[i].Parameter = name
				changed = true
			}
		}
		if changed {
			data, err := json.Marshal(bindings)
			if err != nil {
				return false, err
			}
			fields["bindings"] = data
		}
		return changed, nil
	}
	s.Layers = slices.Clone(s.Layers)
	for i := range s.Layers {
		fields := maps.Clone(s.Layers[i].Overrides)
		if _, err := rename(fields); err != nil {
			return err
		}
		s.Layers[i].Overrides = fields
	}
	s.Recipes = maps.Clone(s.Recipes)
	for id, raw := range s.Recipes {
		var fields map[string]jsontext.Value
		if err := json.Unmarshal(raw, &fields); err != nil {
			return err
		}
		if changed, err := rename(fields); err != nil {
			return err
		} else if changed {
			s.Recipes[id], err = json.Marshal(fields, json.Deterministic(true))
			if err != nil {
				return err
			}
		}
	}
	return d.commit(s)
}

// Patch precisely the edited fields, including explicit zero, false and []
// overrides. Emission, appearance, cinematic and collision merge by member. Every other field,
// including a flipbook layout or an array, replaces its entire value.
func patch(fields map[string]jsontext.Value, before, after any) error {
	a, b := reflect.ValueOf(before), reflect.ValueOf(after)
	for i := range b.NumField() {
		old, value := a.Field(i).Interface(), b.Field(i).Interface()
		if reflect.DeepEqual(old, value) {
			continue
		}
		key, _, _ := strings.Cut(b.Type().Field(i).Tag.Get("json"), ",")
		switch value.(type) {
		case vfx.Emission, vfx.Appearance, vfx.Cinematic, vfx.Collision:
			obj := make(map[string]jsontext.Value)
			if raw := fields[key]; raw != nil {
				if err := json.Unmarshal(raw, &obj); err != nil {
					return err
				}
			}
			if err := patch(obj, old, value); err != nil {
				return err
			}
			value = obj
		case vfx.Flipbook:
			if value == (vfx.Flipbook{}) {
				delete(fields, key)
				continue
			}
		}
		raw, err := json.Marshal(value, json.Deterministic(true))
		if err != nil {
			return err
		}
		fields[key] = raw
	}
	return nil
}

func (d *Document) Recipe(index int) string {
	if index < 0 || index >= len(d.source.Layers) {
		return ""
	}
	return d.source.Layers[index].Recipe
}

func (d *Document) Recipes() []string {
	names := vfx.Recipes()
	return append(names, slices.Sorted(maps.Keys(d.source.Recipes))...)
}

func (d *Document) AddRecipe(recipe, name string) error {
	s := d.source
	s.Layers = append(slices.Clone(s.Layers), layer{Name: name, Recipe: recipe})
	return d.commit(s)
}

// Duplicate inserts a copy with independent overrides after the original.
func (d *Document) Duplicate(index int, name string) error {
	s := d.source
	if index < 0 || index >= len(s.Layers) {
		return localization.Errorf("unknown layer index %d", index)
	}
	duplicate := s.Layers[index]
	duplicate.Name = name
	s.Layers = slices.Insert(slices.Clone(s.Layers), index+1, duplicate)
	return d.commit(s)
}
