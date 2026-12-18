package authoring

import (
	"errors"
	"fmt"

	"kaijuengine.com/editor/composition"
	"kaijuengine.com/matrix"
)

// Bounds use authored world geometry, independent of the editor zoom or
// render-only pixel offsets. Locked objects can still be alignment targets.
func (f boundsFitter) layoutBox(l *location, e *entity) (composition.Box, error) {
	b, err := f.meshBounds(e, true, transform(e, l.parent))
	if err != nil {
		return composition.Box{}, fmt.Errorf("measuring %q: %w", e.Name, err)
	}
	box := composition.Box{Min: b.Min.XY(), Max: b.Max.XY()}
	if !box.Valid() {
		return composition.Box{}, fmt.Errorf("%q needs positive XY extents", e.Name)
	}
	return box, nil
}

func canArrange(l *location) error {
	for p := l; p != nil; p = p.parent {
		if p.get().Locked {
			return fmt.Errorf("entity %q is locked", p.get().Name)
		}
	}
	if !visit(&l.get().Children, l, func(child *location) bool { return !child.get().Locked }) {
		return fmt.Errorf("%q contains a locked descendant", l.get().Name)
	}
	return nil
}

// Stage stores child positions as offsets from the parent in world axes.
// Translation thus leaves the hierarchy, rotations, depth and scale intact.
func translatedPosition(e *entity, delta matrix.Vec2) (matrix.Vec3, error) {
	p := e.Position.Add(matrix.Vec3{delta[0], delta[1], 0})
	if p.IsNaN() || p.IsInf(0) {
		return p, errors.New("composition exceeds world coordinate range")
	}
	return p, nil
}

// Arrange computes all moves before applying any. A script can catch an
// error and continue the same transaction without retaining a partial move.
func (d *Document) Arrange(ids []string, operation string) (map[string]matrix.Vec2, error) {
	fitter := newBoundsFitter(d)
	locations := make(map[string]*location, len(ids))
	items := make([]composition.Item, 0, len(ids))
	for _, key := range ids {
		l, err := d.find(key)
		if err != nil {
			return nil, err
		}
		if err = canArrange(l); err != nil {
			return nil, err
		}
		box, err := fitter.layoutBox(l, l.get())
		if err != nil {
			return nil, err
		}
		items = append(items, composition.Item{ID: l.id(), Bounds: box})
		locations[l.id()] = l
	}
	for _, l := range locations {
		for p := l.parent; p != nil; p = p.parent {
			if locations[p.id()] != nil {
				return nil, errors.New("select either the parent or its descendant")
			}
		}
	}
	deltas, err := composition.Arrange(items, operation)
	if err != nil {
		return nil, err
	}
	positions := make(map[*entity]matrix.Vec3, len(deltas))
	for id, delta := range deltas {
		e := locations[id].get()
		p, err := translatedPosition(e, delta)
		if err != nil {
			return nil, err
		}
		positions[e] = p
	}
	for e, p := range positions {
		e.Position = p
	}
	return deltas, nil
}

type SnapOptions struct {
	ID                 string
	Targets            []string
	Edges, Centers     bool
	Grid               []matrix.Float
	Degrees, Tolerance matrix.Float
	GuidesX, GuidesY   []matrix.Float
	Camera             string
	Width, Height      int
}

// Snap rotates first, then aligns the new bounds using the same settings
// and priority rules as a handle drag. All snapping is opt-in.
func (d *Document) Snap(o SnapOptions) (args, error) {
	l, err := d.find(o.ID)
	if err != nil {
		return nil, err
	}
	if err = canArrange(l); err != nil {
		return nil, err
	}
	if o.Degrees < 0 || o.Tolerance < 0 {
		return nil, errors.New("degrees and tolerance must be nonnegative")
	}
	s := composition.Snapping{Edges: o.Edges, Centers: o.Centers, Rotation: o.Degrees > 0, Degrees: o.Degrees, Tolerance: o.Tolerance, GuidesX: o.GuidesX, GuidesY: o.GuidesY}
	if o.Grid != nil {
		if len(o.Grid) != 2 || o.Grid[0] <= 0 || o.Grid[1] <= 0 {
			return nil, errors.New("grid requires two positive steps")
		}
		s.Grid = true
		s.GridSize = matrix.Vec2{o.Grid[0], o.Grid[1]}
	}
	if o.Camera != "" {
		frame, err := d.layoutCamera(o.Camera, o.Width, o.Height)
		if err != nil {
			return nil, err
		}
		s.Camera = true
		s.CameraBounds = frame.bounds
	} else if o.Width != 0 || o.Height != 0 {
		return nil, errors.New("viewport dimensions require a camera")
	}
	fitter := newBoundsFitter(d)
	targets := make([]composition.Box, 0, len(o.Targets))
	for _, id := range o.Targets {
		target, err := d.find(id)
		if err != nil {
			return nil, err
		}
		if target.id() == l.id() {
			return nil, errors.New("cannot snap to self")
		}
		box, err := fitter.layoutBox(target, target.get())
		if err != nil {
			return nil, err
		}
		targets = append(targets, box)
	}
	next := *l.get()
	next.Rotation[2] = composition.SnapRotation(next.Rotation[2], s)
	if next.Rotation.IsNaN() || next.Rotation.IsInf(0) {
		return nil, errors.New("rotation exceeds coordinate range")
	}
	box, err := fitter.layoutBox(l, &next)
	if err != nil {
		return nil, err
	}
	match := composition.MatchGuides(box, targets, s)
	next.Position, err = translatedPosition(&next, match.Delta)
	if err != nil {
		return nil, err
	}
	*l.get() = next
	return args{"id": l.id(), "position": next.Position, "rotation": next.Rotation, "delta": match.Delta, "guide": match.Guide, "active": match.Active}, nil
}
