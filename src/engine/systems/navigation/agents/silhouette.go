package agents

import (
	"fmt"
	"maps"
	"slices"

	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/engine/systems/worldstream"
	"kaijuengine.com/matrix"
)

// Pose uses Euler angles in degrees and unit scale for an unscaled owner.
// Owners can be supplied without a live entity, e.g. for a dormant sector.
type Pose struct {
	Position, Rotation, Scale nav.Position
}

func (p Pose) compose(local Pose) Pose {
	offset := nav.ToVec3(p.Scale.Multiply(local.Position))
	q := matrix.QuaternionFromEuler(nav.ToVec3(p.Rotation))
	return Pose{
		p.Position.Add(nav.PositionFromVec3(q.ToMat4().TransformPoint(offset))),
		nav.PositionFromVec3(q.Multiply(matrix.QuaternionFromEuler(nav.ToVec3(local.Rotation))).ToEuler()),
		p.Scale.Multiply(local.Scale),
	}
}

// Relative expresses a world-space pose in the owner's local coordinates.
func (p Pose) Relative(child Pose) (Pose, error) {
	for _, s := range p.Scale {
		if matrix.Abs(s) < 1e-8 {
			return Pose{}, fmt.Errorf("silhouette owner has zero scale")
		}
	}
	q := matrix.QuaternionFromEuler(nav.ToVec3(p.Rotation))
	q.Conjugate()
	return Pose{
		nav.PositionFromVec3(q.ToMat4().TransformPoint(nav.ToVec3(child.Position.Subtract(p.Position)))).Divide(p.Scale),
		nav.PositionFromVec3(q.Multiply(matrix.QuaternionFromEuler(nav.ToVec3(child.Rotation))).ToEuler()),
		child.Scale.Divide(p.Scale),
	}, nil
}

type owner struct {
	Pose   Pose
	Active bool
}
type binding struct {
	Owner   string
	Local   Pose
	Enabled bool
}

// Silhouette reports the requested box and its effective blocking state.
// An inactive or zero-scale owner suspends cutting without changing Enabled.
type Silhouette struct {
	Owner    string  `json:"owner"`
	Local    Pose    `json:"local"`
	Box      nav.Box `json:"box"`
	Enabled  bool    `json:"enabled"`
	Blocking bool    `json:"blocking"`
}

func (w *World) Silhouette(id string) (Silhouette, bool) {
	b, ok := w.bindings[id]
	if !ok {
		return Silhouette{}, false
	}
	box, on := b.box(w.owners[b.Owner])
	return Silhouette{Owner: b.Owner, Local: b.Local, Box: box, Enabled: b.Enabled, Blocking: on}, true
}

// Owner returns the last supplied owner pose, active state and whether it exists.
func (w *World) Owner(id string) (pose Pose, active, found bool) {
	o, ok := w.owners[id]
	return o.Pose, o.Active, ok
}

// ForgetOwner releases a destroyed owner's pose once its last silhouette
// has been removed. Keep dormant owners registered for sector reloads.
func (w *World) ForgetOwner(id string) bool {
	if _, ok := w.owners[id]; !ok || len(w.attached[id]) != 0 {
		return false
	}
	delete(w.owners, id)
	return true
}

// Keep each owner's cuts ordered by ID to give layer rebuilds and replay
// the same ordering, even when bindings were loaded from a map.
func (w *World) indexBinding(id, ownerID string) {
	if ownerID == "" {
		return
	}
	ids := w.attached[ownerID]
	i, found := slices.BinarySearch(ids, id)
	if !found {
		w.attached[ownerID] = slices.Insert(ids, i, id)
	}
}

func (w *World) unindexBinding(id string) {
	ownerID := w.bindings[id].Owner
	ids := w.attached[ownerID]
	if i, ok := slices.BinarySearch(ids, id); ok {
		if len(ids) == 1 {
			delete(w.attached, ownerID)
		} else {
			w.attached[ownerID] = slices.Delete(ids, i, i+1)
		}
	}
}

func (b binding) box(o owner) (nav.Box, bool) {
	p := b.Local
	if b.Owner != "" {
		if !o.Active || o.Pose.Scale[0] == 0 || o.Pose.Scale[1] == 0 || o.Pose.Scale[2] == 0 {
			return nav.Box{}, false
		}
		p = o.Pose.compose(p)
	}
	half := p.Scale.Scale(.5)
	for i := range half {
		half[i] = matrix.Abs(half[i])
	}
	return nav.Box{Center: p.Position, Rotation: p.Rotation, Half: half}, b.Enabled
}

// SetOwner updates all attached boxes. Inactive or zero-scale owners
// temporarily stop cutting. Use active=false when the owner is destroyed.
func (w *World) SetOwner(id string, pose Pose, active bool) error {
	if id == "" || len(id) > 1024 || !validPosition(pose.Position) || !validPosition(pose.Rotation) || !validPosition(pose.Scale) {
		return fmt.Errorf("invalid silhouette owner %q", id)
	}
	next := owner{pose, active}
	if old, ok := w.owners[id]; ok && old == next {
		return nil
	}
	ids := w.attached[id]
	for _, k := range ids {
		box, on := w.bindings[k].box(next)
		if on && !box.Valid() {
			return fmt.Errorf("invalid pose for silhouette %q", k)
		}
	}
	for _, k := range ids {
		box, on := w.bindings[k].box(next)
		if err := w.mesh.SetSilhouette(k, box, on); err != nil {
			return err
		}
	}
	w.owners[id] = next
	return nil
}

// BindSilhouette adds or replaces a world-space cut. When ownerID is
// nonempty, preserve the relative pose through all subsequent owner updates.
func (w *World) BindSilhouette(id, ownerID string, box nav.Box, enabled bool) error {
	if id == "" || len(id) > 128 || !box.Valid() {
		return fmt.Errorf("invalid silhouette %q", id)
	}
	local := Pose{box.Center, box.Rotation, box.Half.Scale(2)}
	if ownerID != "" {
		o, ok := w.owners[ownerID]
		if !ok {
			return fmt.Errorf("unknown silhouette owner %q", ownerID)
		}
		var err error
		local, err = o.Pose.Relative(local)
		if err != nil {
			return err
		}
	}
	b := binding{ownerID, local, enabled}
	shape, on := b.box(w.owners[ownerID])
	if err := w.mesh.SetSilhouette(id, shape, on); err != nil {
		return err
	}
	w.unindexBinding(id)
	w.bindings[id] = b
	w.indexBinding(id, ownerID)
	return nil
}

// SetSilhouette toggles a single box or all boxes bound to an owner.
func (w *World) SetSilhouette(id string, enabled bool) bool {
	if id == "" {
		return false
	}
	ids := w.attached[id]
	if b, ok := w.bindings[id]; ok && b.Owner != id {
		ids = append(slices.Clone(ids), id)
		slices.Sort(ids)
	}
	for _, k := range ids {
		b := w.bindings[k]
		b.Enabled = enabled
		shape, on := b.box(w.owners[b.Owner])
		if err := w.mesh.SetSilhouette(k, shape, on); err != nil {
			return false
		}
		w.bindings[k] = b
	}
	return len(ids) > 0
}

func (w *World) RemoveSilhouette(id string) {
	w.unindexBinding(id)
	delete(w.bindings, id)
	w.mesh.RemoveSilhouette(id)
}

// WithDetail stages the same agents on a fresh local planner. Owner state
// and cuts are retained even when an owner is outside the loaded window.
func (w *World) WithDetail(detail nav.Runtime, keys []worldstream.Coord) (*World, error) {
	stream, ok := w.mesh.(*nav.StreamRuntime)
	if !ok || detail == nil {
		return nil, nav.ErrUnavailable
	}
	runtime, err := stream.WithDetail(detail, keys)
	if err != nil {
		return nil, err
	}
	for _, id := range slices.Sorted(maps.Keys(w.bindings)) {
		b := w.bindings[id]
		box, on := b.box(w.owners[b.Owner])
		if err := detail.SetSilhouette(id, box, on); err != nil {
			return nil, err
		}
	}
	if err := detail.ApplyChanges(); err != nil {
		return nil, err
	}
	next, err := New(runtime, w.options)
	if err != nil {
		return nil, err
	}
	next.owners, next.bindings = maps.Clone(w.owners), maps.Clone(w.bindings)
	for id, b := range next.bindings {
		next.indexBinding(id, b.Owner)
	}
	next.order, next.views, next.speed = slices.Clone(w.order), maps.Clone(w.views), maps.Clone(w.speed)
	next.tick, next.observers = w.tick, slices.Clone(w.observers)
	for id, a := range w.agents {
		copyAgent := *a
		next.agents[id] = &copyAgent
	}
	return next, nil
}
