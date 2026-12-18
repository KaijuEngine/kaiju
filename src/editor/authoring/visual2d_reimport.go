package authoring

import (
	"fmt"

	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
)

// SliceIdentity is evidence for matching one kind of element during reimport.
// A persistent importer key (e.g. a PSD layer ID) outranks position. Without
// one, only an unchanged untrimmed source rectangle is a match.
type SliceIdentity struct {
	SourceID string
	Key      string
	Rect     matrix.Vec4i
}

type SliceMatch struct {
	ID     string
	Source SliceIdentity
}

type SliceConflict struct {
	Previous []string
	Incoming []int
}

type SlicePlan struct {
	// IDs follows incoming order. Empty entries require new IDs on acceptance
	// or explicit conflict resolution. Removed IDs may still have consumers.
	IDs       []string
	Removed   []string
	Conflicts []SliceConflict
}

func (s SliceIdentity) normalized() (SliceIdentity, error) {
	if !visual2d.ValidID(s.SourceID) {
		return SliceIdentity{}, fmt.Errorf("invalid slice source %q", s.SourceID)
	}
	if s.Key != "" {
		s.Rect = matrix.Vec4i{}
	} else if s.Rect.X() < 0 || s.Rect.Y() < 0 || s.Rect.Width() <= 0 || s.Rect.Height() <= 0 {
		return SliceIdentity{}, fmt.Errorf("missing importer key or valid source rectangle for %q", s.SourceID)
	}
	return s, nil
}

// PlanSliceReimport is a dry run. Preserve only one-to-one matches, never
// choose between duplicates by name or traversal order. The caller must
// resolve conflicts and review references to removed IDs before committing.
func PlanSliceReimport(previous []SliceMatch, incoming []SliceIdentity) (SlicePlan, error) {
	groups := make(map[SliceIdentity]*SliceConflict)
	var ordered []*SliceConflict
	group := func(s SliceIdentity) (*SliceConflict, error) {
		key, err := s.normalized()
		if err != nil {
			return nil, err
		}
		if groups[key] == nil {
			groups[key] = &SliceConflict{}
			ordered = append(ordered, groups[key])
		}
		return groups[key], nil
	}
	seen := make(map[string]bool, len(previous))
	for _, old := range previous {
		if !visual2d.ValidID(old.ID) || seen[old.ID] {
			return SlicePlan{}, fmt.Errorf("invalid or duplicate slice ID %q", old.ID)
		}
		seen[old.ID] = true
		g, err := group(old.Source)
		if err != nil {
			return SlicePlan{}, err
		}
		g.Previous = append(g.Previous, old.ID)
	}
	for i, source := range incoming {
		g, err := group(source)
		if err != nil {
			return SlicePlan{}, err
		}
		g.Incoming = append(g.Incoming, i)
	}
	plan := SlicePlan{IDs: make([]string, len(incoming))}
	for _, g := range ordered {
		switch {
		case len(g.Incoming) == 0:
			plan.Removed = append(plan.Removed, g.Previous...)
		case len(g.Previous) > 1 || len(g.Incoming) > 1:
			plan.Conflicts = append(plan.Conflicts, *g)
		case len(g.Previous) == 1:
			plan.IDs[g.Incoming[0]] = g.Previous[0]
		}
	}
	return plan, nil
}
