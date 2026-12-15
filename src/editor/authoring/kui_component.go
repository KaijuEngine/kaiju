package authoring

import (
	"errors"
	"fmt"
	"maps"
	"path"

	"kaijuengine.com/engine/ui/kui"
)

// ValidateComponent checks a proposed nested save against one retained
// ancestor. Pass the open definitions from its direct child through the
// edited leaf, so newer definitions and their new dependencies win. Never
// publish the candidate or disturb the ancestor's dependency pins.
func (s *StudioDocument) ValidateComponent(d *Document, data map[string]any, children ...*StudioDocument) error {
	if len(children) == 0 {
		return errors.New("expected an open component")
	}
	files := maps.Clone(s.current.deps)
	parent := s
	for _, child := range children {
		if child == nil || child.ID() == "" || parent.current.deps[child.ID()].path != child.Path() {
			return errors.New("component is outside this screen")
		}
		if err := child.project(d); err != nil {
			return err
		}
		files[child.ID()] = studioSource{child.Path(), child.Source()}
		maps.Copy(files, child.current.deps)
		parent = child
	}
	resolve := func(id, kind string) (string, error) {
		file, ok := files[id]
		if !ok || id == s.ID() || path.Ext(file.path) != kind {
			return "", fmt.Errorf("invalid %s dependency %q", kind, id)
		}
		return file.source, nil
	}
	if err := kui.Validate(s.Source(), resolve); err != nil {
		return err
	}
	// Also check every expanded instance. The selected child sample alone
	// cannot catch another instance supplying a now-incompatible value.
	result, err := kui.Compile(s.Source(), data, func(id string) (string, error) { return files[id].source, nil })
	if err != nil {
		return err
	}
	return s.Clone().CheckAssets(d, result.Assets)
}

// WithComponent refreshes only a component explicitly saved from the nested
// editor. All unrelated dependencies retain the normal conflict checks.
// Keep parent history usable across a change to the child's revision.
func (s *StudioDocument) WithComponent(d *Document, child *StudioDocument) (*StudioDocument, error) {
	if child == nil || child.ID() == "" || child.Dirty() {
		return nil, errors.New("save the component before returning")
	}
	if err := child.Check(d); err != nil {
		return nil, err
	}
	if _, ok := s.current.deps[child.id]; !ok {
		return nil, errors.New("component is outside this screen")
	}
	next := s.Clone()
	refresh := func(prev studioSnapshot) (studioSnapshot, error) {
		if _, ok := prev.deps[child.id]; !ok {
			return prev, nil
		}
		prev.deps = maps.Clone(prev.deps)
		prev.deps[child.id] = studioSource{child.path, child.Source()}
		maps.Copy(prev.deps, child.current.deps)
		tmp := *s
		tmp.current = prev
		return tmp.snapshot(prev.source)
	}
	var err error
	if next.current, err = refresh(s.current); err != nil {
		return nil, err
	}
	for _, history := range [][]studioSnapshot{next.undo, next.redo} {
		for i, prev := range history {
			history[i], err = refresh(prev)
			if err != nil {
				// A historical dependency was deleted or changed separately.
				// Do not let history turn a conflict into an overwrite.
				history[i] = prev
			}
		}
	}
	if err = next.Check(d); err != nil {
		return nil, err
	}
	return next, nil
}
