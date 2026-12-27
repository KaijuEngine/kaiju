package stages

import (
	"log/slog"
	"reflect"
	"slices"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

// HLODProxyKey identifies the regional draw on its first member. It is
// deliberately separate from the member's detail and RVT writer material.
const HLODProxyKey = "stages.hlodProxy"

type spatialLODProvider interface {
	SpatialMeshLOD(mesh string, textures []string) (proxy string, distance matrix.Float, members int, pages []string)
}

type spatialLOD struct {
	mesh     string
	distance matrix.Float
	members  int
	pages    []string
}

type spatialGroup struct {
	members     []*spatialDrawing
	proxy       EntityDescription
	distance    matrix.Float
	draw        rendering.DrawInstance
	far, failed bool
}

// A group is usable only if all siblings agree on the baked proxy and the
// material instance. Missing sections and custom overrides fall back to
// ordinary per-section residency. Shared weight pages replace the detail
// pages, leaving the rest of the artist's sampler overrides untouched.
func buildSpatialGroups(list []spatialDrawing) []spatialGroup {
	type key struct {
		parent *engine.Entity
		asset  string
	}
	index := map[key]int{}
	var groups []spatialGroup
	for i := range list {
		s := &list[i]
		if s.lod == nil {
			continue
		}
		k := key{s.owner.Parent, s.lod.mesh}
		id, exists := index[k]
		if !exists {
			id = len(groups)
			index[k] = id
			groups = append(groups, spatialGroup{distance: s.lod.distance})
		}
		groups[id].members = append(groups[id].members, s)
	}
	out := groups[:0]
	for _, g := range groups {
		first := g.members[0]
		if len(g.members) != first.lod.members {
			continue
		}
		n := len(first.lod.pages)
		source := first.source
		ok := true
		for _, s := range g.members[1:] {
			if s.lod.distance != g.distance || s.distance != first.distance || s.lod.members != len(g.members) ||
				!slices.Equal(first.lod.pages, s.lod.pages) || s.source.Material != source.Material ||
				!slices.Equal(source.Textures[n:], s.source.Textures[n:]) || !reflect.DeepEqual(source.ShaderData, s.source.ShaderData) {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		for _, s := range g.members {
			s.grouped = true
		}
		g.proxy = source
		g.proxy.Mesh = first.lod.mesh
		g.proxy.Textures = slices.Clone(source.Textures)
		copy(g.proxy.Textures, first.lod.pages)
		out = append(out, g)
	}
	return out
}

func (g *spatialGroup) showProxy(on bool) {
	if g.draw == nil || g.draw.IsDestroyed() {
		g.far = false
		return
	}
	if on == g.far {
		return
	}
	if on {
		g.draw.Activate()
	} else {
		g.draw.Deactivate()
	}
	g.far = on
}

func (g *spatialGroup) update(host *engine.Host, models *kaiju_mesh.MeshReader, eye matrix.Vec3, budget *int) {
	// Moving the terrain root keeps every sibling aligned. Moving or
	// disabling just one member invalidates the aggregate for this frame.
	compatible := !g.failed && (g.draw == nil || !g.draw.IsDestroyed())
	near, visible := false, false
	var world matrix.Mat4
	for i, s := range g.members {
		if s.owner == nil || !s.owner.IsActive() || s.suppressed() {
			compatible = false
			continue
		}
		if i == 0 {
			world = s.owner.Transform.WorldMatrix()
		} else if s.owner.Transform.WorldMatrix() != world {
			compatible = false
		}
		visible = visible || s.inRange(eye, s.distance, g.far || s.visible)
		near = near || s.inRange(eye, g.distance, s.visible)
	}
	if compatible && visible && !near {
		if g.draw == nil {
			if *budget <= 0 {
				return
			}
			*budget--
			var err error
			g.draw, err = setupDrawing(g.members[0].owner, host, &g.proxy, models, false, true)
			if err != nil {
				slog.Warn("HLOD proxy unavailable, retaining source sections", "mesh", g.proxy.Mesh, "error", err)
				g.failed = true
				compatible = false
			} else {
				g.proxy = EntityDescription{}
			}
		}
		if compatible {
			g.showProxy(true)
			for _, s := range g.members {
				s.show(false)
			}
			return
		}
	}
	if compatible && !visible {
		g.showProxy(false)
		for _, s := range g.members {
			s.show(false)
		}
		return
	}
	// Keep the far mesh visible while detail assets enter the draw queue.
	// A partially loaded group must not replace a complete far view.
	if !compatible {
		g.showProxy(false)
	}
	ready := true
	for _, s := range g.members {
		if s.owner == nil || !s.owner.IsActive() {
			continue
		}
		if !compatible && (s.suppressed() || !s.inRange(eye, s.distance, s.visible)) {
			s.show(false)
			continue
		}
		if s.draw == nil {
			if s.failed || *budget <= 0 {
				ready = false
				continue
			}
			*budget--
			if !s.load(host, models) {
				ready = false
				continue
			}
			s.source = EntityDescription{}
		}
		if !g.far {
			s.show(true)
		}
	}
	if ready && g.far {
		g.showProxy(false)
		for _, s := range g.members {
			s.show(true)
		}
	}
}
