package stages

import (
	"log/slog"
	"reflect"
	"slices"
	"strconv"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

// HLODProxyKey identifies the regional draw on its first member. It is
// deliberately separate from the member's detail and RVT writer material.
const HLODProxyKey = "stages.hlodProxy"

// HLODProxyLevelKey selects one level on the region's first member. A
// member may own several proxy draws but only one cut can be active.
func HLODProxyLevelKey(level int) string { return HLODProxyKey + "." + strconv.Itoa(level) }

type spatialLODProvider interface {
	SpatialMeshLOD(mesh string, textures []string) (proxy string, distance matrix.Float, members int, pages []string)
}

type spatialLODChain interface {
	SpatialMeshLODLevel(level int, mesh string, textures []string) (proxy string, distance matrix.Float, members int, pages []string)
}

type spatialLOD struct {
	mesh     string
	distance matrix.Float
	members  int
	pages    []string
	level    int
}

func spatialLevels(bounds spatialBounds, se *EntityDescription) []spatialLOD {
	var out []spatialLOD
	add := func(i int, mesh string, d matrix.Float, n int, pages []string) {
		if mesh != "" && d > 0 && n > 0 && len(pages) <= len(se.Textures) {
			out = append(out, spatialLOD{mesh: mesh, distance: d, members: n, pages: pages, level: i})
		}
	}
	if chain, ok := bounds.(spatialLODChain); ok {
		for i := 1; i <= 4; i++ {
			mesh, d, n, pages := chain.SpatialMeshLODLevel(i, se.Mesh, se.Textures)
			add(i, mesh, d, n, pages)
		}
	} else if provider, ok := bounds.(spatialLODProvider); ok {
		mesh, d, n, pages := provider.SpatialMeshLOD(se.Mesh, se.Textures)
		add(1, mesh, d, n, pages)
	}
	return out
}

type spatialCut uint8

const (
	cutHidden spatialCut = iota
	cutProxy
	cutChildren
	cutWait
)

type spatialGroup struct {
	// Members contains every source section. Children and leaves form
	// a disjoint cover one step closer to the camera.
	members, leaves []*spatialDrawing
	children        []*spatialGroup
	proxy           EntityDescription
	distance        matrix.Float
	draw            rendering.DrawInstance
	level           int
	active, next    spatialCut
	failed, nested  bool
}

type groupCandidate struct {
	lod     spatialLOD
	members []*spatialDrawing
	invalid bool
}

// Group from the finest level upward. A higher proxy may span whole
// existing groups and otherwise ungrouped sections, never a partial group.
// Dropping an invalid parent keeps all compatible lower levels available.
func buildSpatialGroups(list []spatialDrawing) []*spatialGroup {
	type key struct {
		parent *engine.Entity
		asset  string
		level  int
	}
	index := map[key]*groupCandidate{}
	var levels [4][]*groupCandidate
	for i := range list {
		s := &list[i]
		for _, lod := range s.lod {
			k := key{s.owner.Parent, lod.mesh, lod.level}
			c := index[k]
			if c == nil {
				c = &groupCandidate{lod: lod}
				index[k] = c
				levels[lod.level-1] = append(levels[lod.level-1], c)
			} else if c.lod.distance != lod.distance || c.lod.members != lod.members || !slices.Equal(c.lod.pages, lod.pages) {
				c.invalid = true
			}
			c.members = append(c.members, s)
		}
	}
	parents := make(map[*spatialDrawing]*spatialGroup)
	var groups []*spatialGroup
	for _, level := range levels {
		for _, candidate := range level {
			g := candidate.build(parents)
			if g == nil {
				continue
			}
			for _, child := range g.children {
				child.nested = true
			}
			for _, s := range g.members {
				s.grouped = true
				parents[s] = g
			}
			groups = append(groups, g)
		}
	}
	return slices.DeleteFunc(groups, func(g *spatialGroup) bool { return g.nested })
}

func (c *groupCandidate) build(parents map[*spatialDrawing]*spatialGroup) *spatialGroup {
	if c.invalid || len(c.members) != c.lod.members {
		return nil
	}
	g := &spatialGroup{members: c.members, level: c.lod.level, distance: c.lod.distance}
	first := c.members[0]
	n := len(c.lod.pages)
	source := first.source
	covered := map[*spatialGroup]int{}
	for _, s := range g.members {
		// Weight overrides may differ because the proxy owns its own
		// atlas. The shared material and remaining samplers must agree.
		if s.distance != first.distance || s.source.Material != source.Material ||
			!slices.Equal(source.Textures[n:], s.source.Textures[n:]) || !reflect.DeepEqual(source.ShaderData, s.source.ShaderData) {
			return nil
		}
		child := parents[s]
		if child == nil {
			g.leaves = append(g.leaves, s)
			continue
		}
		if covered[child] == 0 {
			g.children = append(g.children, child)
		}
		covered[child]++
	}
	for child, count := range covered {
		if count != len(child.members) || child.distance >= g.distance {
			return nil
		}
	}
	g.proxy = source
	g.proxy.Mesh = c.lod.mesh
	g.proxy.Textures = slices.Clone(source.Textures)
	copy(g.proxy.Textures, c.lod.pages)
	return g
}

// Stage every draw in the replacement cut before retiring a complete
// proxy. Cold starts and invalidated proxies can reveal partial detail,
// while ordinary camera transitions never draw both levels or leave gaps.
func (g *spatialGroup) plan(host *engine.Host, models *kaiju_mesh.MeshReader, eye matrix.Vec3, budget *int) bool {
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
		visible = visible || s.inRange(eye, s.distance, g.active != cutHidden)
		near = near || s.inRange(eye, g.distance, g.active == cutChildren)
	}
	if compatible && !visible {
		g.next = cutHidden
		return true
	}
	if compatible && !near {
		if g.draw == nil {
			if *budget <= 0 {
				g.next = cutWait
				return false
			}
			*budget--
			var err error
			owner := g.members[0].owner
			g.draw, err = setupDrawing(owner, host, &g.proxy, models, false, true)
			if err != nil {
				slog.Warn("HLOD proxy unavailable, using finer level", "mesh", g.proxy.Mesh, "error", err)
				g.failed = true
				compatible = false
			} else {
				g.draw.Deactivate()
				owner.AddNamedData(HLODProxyLevelKey(g.level), g.draw)
				g.proxy = EntityDescription{}
			}
		}
		if compatible {
			g.next = cutProxy
			return true
		}
	}
	g.next = cutChildren
	ready := true
	for _, child := range g.children {
		if !child.plan(host, models, eye, budget) {
			ready = false
		}
	}
	for _, s := range g.leaves {
		s.wanted = s.owner != nil && s.owner.IsActive() && !s.suppressed() && (compatible || s.inRange(eye, s.distance, s.visible))
		if !s.wanted || s.draw != nil {
			continue
		}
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
	if !ready && compatible && g.active == cutProxy {
		g.next = cutWait
	}
	return ready
}

func (g *spatialGroup) hide() {
	if g.active == cutProxy && !g.draw.IsDestroyed() {
		g.draw.Deactivate()
	}
	if g.active == cutChildren {
		for _, child := range g.children {
			child.hide()
		}
		for _, s := range g.leaves {
			s.show(false)
		}
	}
	g.active = cutHidden
}

func (g *spatialGroup) commit() {
	if g.next == cutWait {
		return
	}
	if g.next != g.active {
		g.hide()
		if g.next == cutProxy {
			g.draw.Activate()
		}
		g.active = g.next
	}
	if g.active == cutChildren {
		for _, child := range g.children {
			child.commit()
		}
		for _, s := range g.leaves {
			s.show(s.wanted)
		}
	}
}
