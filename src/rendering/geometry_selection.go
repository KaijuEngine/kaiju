package rendering

import (
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

type GeometryViewMode uint8

const (
	GeometryShaded GeometryViewMode = iota
	GeometryClusters
	GeometryGroups
	GeometryDetail
	GeometryError
	GeometryResidency
	GeometryCulling
	GeometryOriginal
)

func (mode GeometryViewMode) String() string {
	names := [...]string{"Shaded", "Clusters", "Groups", "Detail", "Error", "Residency", "Culling", "Original"}
	if int(mode) >= len(names) {
		return names[0]
	}
	return names[mode]
}

type GeometryStats struct {
	Static                                           StaticInstanceStats
	DeviceLocalBytes, StagedBytes, OccludedGroups    int
	Evictions                                        uint64
	UploadedBytes, PoolBytes                         int
	VerifiedGPUFrames                                uint64
	IndirectPages                                    int
	IndirectBatches, ShadowBatches                   int
	CompactBatches, CompactCommands, CompactCapacity int
	CachedCascades                                   int
	ScrolledCascades, FullCascades                   int
	DiagonalCascades, LocalCascades                  int
	RingCascades, ShadowPatches                      int
	ShadowPagesUpdated, ShadowPagesReused            int
	ArenaFallbacks, ShadowGPUPlacements              int
	ShadowStaticDispatches                           int
	// ShadowFrame identifies the recorded frame. ShadowFeedbackFrame identifies
	// the previously submitted frame whose static caster counters are ready.
	ShadowFrame, ShadowFeedbackFrame                       uint64
	ShadowStripCandidates, ShadowStripVisible              int
	ShadowFullCandidates, ShadowFullVisible                int
	SourceTriangles, Triangles, Clusters, Groups           int
	ResidentPages, TotalPages, PendingPages, ResidentBytes int
}

type geometryViewState struct {
	staticShadows  bool
	shadowRevision uint64
	shadowBounds   shadowBoundsHistory
	mode           GeometryViewMode
	frozen         bool
	projection     geometryProjection
	stats          GeometryStats
	shadows        ShadowTotals
	occlusion      OcclusionTotals
	casters        shadowCasterCounts // render-thread scratch until GeometryStats is published
}

func (v *RenderView) SetGeometryView(mode GeometryViewMode) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	v.geometry.mode = mode
}
func (v *RenderView) GeometryView() GeometryViewMode {
	v.mutex.RLock()
	defer v.mutex.RUnlock()
	return v.geometry.mode
}
func (v *RenderView) SetGeometryFrozen(frozen bool) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	v.geometry.frozen = frozen
}
func (v *RenderView) GeometryFrozen() bool {
	v.mutex.RLock()
	defer v.mutex.RUnlock()
	return v.geometry.frozen
}
func (v *RenderView) GeometryStats() GeometryStats {
	v.mutex.RLock()
	defer v.mutex.RUnlock()
	return v.geometry.stats
}

type geometryProjection struct {
	casterFrusta
	eye, forward     matrix.Vec3
	pixelScale, near matrix.Float
	ortho            bool
}

type geometryCamera interface {
	Position() matrix.Vec3
	Forward() matrix.Vec3
	Projection() matrix.Mat4
	NearPlane() float32
	Viewport() matrix.Vec4
	IsOrthographic() bool
	Frustum() geometry.Frustum
}

func (v RenderViewFrame) geometryProjection() geometryProjection {
	var c geometryCamera
	if snapshot, ok := v.Camera().(*cameras.SnapshotCamera); ok {
		c = snapshot
	} else {
		c, ok = v.Camera().(geometryCamera)
		if !ok {
			return geometryProjection{}
		}
	}
	height := c.Viewport()[3]
	if v.Target() != nil {
		height = matrix.Float(v.Target().Height())
	}
	return geometryProjection{eye: c.Position(), forward: c.Forward(), near: matrix.Float(c.NearPlane()), ortho: c.IsOrthographic(), pixelScale: matrix.Abs(c.Projection()[5]) * height * .5, casterFrusta: casterFrusta{frustum: c.Frustum()}}
}

func (view RenderViewFrame) updateGeometryProjection() {
	if v := view.Key(); v != nil {
		projection := view.geometryProjection()
		v.mutex.Lock()
		if !v.geometry.frozen || v.geometry.projection.pixelScale == 0 {
			v.geometry.projection = projection
		}
		v.mutex.Unlock()
	}
}

// Bound the largest singular value by the maximum row sum of A^T A.
// This accounts for both nonuniform scale and shear from parent transforms.
func geometryScale(model matrix.Mat4) matrix.Float {
	var scale2 matrix.Float
	for i := range 3 {
		var sum matrix.Float
		for j := range 3 {
			var dot matrix.Float
			for k := range 3 {
				dot += model[i*4+k] * model[j*4+k]
			}
			sum += matrix.Abs(dot)
		}
		scale2 = max(scale2, sum)
	}
	return matrix.Sqrt(scale2)
}

func (p geometryProjection) pixels(g vg.Group, model matrix.Mat4, scale matrix.Float) matrix.Float {
	errorPixels := g.Error * scale * p.pixelScale
	if p.ortho {
		return errorPixels
	}
	dist := model.TransformPoint(g.Center).Subtract(p.eye).Dot(p.forward)
	return errorPixels / max(p.near, 1e-6, dist-g.Radius*scale)
}

type geometryRange struct {
	page                              *geometryPage
	first, count, instance, instances uint32
	color                             matrix.Color
}

func (p *geometryProjection) visible(group vg.Group, model matrix.Mat4, scale matrix.Float) bool {
	box := geometry.AABBFromWidth(model.TransformPoint(group.Center), group.Radius*scale)
	return box.IntersectsFrustum(p.frustum) || (p.twoStrips && box.IntersectsFrustum(p.otherFrustum()))
}

func (p *geometryProjection) want(h *vg.Hierarchy, i int, model matrix.Mat4, scale, limit matrix.Float) bool {
	group := h.Groups[i]
	return (h.Root(i) || p.pixels(group, model, scale) > limit) && p.visible(group, model, scale)
}

type geometryDrawState struct {
	caster         casterHistory
	rootCut        *rootCutCache
	usingRoots     bool
	gpuStats       GeometryStats
	shadowPending  bool
	reference      bool
	history        *depthFrame
	selectionFrame uint64
	indirect       []geometryIndirect
	indirectPages  int
	models         []matrix.Mat4
	ranges         []geometryRange
	expanded       []bool
	original       *Mesh
	culled         bool
	debug          bool
}

func geometryColor(mode GeometryViewMode, i, j int, group vg.Group, model matrix.Mat4, p geometryProjection, err, limit matrix.Float) matrix.Color {
	switch mode {
	case GeometryGroups, GeometryClusters:
		id := uint32(i + 1)
		if mode == GeometryClusters {
			id = id*167 + uint32(j+1)
		}
		code := id * 2654435761
		return matrix.Color{float32(code&255) / 255, float32((code>>8)&255) / 255, float32((code>>16)&255) / 255, 1}
	case GeometryDetail:
		d := float32(group.Depth)
		return matrix.Color{1 / (1 + d), .12, min(1, d/5), 1}
	case GeometryError:
		x := float32(min(1, err/(limit*4)))
		return matrix.Color{x, 1 - x, 0, 1}
	case GeometryResidency:
		if err > limit {
			return matrix.Color{1, .2, .05, 1}
		}
		return matrix.Color{0, .8, .25, 1}
	case GeometryCulling:
		if !p.visible(group, model, geometryScale(model)) {
			return matrix.Color{1, .05, .02, 1}
		}
		return matrix.Color{.1, .8, .2, 1}
	}
	return matrix.Color{}
}

func (s *geometryDrawState) selectRanges(pool *geometryPool, a *virtualMesh, p geometryProjection, mode GeometryViewMode, frozen bool) GeometryStats {
	h := a.h
	limit := pool.settings.PixelError
	stats := GeometryStats{SourceTriangles: a.sourceTriangles * len(s.models), TotalPages: len(h.Groups)}
	// A second viewport can keep streaming while this selection is frozen.
	if !frozen || s.selectionFrame == 0 {
		s.selectionFrame = pool.frame
	}
	for i := range a.pages {
		if page := &a.pages[i]; page.block != nil || h.Root(i) {
			stats.ResidentPages++
			stats.ResidentBytes += page.size
		}
	}
	s.debug = mode != GeometryShaded
	s.ranges = s.ranges[:0]
	if cap(s.expanded) < len(h.Groups) {
		s.expanded = make([]bool, len(h.Groups))
	}
	s.expanded = s.expanded[:len(h.Groups)]
	var previousStart, previousEnd int
	for instance, model := range s.models {
		start := len(s.ranges)
		scale := geometryScale(model)
		pixels := func(i int) matrix.Float { return p.pixels(h.Groups[i], model, scale) }
		last := -1
		h.CutVisible(s.expanded, func(i int) bool {
			if s.history != nil && s.history.occluded(model.TransformPoint(h.Groups[i].Center), h.Groups[i].Radius*scale) {
				return false
			}
			// Leave rejected roots visible in the frozen culling overlay.
			return (mode == GeometryCulling && h.Root(i)) || p.want(h, i, model, scale, limit)
		}, func(i int) bool {
			page := &a.pages[i]
			if h.Root(i) {
				return true
			}
			if page.block == nil || page.uploaded > s.selectionFrame {
				return false
			}
			if !s.reference {
				page.last = pool.frame
			}
			return true
		}, func(i int) {
			stats.PendingPages++
			if !frozen {
				pool.request(a, i, float32(pixels(i)))
			}
		}, func(i, j int) {
			group := h.Groups[i]
			cluster := group.Clusters[j]
			page := &a.pages[i]
			first := page.first + cluster.First - group.Clusters[0].First
			stats.Clusters++
			stats.Triangles += int(cluster.Count / 3)
			if i != last {
				stats.Groups++
				last = i
			}
			var color matrix.Color
			if s.debug {
				var err matrix.Float
				if cluster.Refined >= 0 {
					err = pixels(cluster.Refined)
				}
				color = geometryColor(mode, i, j, group, model, p, err, limit)
			}
			if len(s.ranges) > start {
				r := &s.ranges[len(s.ranges)-1]
				if r.page == page && r.first+r.count == first && r.color == color {
					r.count += cluster.Count
					return
				}
			}
			s.ranges = append(s.ranges, geometryRange{page, first, cluster.Count, uint32(instance), 1, color})
		})
		// Preserve hardware instancing when adjacent placements select the same cut.
		equal := !s.reference && instance > 0 && previousEnd-previousStart == len(s.ranges)-start
		if equal {
			for j, r := range s.ranges[start:] {
				old := s.ranges[previousStart+j]
				if old.page != r.page || old.first != r.first || old.count != r.count || old.color != r.color {
					equal = false
					break
				}
			}
		}
		if equal {
			for j := previousStart; j < previousEnd; j++ {
				s.ranges[j].instances++
			}
			s.ranges = s.ranges[:start]
		} else {
			previousStart, previousEnd = start, len(s.ranges)
		}
	}
	s.culled = len(s.ranges) == 0
	return stats
}

func (g *GPUDevice) prepareGeometry(group *DrawInstanceGroup, state *DrawInstanceViewState, view RenderViewFrame, lights LightsForRender, feedbackOnly bool) {
	s := &state.geometry
	s.usingRoots = false
	s.ranges = s.ranges[:0]
	s.original = nil
	s.culled = false
	s.debug = false
	s.indirect = s.indirect[:0]
	s.indirectPages = 0
	a := group.Mesh.virtual
	if a == nil || view.Key() == nil {
		return
	}
	v := view.Key()
	v.mutex.RLock()
	mode, p, frozen := v.geometry.mode, v.geometry.projection, v.geometry.frozen
	v.mutex.RUnlock()
	material := group.MaterialInstance
	shadow := material.renderPass != nil && material.renderPass.IsShadowPass()
	if shadow {
		// Off-camera casters can contribute shadows to the visible scene.
		p.frustum = geometry.Frustum{}
		if mode != GeometryOriginal {
			mode = GeometryShaded
		}
		if cascade, ok := shadowCascadeIndex(material.renderPass.construction.Name); ok {
			if light := lights.directionalShadowLightIndex(); light >= 0 && cascade < MaxCascades {
				m := lights.Lights[light].lightSpaceMatrix[cascade]
				area := g.passes.shadowUpdate
				if g.passes.shadowFullSelection && !a.rootsOnly {
					// The raster scissor still limits the write. Keep the full
					// request set alive until the resident cut has settled.
					// Root-only meshes have no streaming requests to preserve.
					area = shadowUpdate{}
				}
				// A root-only mesh has no refinement feedback. On a full
				// redraw its cluster cuts can follow the same receiver scissor
				// as rasterization, including a cropped base restore.
				if area.w == 0 && g.passes.shadowCoverage.w > 0 && a.rootsOnly && !frozen && group.tightRootCut(true) {
					area = g.passes.shadowCoverage
				}
				p.shadowFrusta(m, area)
				p.ortho = true
				p.pixelScale = shadowPixelScale(m)
				if detail := view.Options.Lighting.Detail; detail > 0 {
					p.pixelScale *= detail
				}
			}
		}
	}
	var stats GeometryStats
	if mode == GeometryOriginal || material.IsTransparent() || group.EffectiveLayer() == RenderLayerUI || p.pixelScale <= 0 || len(s.models) != state.visibleCount {
		if a.original == nil {
			if !a.ensureSource() {
				return
			}
			a.original = NewMesh(group.Mesh.key, a.vertices, a.indices)
			a.original.DelayedCreate(g)
		}
		if a.original.IsReady() {
			s.original = a.original
		}
		stats.SourceTriangles = a.sourceTriangles * state.visibleCount
		stats.Triangles = stats.SourceTriangles
	} else if a.rootsOnly && !frozen && !feedbackOnly && mode == GeometryShaded &&
		(g.LogicalDevice.backend == nil || g.Backend() == BackendWebGPU) &&
		!g.geometry.compute.verify && group.tightRootCut(shadow) {
		if !shadow && view.Options.TemporalAA {
			if u := g.globalUniformsForView(v); u != nil && u.temporal != nil && u.temporal.active {
				p.padRootFrustum(u.temporal.rasterSize())
			}
		}
		stats = s.cachedRootRanges(group.Mesh, p)
		// WebGPU consumes the selected spans directly from its pinned
		// root buffers. Only Vulkan needs indirect commands here.
		if !shadow && g.LogicalDevice.backend == nil {
			g.geometry.compute.packRanges(g, s)
		}
	} else if g.LogicalDevice.backend == nil && !frozen && mode == GeometryShaded && g.geometry.compute.prepare(g, s, a, p, view, shadow) {
		stats = s.gpuStats
	} else {
		stats = s.selectRanges(&g.geometry, a, p, mode, frozen)
	}
	if len(s.indirect) == 0 && !s.debug && !feedbackOnly {
		s.mergeDirectRanges()
	}
	if shadow {
		// CPU fallback requests are synchronous. GPU selections publish
		// their own per-cascade PendingPages after the frame fence.
		s.shadowPending = len(s.indirect) == 0 && stats.PendingPages > 0
		if feedbackOnly {
			// No indirect CPU ranges or graphics batches are submitted
			// for a retained depth image.
			return
		}
		if len(s.indirect) == 0 && g.LogicalDevice.backend == nil {
			g.geometry.compute.packRanges(g, s)
		} else if len(s.indirect) != 0 {
			g.passes.geometry.ShadowGPUPlacements += len(s.models)
		}
		if len(s.indirect) > 0 {
			g.passes.geometry.ShadowBatches += len(s.indirect)
		} else {
			g.passes.geometry.ShadowBatches += len(s.ranges)
		}
	} else {
		x := &g.passes.geometry
		x.Evictions = g.geometry.evictions
		x.UploadedBytes = g.geometry.uploaded
		x.DeviceLocalBytes = g.geometry.deviceLocalBytes
		x.StagedBytes = g.geometry.stagedBytes
		x.OccludedGroups += stats.OccludedGroups
		x.PoolBytes = g.geometry.allocated
		x.VerifiedGPUFrames = g.geometry.compute.verified
		x.IndirectPages += s.indirectPages
		x.IndirectBatches += len(s.indirect)
		x.CompactBatches += stats.CompactBatches
		x.CompactCommands += stats.CompactCommands
		x.CompactCapacity += stats.CompactCapacity
		x.SourceTriangles += stats.SourceTriangles
		x.Triangles += stats.Triangles
		x.Clusters += stats.Clusters
		x.Groups += stats.Groups
		x.TotalPages += stats.TotalPages
		x.ResidentPages += stats.ResidentPages
		x.ResidentBytes += stats.ResidentBytes
		x.PendingPages += stats.PendingPages
	}
}

// Pinned roots are contiguous in the mesh buffers. Merge only after CPU
// verification data and instancing decisions no longer need page identity.
func (s *geometryDrawState) mergeDirectRanges() {
	out := s.ranges[:0]
	for _, r := range s.ranges {
		if len(out) > 0 {
			last := &out[len(out)-1]
			if last.page.block == r.page.block && last.first+last.count == r.first &&
				last.instance == r.instance && last.instances == r.instances {
				last.count += r.count
				continue
			}
		}
		out = append(out, r)
	}
	s.ranges = out
}
