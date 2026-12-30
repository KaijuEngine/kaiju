package rendering

import (
	"slices"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
	"kaijuengine.com/rendering/scene_visibility"
)

// Retain only positions, topology and simple cluster bounds. Streamed meshes
// use the always-resident root LOD. A terrain tile's bounding box can enclose
// the whole camera volume, so only rasterize its actual surface.
// These bounds also feed rigid frustum cuts and the GPU depth test.
// Keep the groups small enough that a visible edge doesn't pull a large
// section of an otherwise hidden mesh into the opaque pass.
const skyClusterIndices = 3 * 24

// Frustum cuts run on the CPU for every moving camera and shadow cascade.
// Test adjacent pairs together there. The depth pass can still reject
// either half of a visible pair independently.
const frustumClusterIndices = 2 * skyClusterIndices

type skySurface struct {
	picking  surfaceCache
	rayUV    []matrix.Vec2
	points   []matrix.Vec3
	indices  []uint32
	clusters []geometry.AABB
	pairs    []geometry.AABB
	rayFaded bool // UV0 coverage alone cannot represent vertex alpha
}

func (m *Mesh) setVisibilityGeometry(verts []Vertex, indices []uint32) {
	m.sky = nil
	if len(indices) == 0 || len(indices)%3 != 0 {
		return
	}
	p := make([]matrix.Vec3, len(verts))
	for i := range verts {
		p[i] = verts[i].Position
	}
	clusters := make([]geometry.AABB, 0, (len(indices)+skyClusterIndices-1)/skyClusterIndices)
	for i := 0; i < len(indices); i += skyClusterIndices {
		var lo, hi matrix.Vec3
		for j, id := range indices[i:min(i+skyClusterIndices, len(indices))] {
			if int(id) >= len(p) {
				return
			}
			if j == 0 {
				lo, hi = p[id], p[id]
			} else {
				lo = matrix.Vec3Min(lo, p[id])
				hi = matrix.Vec3Max(hi, p[id])
			}
		}
		clusters = append(clusters, geometry.AABBFromMinMax(lo, hi))
	}
	s := &skySurface{points: p, indices: slices.Clone(indices), clusters: clusters}
	if m.virtual != nil && m.virtual.rootsOnly && len(clusters) > 1 {
		s.pairs = make([]geometry.AABB, (len(clusters)+1)/2)
		for i := range s.pairs {
			s.pairs[i] = clusters[2*i]
			if 2*i+1 < len(clusters) {
				s.pairs[i] = geometry.AABBUnion(s.pairs[i], clusters[2*i+1])
			}
		}
	}
	m.sky = s
}

// Mesh placements are affine. Avoid a homogeneous divide for every vertex.
func (o *skyObject) point(p matrix.Vec3) matrix.Vec3 {
	m := &o.model
	return matrix.Vec3{m[0]*p[0] + m[4]*p[1] + m[8]*p[2] + m[12], m[1]*p[0] + m[5]*p[1] + m[9]*p[2] + m[13], m[2]*p[0] + m[6]*p[1] + m[10]*p[2] + m[14]}
}

// RasterSkylight uses the same sub-cell coverage and triangle projection for
// offline stage bakes and the renderer. No GPU device or upload is needed.
func (m *Mesh) RasterSkylight(v *lighting.Volume, model matrix.Mat4, opacity uint32) {
	o := skyObject{mesh: m, model: model, box: m.bounds.Transform(model)}
	o.raster(v, opacity)
}

func (o *skyObject) raster(v *lighting.Volume, opacity uint32) {
	lo, hi := o.box.Min(), o.box.Max()
	if !v.Inside(lo, hi) || opacity == 0 {
		return
	}
	surf := o.mesh.sky
	if surf == nil || o.box.Extent.Length() <= matrix.Float(v.Cell)*.6 {
		v.Box(lo, hi, opacity)
		return
	}
	for i, bounds := range surf.clusters {
		if len(surf.clusters) > 1 {
			m := o.model
			center := o.point(bounds.Center)
			e := bounds.Extent
			var radius matrix.Vec3
			for k := range 3 {
				radius[k] = matrix.Abs(m[k])*e[0] + matrix.Abs(m[4+k])*e[1] + matrix.Abs(m[8+k])*e[2]
			}
			lo, hi := center.Subtract(radius), center.Add(radius)
			if !v.Inside(lo, hi) {
				continue
			}
			if radius.Length() < matrix.Float(v.Cell)*.5 {
				v.Box(lo, hi, opacity)
				continue
			}
		}
		start := i * skyClusterIndices
		ids := surf.indices[start:min(start+skyClusterIndices, len(surf.indices))]
		for j := 0; j < len(ids); j += 3 {
			v.Triangle(o.point(surf.points[ids[j]]), o.point(surf.points[ids[j+1]]), o.point(surf.points[ids[j+2]]), opacity)
		}
	}
}

type skyObject struct {
	mesh  *Mesh
	model matrix.Mat4
	box   geometry.AABB
	thin  bool
}
type skyField struct {
	idx  *scene_visibility.Index
	thin bool
}
type skyScene struct {
	objects []skyObject
	fields  []skyField
	seen    map[*scene_visibility.Index]int
}

func (s *skyScene) begin() {
	clear(s.objects)
	s.objects = s.objects[:0]
	clear(s.fields)
	s.fields = s.fields[:0]
	clear(s.seen)
}
func (s *skyScene) add(g *DrawInstanceGroup) {
	if g.destroyed || g.Mesh == nil || g.MaterialInstance == nil || g.shadowCaster || g.EffectiveLayer() == RenderLayerUI {
		return
	}
	name := g.MaterialInstance.shaderInfo.Name
	if name != "pbr" && name != "pbr_opaque" && name != "pbr_masked" && name != "pbr_transparent" && !g.MaterialInstance.CastsShadows {
		return
	}
	thin := name == "pbr_masked" || name == "pbr_transparent"
	for _, i := range g.Instances {
		b := i.Base()
		if !b.isActive() || b.destroyed {
			continue
		}
		if g.static != nil && g.static.index != nil {
			idx := g.static.index
			if s.seen == nil {
				s.seen = make(map[*scene_visibility.Index]int)
			}
			if at, ok := s.seen[idx]; ok {
				s.fields[at].thin = s.fields[at].thin || thin
				return
			}
			s.seen[idx] = len(s.fields)
			s.fields = append(s.fields, skyField{idx, thin})
			return
		}
		s.objects = append(s.objects, skyObject{g.Mesh, b.model, b.aabb, thin})
	}
}

type skyWorld struct {
	objects          []skyObject
	fields           []skyField
	static, combined [2]lighting.Volume
	revision         uint64
	last             uint64
	config           lighting.Skylight
	version          uint64
}

// Keep the placement trees separate from movable geometry. A change in an
// ordinary object's transform never requires a walk through the forest.
func (w *skyWorld) update(scene *skyScene, eye matrix.Vec3, s lighting.Skylight, frame, version uint64) {
	reset := w.version != version || s.Resolution != w.config.Resolution || s.Distance != w.config.Distance || s.Transmission != w.config.Transmission || s.Mode != w.config.Mode
	grids := [2]lighting.Grid{s.Grid(eye, 0), s.Grid(eye, 1)}
	moved := grids[0] != w.static[0].Grid || grids[1] != w.static[1].Grid
	if !moved && !reset && (s.Mode == "static" || frame-w.last < uint64(s.Interval)) {
		return
	}
	w.last = frame
	changed := reset || !slices.Equal(scene.fields, w.fields)
	dynamic := reset || !slices.Equal(scene.objects, w.objects)
	if !changed && !dynamic && !moved {
		return
	}
	var damage skyDamage
	if dynamic && !reset && !changed {
		for i := range max(len(scene.objects), len(w.objects)) {
			if i < len(scene.objects) && i < len(w.objects) && scene.objects[i] == w.objects[i] {
				continue
			}
			if i < len(scene.objects) {
				damage.add(scene.objects[i].box)
			}
			if i < len(w.objects) {
				damage.add(w.objects[i].box)
			}
		}
	}
	if changed {
		clear(w.fields)
		w.fields = append(w.fields[:0], scene.fields...)
	}
	if dynamic {
		clear(w.objects)
		w.objects = append(w.objects[:0], scene.objects...)
	}
	w.config = s
	w.version = version
	for level, grid := range grids {
		base := &w.static[level]
		if changed || grid != base.Grid {
			w.rasterStatic(base, grid)
		} else if !dynamic {
			continue
		} else if damage.valid {
			w.patchObjects(&w.combined[level], base, damage)
			continue
		}
		v := &w.combined[level]
		v.Reset(grid)
		copy(v.Density, base.Density)
		w.rasterObjects(v)
	}
	w.revision++
}

type skyDamage struct {
	lo, hi matrix.Vec3
	valid  bool
}

func (d *skyDamage) add(b geometry.AABB) {
	if !d.valid {
		d.lo, d.hi, d.valid = b.Min(), b.Max(), true
		return
	}
	d.lo = matrix.Vec3Min(d.lo, b.Min())
	d.hi = matrix.Vec3Max(d.hi, b.Max())
}

// Restore the old and new footprints from the placement cache. Other
// surfaces sharing these cells must be redrawn as max opacity has no inverse.
func (w *skyWorld) patchObjects(v, base *lighting.Volume, d skyDamage) {
	if !v.Inside(d.lo, d.hi) {
		return
	}
	var a, b [3]int
	for k := range 3 {
		a[k] = max(0, int((d.lo[k]-v.Origin[k])/matrix.Float(v.Cell)))
		b[k] = min(v.N-1, int((d.hi[k]-v.Origin[k])/matrix.Float(v.Cell)))
		d.lo[k] = v.Origin[k] + matrix.Float(a[k])*matrix.Float(v.Cell)
		d.hi[k] = v.Origin[k] + matrix.Float(b[k]+1)*matrix.Float(v.Cell)
	}
	for z := a[2]; z <= b[2]; z++ {
		for y := a[1]; y <= b[1]; y++ {
			row := v.N * (y + z*v.N)
			copy(v.Density[row+a[0]:row+b[0]+1], base.Density[row+a[0]:row+b[0]+1])
		}
	}
	for i := range w.objects {
		o := &w.objects[i]
		lo, hi := o.box.Min(), o.box.Max()
		if hi[0] < d.lo[0] || lo[0] > d.hi[0] || hi[1] < d.lo[1] || lo[1] > d.hi[1] || hi[2] < d.lo[2] || lo[2] > d.hi[2] {
			continue
		}
		o.raster(v, lighting.Opacity(w.config, o.thin))
	}
}

func (w *skyWorld) rasterStatic(base *lighting.Volume, grid lighting.Grid) {
	base.Reset(grid)
	for _, f := range w.fields {
		opacity := lighting.Opacity(w.config, f.thin)
		f.idx.VisitBox(grid.Origin, grid.End(), grid.Cell*.55, func(lo, hi matrix.Vec3) {
			// An inscribed core avoids sealing every gap between adjacent crowns.
			pad := hi.Subtract(lo).Scale(.15)
			base.Box(lo.Add(pad), hi.Subtract(pad), opacity)
		})
	}
}
func (w *skyWorld) rasterObjects(v *lighting.Volume) {
	for i := range w.objects {
		o := &w.objects[i]
		o.raster(v, lighting.Opacity(w.config, o.thin))
	}
}

// A large recenter runs on one CPU worker. The render thread continues
// sampling the last complete grids at their original world coordinates. At
// most one job can be outstanding, so camera cuts cannot build up a backlog.
// Small stages, the first frame and explicit invalidations update synchronously.
type skyCache struct {
	builder           skyWorld
	captured          skyScene
	ready             chan struct{}
	pending           bool
	config            lighting.Skylight
	version, revision uint64
	combined          [2]lighting.Volume
}

func (c *skyCache) publish() {
	if c.revision == c.builder.revision {
		return
	}
	for l := range c.combined {
		v := &c.combined[l]
		src := &c.builder.combined[l]
		v.Grid = src.Grid
		v.Density = append(v.Density[:0], src.Density...)
	}
	c.revision = c.builder.revision
}
func (c *skyCache) update(scene *skyScene, eye matrix.Vec3, s lighting.Skylight, frame, version uint64) {
	reset := s != c.config || version != c.version
	if c.pending {
		if reset {
			<-c.ready
		} else {
			select {
			case <-c.ready:
			default:
				return
			}
		}
		c.pending = false
		c.captured.begin()
		c.publish()
	}
	if !reset && c.revision != 0 && len(scene.objects)+len(scene.fields) > 32 &&
		(s.Grid(eye, 0) != c.combined[0].Grid || s.Grid(eye, 1) != c.combined[1].Grid) {
		if c.ready == nil {
			c.ready = make(chan struct{}, 1)
		}
		c.captured.begin()
		c.captured.objects = append(c.captured.objects, scene.objects...)
		c.captured.fields = append(c.captured.fields, scene.fields...)
		c.pending = true
		go func() { c.builder.update(&c.captured, eye, s, frame, version); c.ready <- struct{}{} }()
		return
	}
	c.config, c.version = s, version
	c.builder.update(scene, eye, s, frame, version)
	c.publish()
}

func (v *RenderView) SetSkyBake(b *lighting.Bake) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	if v.options.skyBake != b {
		v.options.skyBake = b
		v.options.temporalRevision++
	}
}
func (v *RenderView) InvalidateSkylight() {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	v.options.skyVersion++
}

type SkylightStats struct {
	Probes, Updated, UploadedBytes, BufferBytes int
	Baked                                       bool
}

func (v *RenderView) SkylightStats() SkylightStats {
	v.mutex.RLock()
	defer v.mutex.RUnlock()
	return v.skyStats
}
