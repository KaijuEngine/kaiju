// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"errors"
	"slices"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/rendering/lighting"
)

type SurfaceGIMode uint8

const (
	SurfaceGIOff SurfaceGIMode = iota
	SurfaceGILive
	SurfaceGILookup   // Freeze the initial field to isolate receiver costs.
	SurfaceGIIndirect // Show reflected diffuse only on participating opaque materials.
)

// SurfaceGISettings opts one Vulkan view into diffuse lighting of
// fixed, opaque PBR geometry. Zero settings leave the feature off.
type SurfaceGISettings struct {
	// HardwareQueries prefers native Vulkan traversal when available.
	// The same scene and diffuse estimator remain available in software.
	HardwareQueries bool
	// DistanceFallback adds a six-lobe probe outside the final cascade.
	DistanceFallback                bool
	DenoisePasses, WarmupMultiplier int
	// Cascaded patch transport. Zero temporal length keeps Low's 64 samples
	// of frame history. The spatial filter never changes the temporal input.
	MultiBounce, SpatialFilter bool
	TemporalFrames             int
	// Cascades enables camera-centered grids with doubling cell widths.
	Cascades int
	// PatchSize selects the real-time world grid in world units. Directions
	// controls cosine samples per patch per frame. Zero retains legacy modes.
	PatchSize                matrix.Float
	ChartCheck               SurfaceChartCheck
	Mode                     SurfaceGIMode
	Subdivisions, Directions int
	// DonorCell is the world-space size of a direct-light reuse cell.
	// Zero evaluates every hit. AuditDonors also evaluates the exact control.
	DonorCell   matrix.Float
	AuditDonors bool
	// VertexLattice replaces the fragment directory search with hardware
	// interpolation on fixed subdivided triangles. Requires one placement
	// per mesh and a compatible opaque shader. Failure disables this view's GI.
	VertexLattice bool
	// Adaptive replaces Subdivisions with world-area levels shared across
	// coplanar charts. The cosine control requires VertexLattice and 32 directions.
	Adaptive bool
	// AreaSampling mixes facing surface samples with cosine directions.
	// This diagnostic requires Adaptive. Directions is the total per site.
	AreaSampling bool
	// RefinedSampling integrates geometric weights over nearby donor cells.
	// CompactDonors discards individual hit positions after sharing.
	// Both require AreaSampling. AuditDonors requires the dense control.
	RefinedSampling, CompactDonors bool
	// Orders enables finite diffuse transport on the refined compact field.
	// Zero retains the original first-bounce path. Valid depths are 1..16.
	// GuideOpenings clips rectangular proposals at opaque parallel strips.
	// TemporalPropagation reuses the previous unpadded field during small
	// light movements and settles to the full depth when movement stops.
	Orders                             int
	GuideOpenings, TemporalPropagation bool
}

// SurfaceCacheLow uses one diffuse bounce, temporal averaging and
// full-resolution reconstruction without a spatial patch filter.
func SurfaceCacheLow() SurfaceGISettings {
	return SurfaceGISettings{Mode: SurfaceGILive, PatchSize: .25, Directions: 2, Cascades: 4}
}

// SurfaceCacheMedium propagates the previous frame's incident lighting.
// The numerical defaults are Kaiju settings for the published preset.
func SurfaceCacheMedium() SurfaceGISettings {
	return SurfaceGISettings{Mode: SurfaceGILive, PatchSize: .125, Directions: 2, Cascades: 4, MultiBounce: true, SpatialFilter: true, TemporalFrames: 32}
}

// SurfaceCacheHigh and SurfaceCacheUltra implement the published quality
// ordering. Grid widths, history and sample counts are Kaiju defaults.
// Query selection is independent of quality.
func SurfaceCacheHigh() SurfaceGISettings {
	return SurfaceGISettings{Mode: SurfaceGILive, PatchSize: .09375, Directions: 4, Cascades: 5,
		MultiBounce: true, SpatialFilter: true, TemporalFrames: 16, DistanceFallback: true,
		DenoisePasses: 1, WarmupMultiplier: 2}
}

func SurfaceCacheUltra() SurfaceGISettings {
	return SurfaceGISettings{Mode: SurfaceGILive, PatchSize: .0625, Directions: 8, Cascades: 6,
		MultiBounce: true, SpatialFilter: true, TemporalFrames: 8, DistanceFallback: true,
		DenoisePasses: 3, WarmupMultiplier: 2}
}

type SurfaceGIStats struct {
	PatchReusedFaces, PatchRigidBytes                                int
	PatchDenoisePasses, PatchProbeRays                               int
	PatchHardware                                                    bool
	PatchSiteGroups                                                  uint32 // Specialized site dispatch, excluding probe and filter. Zero for the default kernel.
	PatchQueryFailure                                                string
	PatchNativeInputBytes, PatchNativeReusedFaces                    int
	PatchNativeBytes, PatchNativeScratchBytes                        int
	PatchNativeBuildNS                                               int64
	PatchFeedback, PatchFiltered                                     bool
	PatchCenter                                                      matrix.Vec3
	PatchHistoryCopies                                               int
	PatchInstances, PatchMeshes, PatchRefits                         int
	PatchRebuilt                                                     bool
	PatchBuildNS, PatchPrepareNS                                     int64
	PatchBVHBytes, PatchScratchBytes                                 int
	Faces, Sites, Lights, CPUBytes, GPUBytes, UploadedBytes, Skipped int
	Updates                                                          uint64
	Fallback                                                         string
	Donors                                                           int
	RelativeError                                                    float64
	Orders, FeedbackAge                                              int
	Restored                                                         bool
	// Applied identifies the profile used for this attempt, even on failure.
	// Explicit diagnostic settings outside the profile leave it zero.
	Applied lighting.SurfaceGI
	// SiteCount and SiteFailure are read from a completed frame slot only.
	SiteCount, SiteFailure uint32
	// CacheRejected counts unsupported low-resolution request pixels in
	// the same retired slot as SiteCount. CacheDrawBytes counts this frame's
	// mapped descriptor header writes in addition to UploadedBytes.
	CacheRejected, CacheDrawBytes uint32
}

// EnableSurfaceGIInputs retains UVs, lattice corner attributes and bounded
// texture tiles for subsequent uploads. Call before loading assets.
func (g *GPUDevice) EnableSurfaceGIInputs() {
	if g.surfaceInputs.Swap(true) {
		return
	}
	// The shared white material texture is also the shadow placeholder.
	// Its initial upload precedes the game's Launch hook. Decode the asset
	// on opt-in instead of reading back a GPU resource or assuming its color.
	if t := g.Painter.fallbackShadowMap; t != nil && t.rayImage == nil {
		if data, err := TexturePixelsFromAsset(g.Painter.caches.AssetDatabase(), t.Key); err == nil {
			g.captureRayTexture(t, &data, data.Width, data.Height)
			if t.rayImage != nil {
				t.rayImage.rawWrite = g.LogicalDevice.surfaceImages.watch(t.Image)
			}
		}
	}
}

func (v *RenderView) SetSurfaceGI(s SurfaceGISettings) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	if s.Mode != SurfaceGIOff {
		if s.Subdivisions == 0 {
			s.Subdivisions = 6
		}
		if s.Directions == 0 {
			s.Directions = 32
		}
	}
	if s != v.options.surfaceGI {
		v.options.surfaceGI = s
		v.invalidateSurfaceGIStatsLocked()
		v.options.temporalRevision++
	}
}

func (v *RenderView) invalidateSurfaceGIStatsLocked() {
	v.options.surfaceRevision++
	v.surfaceStats = SurfaceGIStats{}
}

// A captured frame can finish after another profile has been selected, even
// after switching away and back. Never let that frame replace current results.
func (v *RenderView) publishSurfaceGIStats(o *RenderViewOptions, stats SurfaceGIStats) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	if o.surfaceRevision != v.options.surfaceRevision {
		return
	}
	stats.Applied = lighting.SurfaceGI{}
	if g := o.Lighting.SurfaceGI; !o.UIIsolation && g.Enabled() && o.surfaceGI == profileSurfaceGI(g) {
		stats.Applied = g
	}
	v.surfaceStats = stats
}

func (v *RenderView) SurfaceGIStats() SurfaceGIStats {
	_, stats := v.SurfaceGIStatus()
	return stats
}

// SurfaceGIStatus reads the requested profile and latest result together.
func (v *RenderView) SurfaceGIStatus() (lighting.SurfaceGI, SurfaceGIStats) {
	v.mutex.RLock()
	defer v.mutex.RUnlock()
	return v.options.Lighting.SurfaceGI, v.surfaceStats
}

type surfaceMaterial struct {
	tint                matrix.Vec3
	metal               matrix.Float
	base, orm, emission *rayImage
	strength            matrix.Float
	cutoff, opacity     matrix.Float
}

type surfacePlacement struct {
	chart     chartPlacementKey
	source    *virtualMesh
	sourceKey string
	mesh      *skySurface
	model     matrix.Mat4
	material  surfaceMaterial
}

type surfaceSnapshotGI struct {
	objects []surfacePlacement
	skipped int
	failure string
}

type surfaceCapture struct {
	surfaceSnapshotGI
	last *surfaceSnapshotGI
}

func (c *surfaceCapture) begin() {
	clear(c.objects)
	c.surfaceSnapshotGI = surfaceSnapshotGI{objects: c.objects[:0]}
}

// The next simulation tick may start while a previous frame is rendering.
// Only immutable, camera-independent values cross that boundary.
func (c *surfaceCapture) snapshot() *surfaceSnapshotGI {
	if c.last == nil || c.skipped != c.last.skipped || c.failure != c.last.failure || !slices.Equal(c.objects, c.last.objects) {
		c.last = &surfaceSnapshotGI{slices.Clone(c.objects), c.skipped, c.failure}
	}
	return c.last
}

func (c *surfaceCapture) add(g *DrawInstanceGroup, lattice bool) {
	mat := g.MaterialInstance
	if g.destroyed || g.shadowCaster || mat == nil || g.Mesh == nil || g.EffectiveLayer() == RenderLayerUI {
		return
	}
	if !mat.shaderInfo.surfaceGI {
		if mat.IsLit {
			c.skipped += len(g.Instances)
		}
		return
	}
	for _, item := range g.Instances {
		b := item.Base()
		if b.destroyed || !b.isActive() {
			continue
		}
		if len(c.objects) >= 4096 || g.Mesh.sky == nil || g.Mesh.dynamic || item.SkinningHeader() != nil || g.static != nil && g.static.index != nil {
			c.failure = "surface GI requires ordinary fixed mesh instances within the placement limit"
			return
		}
		if lattice && (len(g.Instances) != 1 || g.static != nil || g.Mesh.virtual != nil ||
			!mat.shaderInfo.surfaceGIVertex || mat.PrepassMaterial.Value() != nil) {
			c.failure = "surface GI lattice needs one rigid ordinary instance, no depth prepass and a vertex receiver shader"
			return
		}
		m, ok := surfaceFactors(mat, item)
		if !ok {
			c.failure = "surface GI requires stock PBR factors and uploaded base and ORM tiles"
			return
		}
		model := b.model
		if b.transform != nil {
			model = matrix.Mat4Multiply(b.InitModel, b.transform.WorldMatrix())
		}
		c.objects = append(c.objects, surfacePlacement{mesh: g.Mesh.sky, model: model, material: m})
	}
}

// The Studio stock PBR graph exposes tint and metallic. Its sampler order
// differs from native PBR. Resolve by label rather than by graph node order.
func surfaceFactors(mat *Material, item DrawInstance) (surfaceMaterial, bool) {
	var m surfaceMaterial
	var color matrix.Color
	base, orm, emissive := 0, 2, 3
	switch s := item.(type) {
	case interface {
		RayPBRFactors() (matrix.Color, matrix.Vec4)
	}:
		var factors matrix.Vec4
		color, factors = s.RayPBRFactors()
		m.metal, m.strength = factors[0], factors[2]
		if mat.shaderInfo.Name == "pbr_masked" {
			m.cutoff, m.opacity = .5, matrix.Float(color[3])
		}
	case *PropertyDrawInstance:
		tint, _ := s.Property("tint")
		metallic, _ := s.Property("metallic")
		var ok bool
		if color, ok = tint.(matrix.Color); !ok {
			return m, false
		}
		metal, ok := metallic.(float32)
		if !ok {
			return m, false
		}
		m.metal = matrix.Float(metal)
		if value, found := s.Property("emissive"); found {
			scale, ok := value.(float32)
			if !ok {
				return m, false
			}
			m.strength = matrix.Float(scale)
		}
		base, orm, emissive = -1, -1, -1
		for i, name := range mat.shaderInfo.SamplerLabels {
			switch name {
			case "baseMap":
				base = i
			case "emissiveMap":
				emissive = i
			case "ormMap":
				orm = i
			}
		}
		if config := mat.SelectRoot().programConfig; config != nil {
			if config.pipeline == "pbr_masked.shaderpipeline" {
				m.cutoff = matrix.Float(config.alphaCutoff)
				if m.cutoff == 0 {
					m.cutoff = .5
				} // Legacy Studio programs.
				value, found := s.Property("opacity")
				alpha, valid := value.(float32)
				if !found || !valid {
					return m, false
				}
				m.opacity = matrix.Float(alpha)
			}
			for i, t := range config.textures {
				switch t.Label {
				case "baseMap":
					base = i
				case "emissiveMap":
					emissive = i
				case "ormMap":
					orm = i
				}
			}
		}
	default:
		return m, false
	}
	m.tint = matrix.Vec3{matrix.Float(color[0]), matrix.Float(color[1]), matrix.Float(color[2])}
	if base < 0 || orm < 0 || max(base, orm) >= len(mat.Textures) || mat.Textures[base] == nil || mat.Textures[orm] == nil {
		return m, false
	}
	if m.strength > 0 {
		if emissive < 0 || emissive >= len(mat.Textures) || mat.Textures[emissive] == nil || mat.Textures[emissive].rayImage == nil {
			return m, false
		}
		m.emission = mat.Textures[emissive].rayImage
	}
	m.base, m.orm = mat.Textures[base].rayImage, mat.Textures[orm].rayImage
	return m, m.base != nil && m.orm != nil
}

// Bilinear repeat in encoded texture space matches the stock PBR base map.
// Decode once, after filtering. Only used when visibility is rebuilt.
func surfaceTexel(img *rayImage, uv matrix.Vec2) matrix.Vec3 {
	axis := func(p matrix.Float, n int) (int, int, matrix.Float) {
		x := (p-matrix.Floor(p))*matrix.Float(n) - .5
		i := int(matrix.Floor(x))
		return (i + n) % n, (i + 1) % n, x - matrix.Float(i)
	}
	x, x1, u := axis(uv[0], img.width)
	y, y1, v := axis(uv[1], img.height)
	var rgb matrix.Vec3
	for channel := range rgb {
		get := func(i, j int) matrix.Float { return matrix.Float((img.pixels[j*img.width+i]>>(8*channel))&255) / 255 }
		rgb[channel] = (get(x, y)*(1-u)+get(x1, y)*u)*(1-v) + (get(x, y1)*(1-u)+get(x1, y1)*u)*v
	}
	return rgb
}

type surfaceDonor struct {
	// Offsets from white let unpainted legacy geometry retain unit tint.
	paint    [3]matrix.Vec3
	material surfaceMaterial
	uv       [3]matrix.Vec2
}

func (d *surfaceDonor) texCoord(u, v matrix.Float) matrix.Vec2 {
	return d.uv[0].Scale(1 - u - v).Add(d.uv[1].Scale(u)).Add(d.uv[2].Scale(v))
}

func (d *surfaceDonor) reflectance(u, v matrix.Float) matrix.Vec3 {
	uv := d.texCoord(u, v)
	rgb := surfaceTexel(d.material.base, uv)
	metal := min(1, max(0, d.material.metal*surfaceTexel(d.material.orm, uv)[2]))
	for k, x := range linearSurfaceColor(rgb) {
		paint := 1 + d.paint[0][k] + (d.paint[1][k]-d.paint[0][k])*u + (d.paint[2][k]-d.paint[0][k])*v
		rgb[k] = min(1, max(0, x*d.material.tint[k]*paint)) * .96 * (1 - metal)
	}
	return rgb
}

func (s *surfaceSnapshotGI) triangles() ([]incident.Triangle, []surfaceDonor, error) {
	if s.failure != "" {
		return nil, nil, errors.New(s.failure)
	}
	if s.skipped != 0 {
		return nil, nil, errors.New("missing surface GI shader on a lit draw")
	}
	count := 0
	for _, o := range s.objects {
		count += len(o.mesh.indices) / 3
		if len(o.mesh.rayUV) != len(o.mesh.points) {
			return nil, nil, errors.New("missing UVs, enable surface inputs before loading meshes")
		}
	}
	if count == 0 || count > 4096 {
		return nil, nil, errors.New("surface GI needs 1 to 4096 fixed triangles")
	}
	faces := make([]incident.Triangle, 0, count)
	donors := make([]surfaceDonor, 0, count)
	for _, o := range s.objects {
		placement := skyObject{model: o.model}
		for i := 0; i < len(o.mesh.indices); i += 3 {
			var t incident.Triangle
			d := surfaceDonor{material: o.material}
			for k, id := range o.mesh.indices[i : i+3] {
				t.P[k] = placement.point(o.mesh.points[id])
				d.uv[k] = o.mesh.rayUV[id]
				if len(o.mesh.corners) == len(o.mesh.points) {
					c := o.mesh.corners[id].color
					d.paint[k] = matrix.Vec3{matrix.Float(c[0]) - 1, matrix.Float(c[1]) - 1, matrix.Float(c[2]) - 1}
				}
			}
			faces = append(faces, t)
			donors = append(donors, d)
		}
	}
	return faces, donors, nil
}

func linearSurfaceColor(rgb matrix.Vec3) matrix.Vec3 {
	for k, x := range rgb {
		if x <= .04045 {
			x /= 12.92
		} else {
			x = matrix.Pow((x+.055)/1.055, 2.4)
		}
		rgb[k] = x
	}
	return rgb
}

func (d *surfaceDonor) emitted(u, v matrix.Float) matrix.Vec3 {
	if d.material.emission == nil {
		return matrix.Vec3{}
	}
	return linearSurfaceColor(surfaceTexel(d.material.emission, d.texCoord(u, v))).Scale(d.material.strength)
}
