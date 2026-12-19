package authoring

import (
	"fmt"
	"slices"

	"kaijuengine.com/engine/systems/animation"
	"kaijuengine.com/matrix"
)

// AnimationAnalysisLinks resolves the same slot overrides as a render preview.
// Without a Stage binding only scalar and schedule checks are available.
func (d *Document) AnimationAnalysisLinks(owner string, overrides map[string]string) (map[string]string, error) {
	if owner == "" {
		if len(overrides) > 0 {
			return nil, fmt.Errorf("animation links need an owner")
		}
		return nil, nil
	}
	links, err := d.AnimationLinks(owner)
	if err != nil {
		return nil, err
	}
	for slot, id := range overrides {
		if animation.NormalizeTarget(slot) == "" {
			continue
		}
		l, err := d.find(id)
		if err != nil {
			return nil, err
		}
		links[slot] = l.id()
	}
	return links, nil
}

// AnimationView allows a motion probe to sample a document or a provisional
// timeline edit without publishing the edit to the live session.
type AnimationView interface {
	Clip() animation.Clip
	Plan() *animation.Plan
	Enabled(int) bool
}

// AnimationProbeMatrix snapshots only the selected entity and ancestors.
// Repeated samples need neither a Stage clone nor a live entity. Rebuild the
// probe after editing the clip, switching bindings or changing the base pose.
func (d *Document) AnimationProbeMatrix(m AnimationView, links map[string]string, target string) (func(float64) matrix.Mat4, error) {
	id := links[animation.NormalizeTarget(target)]
	if id == "" {
		return nil, fmt.Errorf("unbound animation target %q", target)
	}
	return d.animationMatrixFor(m, links, id)
}

func (d *Document) animationMatrixFor(m AnimationView, links map[string]string, id string) (func(float64) matrix.Mat4, error) {
	loc, err := d.find(id)
	if err != nil {
		return nil, err
	}
	type pose struct {
		p, r, s  matrix.Vec3
		channels []int
	}
	tracks, plan := m.Clip().Tracks, m.Plan()
	byID := map[string][]int{}
	for i, t := range tracks {
		if t.Component == "" && m.Enabled(i) {
			id := links[t.Target]
			byID[id] = append(byID[id], i)
		}
	}
	var chain []pose
	ref := loc.transform()
	for ; loc != nil; loc, ref = loc.parent, ref.Parent() {
		chain = append(chain, pose{ref.LocalPosition(), ref.Rotation(), ref.Scale(), byID[loc.id()]})
	}
	slices.Reverse(chain)
	return func(time float64) matrix.Mat4 {
		world := matrix.Mat4Identity()
		for _, n := range chain {
			for _, i := range n.channels {
				SampleTransform(tracks[i], plan.Sample(i, time), &n.p, &n.r, &n.s)
			}
			local := matrix.Mat4Identity()
			local.Scale(n.s)
			if n.r != (matrix.Vec3{}) {
				local.Rotate(n.r)
			}
			local.Translate(n.p)
			local.MultiplyAssign(world)
			world = local
		}
		return world
	}, nil
}

func (d *Document) AnimationProbe(m AnimationView, links map[string]string, target string, point matrix.Vec3) (func(float64) matrix.Vec3, error) {
	f, err := d.AnimationProbeMatrix(m, links, target)
	if err != nil {
		return nil, err
	}
	return func(time float64) matrix.Vec3 { return f(time).TransformPoint(point) }, nil
}
