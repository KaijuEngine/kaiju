// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"encoding/binary"
	"errors"
	"reflect"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/charts"
	"kaijuengine.com/rendering/gpu_types"
)

// SurfaceChartCheck selects the surface representation or diagnostic.
// The separate control colors test placement identity without a light bake.
type SurfaceChartCheck uint8

const (
	SurfaceChartOff SurfaceChartCheck = iota
	SurfaceChartZero
	SurfaceChartPlacement
	SurfaceChartReference // frozen accuracy diagnostic, excluded from performance trials
	SurfaceChartComputeZero
	SurfaceChartComputePlacement
	SurfaceChartVisible         // Guarded visible receivers. Live traces world hits, lookup supplies zero incident light.
	SurfaceChartRequests        // Request stable original-triangle bins from current depth winners.
	SurfaceChartFiltered        // Packet transport with guarded interpolation across certified planar edges.
	SurfaceChartCache           // Low-resolution requests with persistent, contact-split world addresses.
	SurfaceChartCacheFrozen     // Same reader with nonzero diagnostic values.
	SurfaceChartCacheVertex     // Cost diagnostic only. Keep demand and draw mapping, disable fragment lookup.
	SurfaceChartCacheDirect     // Cost diagnostic only. Read the root texel with all splits forced to zero.
	SurfaceChartTransfer        // Current first bounce or a mapped zero control in lookup mode.
	SurfaceChartTransferFrozen  // Fixed nonzero placement markers on the same supported taps.
	SurfaceChartVariable        // Live variable-width transfer over one-sided surface domains.
	SurfaceChartQuadrature      // Relight real first hits over one-sided surface domains.
	SurfaceChartShared          // Material-independent transfer with shared surface averages.
	SurfaceChartDevice          // Fixed sparse rows with graphics-queue lamp visibility and gather.
	SurfaceChartPieces          // One private filtered patch per convex region.
	SurfaceChartPiecesZero      // The same addressing, with a black atlas.
	SurfaceChartExposed         // Windows live, omit certified buried pieces with an exterior view guard.
	SurfaceChartPackets         // Projected four-stratum exchange, prepared or runtime.
	SurfaceChartCompressed      // Lossless 128-term packet rows, prepared or runtime.
	SurfaceChartExposedZero     // Guarded private patches with black incident light.
	SurfaceChartBinsZero        // Reduced contact cuts on the same black atlas.
	SurfaceChartRelayZero       // Resolve the same contact cuts at the opaque depth winner.
	SurfaceChartIntervals       // Current CPU lighting over visible donor intervals.
	SurfaceChartTile            // Same lighting via the opaque color input.
	SurfaceChartDeviceIntervals // Direct interval reduction on the desktop graphics queue.
	SurfaceChartTilePages       // Compact CPU batches and the same local color reader.
	SurfaceChartFlux            // Swept contacts and mass-refined device intervals.
	SurfaceChartTileDemand      // Relight visible receiver footprints, retain every donor.
	SurfaceChartBands           // Private samples inside certified contact intervals.
)

func (c SurfaceChartCheck) tileInput() bool {
	return c == SurfaceChartTile || c == SurfaceChartTilePages || c == SurfaceChartTileDemand
}

func (c SurfaceChartCheck) usesPieces() bool {
	return c == SurfaceChartPieces || c == SurfaceChartPiecesZero || c.guardedPieces()
}

func (c SurfaceChartCheck) guardedPieces() bool {
	return c == SurfaceChartExposed || c == SurfaceChartPackets || c == SurfaceChartCompressed || c == SurfaceChartExposedZero || c == SurfaceChartBinsZero || c == SurfaceChartRelayZero || c == SurfaceChartIntervals || c.tileInput() || c == SurfaceChartDeviceIntervals || c == SurfaceChartFlux || c == SurfaceChartBands
}

func (c SurfaceChartCheck) usesTransfer() bool {
	return c == SurfaceChartTransfer || c == SurfaceChartTransferFrozen || c == SurfaceChartVariable || c == SurfaceChartQuadrature || c == SurfaceChartShared || c == SurfaceChartDevice || c.usesPieces()
}

func (c SurfaceChartCheck) usesCache() bool {
	return c == SurfaceChartCache || c == SurfaceChartCacheFrozen || c == SurfaceChartCacheVertex || c == SurfaceChartCacheDirect
}

func (c SurfaceChartCheck) usesVisible() bool {
	return c == SurfaceChartVisible || c == SurfaceChartRequests || c == SurfaceChartFiltered || c.usesCache()
}

const (
	chartWidth  = 512
	chartHeight = 256
	chartTag    = 0x43485254
	pieceTag    = 0x50434531
	relayTag    = 0x524c5931
	tileTag     = 0x54494c31
)

type chartPlacementKey struct {
	group *DrawInstanceViewState
	item  *ShaderDataBase
}

type chartDraw struct {
	mesh                       *skySurface
	offset, capacity, vertices int
	// Word offset of the provoking vertex table in the surface cache.
	cacheCorners int
	// Nonzero only for an index-only replacement over the original VBO.
	cacheSuffixEpoch uint64
	bases            map[*ShaderDataBase]uint32
	seen             map[uint32]bool
	offsets          []uint32
	// Only meshes needing splits use a second geometry allocation.
	replacement  *geometryBlock
	first, count uint32
}

func (state *DrawInstanceViewState) originalMesh(mesh *Mesh) *Mesh {
	if state.geometry.original != nil {
		return state.geometry.original
	}
	return mesh
}

type chartGPU struct {
	pieces       bool
	indirectOnly bool
	relayShape   uint32 // extent for storage, 1 for tile, 0 for direct lookup
	relayStart   int    // descriptor-independent end of the address table, in bytes
	draws        map[*DrawInstanceViewState]*chartDraw
	addresses    *geometryBlock
	meshes       []*geometryBlock
	stride       int  // bytes of fenced headers per frame
	fixed        bool // immutable canonical headers after all fenced headers
}

// The tile and storage relays use the mode word for a different purpose.
// Only the direct interval readers have an indirect-only material response.
func (c SurfaceChartCheck) supportsIntervalDiagnostic() bool {
	return c == SurfaceChartDeviceIntervals || c == SurfaceChartFlux || c == SurfaceChartBands
}

func (a *chartGPU) lookupMode() uint32 {
	if a.indirectOnly {
		return uint32(SurfaceGIIndirect)
	}
	return uint32(SurfaceGILookup)
}

func (g *GPUDevice) EnableSurfaceChartInputs() {
	g.chartInputs.Store(true)
	g.EnableSurfaceGIInputs()
}

// Even a fully culled or unlit wall can block light. Validate active
// instances here, before render-thread visibility filtering, then verify
// their loaded shader modules in orderDraws. This path cannot yet supply
// faithful donor data for arbitrary unlit programs.
func (c *surfaceCapture) addVisible(group *DrawInstanceGroup, view *RenderView) {
	if group.destroyed || group.shadowCaster || group.EffectiveLayer() == RenderLayerUI {
		return
	}
	if group.Mesh == nil || group.MaterialInstance == nil || !group.MaterialInstance.shaderInfo.surfaceGI {
		for _, item := range group.Instances {
			if b := item.Base(); !b.destroyed && b.isActive() {
				c.failure = "unsupported opaque blocker in visible surface scene"
				return
			}
		}
		return
	}
	c.addCharts(group, view)
}

func (c *surfaceCapture) addCharts(group *DrawInstanceGroup, view *RenderView) {
	n := len(c.objects)
	c.add(group, false)
	if c.failure != "" || len(c.objects) == n {
		return
	}
	if group.Mesh.virtual != nil && (view == nil || view.GeometryView() != GeometryOriginal) {
		c.failure = "surface charts require original geometry for virtual meshes"
		return
	}
	if !group.MaterialInstance.shaderInfo.surfaceGIAtlas || group.static != nil || group.MaterialInstance.PrepassMaterial.Value() != nil {
		c.failure = "surface charts require ordinary static PBR geometry with atlas shaders"
		return
	}
	state := group.viewStateForView(view)
	for _, inst := range group.Instances {
		b := inst.Base()
		if b.destroyed || !b.isActive() {
			continue
		}
		c.objects[n].chart = chartPlacementKey{state, b}
		if group.Mesh.virtual != nil {
			c.objects[n].source = group.Mesh.virtual
			c.objects[n].sourceKey = group.Mesh.key
		}
		n++
	}
}

func (s *surfaceGPU) prepareChartData(g *GPUDevice, allocate surfaceBlockAllocator) error {
	if s.scene == nil || len(s.scene.objects) == 0 || len(s.scene.objects) > 4096 {
		return errors.New("missing surface chart capture")
	}
	if s.scene.failure != "" {
		return errors.New(s.scene.failure)
	}
	transfer := s.settings.ChartCheck.usesTransfer()
	check := s.settings.ChartCheck
	lookup := s.settings.Mode == SurfaceGILookup && (check == SurfaceChartTransfer || check == SurfaceChartTransferFrozen || check >= SurfaceChartZero && check <= SurfaceChartComputePlacement)
	lookup = lookup || s.settings.Mode == SurfaceGILookup && (check == SurfaceChartPiecesZero || check == SurfaceChartExposedZero || check == SurfaceChartBinsZero || check == SurfaceChartRelayZero)
	live := s.settings.Mode == SurfaceGILive && transfer && check != SurfaceChartTransferFrozen && check != SurfaceChartPiecesZero && check != SurfaceChartExposedZero && check != SurfaceChartBinsZero && check != SurfaceChartRelayZero
	live = live || s.settings.Mode == SurfaceGIIndirect && check.supportsIntervalDiagnostic()
	if s.scene.skipped != 0 || s.settings.VertexLattice || !(lookup || live) {
		return errors.New("invalid surface chart comparison")
	}
	parts := make([]charts.Placement, len(s.scene.objects))
	surfaces := make([]*skySurface, len(parts))
	ids := make([]uint32, len(parts))
	meshes := make(map[*skySurface]uint32)
	// Account for per-upload receiver attributes on both proxies and
	// sources once. The baseline owns the positions and index lists.
	captured := make(map[*skySurface]bool)
	charge := func(m *skySurface) {
		if m == nil || captured[m] {
			return
		}
		captured[m] = true
		s.stats.CPUBytes += cap(m.chartVertices)*geometryStride +
			cap(m.rayUV)*int(unsafe.Sizeof(matrix.Vec2{})) +
			cap(m.corners)*int(unsafe.Sizeof(surfaceCorner{}))
	}
	vertices, faces := 0, 0
	for i, o := range s.scene.objects {
		m := o.mesh
		charge(m)
		if o.source != nil {
			original := o.source.prepareOriginal(g, o.sourceKey)
			if original == nil || original.sky == nil || len(original.sky.indices) != 3*o.source.sourceTriangles {
				return errors.New("missing original surface chart geometry")
			}
			m = original.sky
			charge(m)
		}
		surfaces[i] = m
		if m == nil || len(m.indices)%3 != 0 || len(m.indices)/3 > 65536-faces || len(m.points) > 3*65536-vertices || o.chart.group == nil || o.chart.item == nil {
			return errors.New("invalid surface chart mesh or capacity")
		}
		vertices += len(m.points)
		faces += len(m.indices) / 3
		if _, known := meshes[m]; !known {
			meshes[m] = uint32(len(meshes))
		}
		ids[i] = meshes[m]
		p := make([]matrix.Vec3, len(m.points))
		transform := skyObject{model: o.model}
		for j, q := range m.points {
			p[j] = transform.point(q)
		}
		parts[i] = charts.Placement{Positions: p, Indices: m.indices}
	}
	if check.usesPieces() {
		return s.preparePieces(g, parts, surfaces, faces, allocate)
	}
	width, height := chartWidth, chartHeight
	if transfer {
		width, height = 256, 128
	}
	l, err := charts.BuildCompact(parts, width, height, 4)
	if transfer && err != nil {
		// Keep a hard world-wide budget independent of the current view.
		height = 256
		l, err = charts.BuildCompact(parts, width, height, 2)
	}
	if err != nil {
		return err
	}
	stream, err := charts.Prepare(parts, ids, l, width, height)
	if err != nil {
		return err
	}
	// Report the larger simultaneous geometry-build or publication payload.
	// Map capacity is estimated. Driver and retired allocations, texture
	// copies and renderer map buckets must be measured separately.
	mem := stream.Memory(parts, ids, l, width, height)
	compute := s.settings.ChartCheck == SurfaceChartComputeZero || s.settings.ChartCheck == SurfaceChartComputePlacement
	payload := width * height * 8
	if compute {
		payload = chartWidth*chartHeight*4 + len(parts)*16
	}
	s.stats.CPUBytes += max(mem.PeakEstimate(), mem.PreparedEstimate()+payload) +
		len(surfaces)*int(unsafe.Sizeof(surfaces[0]))
	a := &chartGPU{draws: make(map[*DrawInstanceViewState]*chartDraw)}
	s.chart = a
	alignment := max(4, int(g.PhysicalDevice.Properties.Limits.MinStorageBufferOffsetAlignment))
	if alignment > 4096 || alignment&(alignment-1) != 0 {
		return errors.New("invalid storage alignment")
	}
	cache := make(map[*skySurface]*chartDraw)
	ordered := make([]*chartDraw, 0, len(parts))
	for i, o := range s.scene.objects {
		key := o.chart
		d := a.draws[key.group]
		if d == nil {
			m := surfaces[i]
			remap := stream.Meshes[ids[i]]
			d = &chartDraw{mesh: m, bases: make(map[*ShaderDataBase]uint32), vertices: len(remap.Sources), count: uint32(len(remap.Indices))}
			if source := cache[m]; source != nil {
				d.replacement, d.first = source.replacement, source.first
			} else if d.vertices != len(m.points) {
				if len(m.chartVertices) != len(m.points) && len(m.chartSource) != len(m.points) {
					return errors.New("surface chart seam requires captured originals")
				}
				size := d.vertices*geometryStride + 4*len(remap.Indices)
				dst := allocate(g, size, gpu_types.BufferUsageVertexBufferBit|gpu_types.BufferUsageIndexBufferBit)
				if dst == nil {
					return errors.New("surface chart seam buffer allocation failed")
				}
				a.meshes = append(a.meshes, dst)
				d.replacement = dst
				d.first = uint32(d.vertices * geometryStride / 4)
				v := unsafe.Slice((*gpuVertex)(unsafe.Pointer(&dst.mapped[0])), d.vertices)
				for j, id := range remap.Sources {
					if len(m.chartSource) == len(m.points) {
						copyGPUVertices(v[j:j+1], m.chartSource[id:id+1])
					} else {
						v[j] = m.chartVertices[id]
					}
				}
				copy(unsafe.Slice((*uint32)(unsafe.Pointer(&dst.mapped[d.first*4])), len(remap.Indices)), remap.Indices)
				s.stats.GPUBytes += size
				s.stats.UploadedBytes += size
			}
			cache[m] = d
			ordered = append(ordered, d)
			a.draws[key.group] = d
		}
		if _, found := d.bases[key.item]; found || d.mesh != surfaces[i] {
			return errors.New("ambiguous surface chart instance")
		}
		d.bases[key.item] = stream.Bases[i]
		d.capacity++
	}
	for _, d := range ordered {
		d.offset = a.stride
		a.stride += (4*(4+d.capacity) + alignment - 1) & ^(alignment - 1)
	}
	start := maxFramesInFlight * a.stride
	a.fixed = g.stationary.enabled
	if a.fixed {
		start += a.stride
	}
	size := start + 4*len(stream.Words)
	if size > 4<<20 {
		return errors.New("surface chart address budget exceeded")
	}
	a.addresses = allocate(g, size, gpu_types.BufferUsageStorageBufferBit)
	if a.addresses == nil {
		return errors.New("surface chart address buffer allocation failed")
	}
	if a.fixed {
		// Keep the entire descriptor-visible suffix immutable. Even specialized
		// shaders that inspect the array length or arbitrary header words must
		// see identical bytes and offsets on every frame in flight.
		clear(a.addresses.mapped[start-a.stride : start])
		for _, o := range s.scene.objects {
			d := a.draws[o.chart.group]
			offset := start - a.stride + d.offset
			row := unsafe.Slice((*uint32)(unsafe.Pointer(&a.addresses.mapped[offset])), 4+d.capacity)
			row[0], row[2], row[3] = uint32(SurfaceGILookup), chartTag, uint32(d.vertices)
			row[4+row[1]] = uint32((start-offset)/4) + d.bases[o.chart.item]
			row[1]++
		}
		s.stats.UploadedBytes += a.stride
	}
	copy(unsafe.Slice((*uint32)(unsafe.Pointer(&a.addresses.mapped[start])), len(stream.Words)), stream.Words)
	s.stats.GPUBytes += size
	s.stats.UploadedBytes += size - start
	s.stats.Faces = faces
	if transfer {
		return s.buildTransfer(g, parts, surfaces, l, width, height, allocate)
	}
	var pixels []byte
	var jobs *chartPublication
	if compute {
		jobs = &chartPublication{indices: make([]uint32, chartWidth*chartHeight), values: make([][4]float32, len(parts))}
	} else {
		pixels = make([]byte, payload)
	}
	face := 0
	for i, m := range parts {
		end := face + len(m.Indices)/3
		last := uint32(0)
		if end < len(l.FaceChart) {
			last = l.FaceChart[end]
		}
		// The first face in the next placement always starts a new chart.
		if end == len(l.FaceChart) {
			last = uint32(len(l.Charts))
		}
		for _, c := range l.Charts[l.FaceChart[face]:last] {
			s.stats.Sites += c.Width * c.Height
			if jobs != nil {
				if s.settings.ChartCheck == SurfaceChartComputePlacement {
					jobs.values[i][i%3] = .25
					jobs.values[i][3] = 1
				}
				for y := c.Y; y < c.Y+c.Height; y++ {
					for x := c.X; x < c.X+c.Width; x++ {
						jobs.indices[y*chartWidth+x] = uint32(i + 1)
					}
				}
				continue
			}
			if s.settings.ChartCheck != SurfaceChartPlacement {
				continue
			}
			for y := c.Y; y < c.Y+c.Height; y++ {
				for x := c.X; x < c.X+c.Width; x++ {
					p := pixels[(y*chartWidth+x)*8:]
					binary.LittleEndian.PutUint16(p[2*(i%3):], 0x3400) // linear 0.25
					binary.LittleEndian.PutUint16(p[6:], 0x3c00)
				}
			}
		}
		face = end
	}
	if s.settings.ChartCheck == SurfaceChartReference {
		if err := s.fillReference(parts, surfaces, l, pixels); err != nil {
			return err
		}
	}
	id, peak, err := g.uploadChartTexture(chartWidth, chartHeight, pixels, jobs)
	if err != nil {
		return err
	}
	s.chartTexture = id
	s.stats.GPUBytes += peak
	if jobs == nil {
		s.stats.UploadedBytes += len(pixels)
	} else {
		s.stats.UploadedBytes += jobs.bytes()
	}
	s.stats.Updates = 1
	return nil
}

// Update just the captured instance order in the current fenced slot. The
// descriptor begins at this header. Vertex addresses are relative to it.
func (a *chartGPU) bind(state *DrawInstanceViewState, mesh *skySurface, frame int) (*chartDraw, int, bool) {
	if a == nil || state == nil || mesh == nil || a.addresses == nil || a.addresses.capacity != len(a.addresses.mapped) || a.stride <= 0 || a.stride > len(a.addresses.mapped)/maxFramesInFlight || a.stride%4 != 0 {
		return nil, 0, false
	}
	d := a.draws[state]
	if d == nil || d.mesh != mesh || frame < 0 || frame >= maxFramesInFlight || len(state.visible) != state.visibleCount || state.visibleCount <= 0 || state.visibleCount > d.capacity {
		return nil, 0, false
	}
	if d.offset < 0 || d.offset%4 != 0 || d.offset > a.stride || d.capacity > 4096 || 4*(4+d.capacity) > a.stride-d.offset || d.vertices <= 0 || d.vertices > 3*65536 {
		return nil, 0, false
	}
	offset := frame*a.stride + d.offset
	start := a.stride * maxFramesInFlight
	if a.fixed {
		start += a.stride
		if start > len(a.addresses.mapped) {
			return nil, 0, false
		}
	}
	end := len(a.addresses.mapped)
	if a.relayShape != 0 {
		if a.relayStart < start || a.relayStart > end {
			return nil, 0, false
		}
		end = a.relayStart
	}
	remaining := (end - start) / 4
	required, tag := 4*d.vertices, uint32(chartTag)
	if a.pieces {
		if !d.pieceMeshCurrent(mesh) {
			return nil, 0, false
		}
		required, tag = 1+d.vertices, pieceTag
	}
	if d.offsets == nil {
		d.offsets = make([]uint32, d.capacity)
		if d.capacity > 1 {
			d.seen = make(map[uint32]bool, d.capacity)
		}
	}
	clear(d.seen)
	for i, v := range state.visible {
		if v == nil || (reflect.ValueOf(v).Kind() == reflect.Pointer && reflect.ValueOf(v).IsNil()) {
			return nil, 0, false
		}
		base, ok := d.bases[v.Base()]
		if !ok || d.seen[base] || int64(base)+int64(required) > int64(remaining) {
			return nil, 0, false
		}
		if d.capacity > 1 {
			d.seen[base] = true
		}
		d.offsets[i] = uint32((start-offset)/4) + base
	}
	if a.fixed && a.relayShape == 0 && state.visibleCount == d.capacity {
		canonical := start - a.stride + d.offset
		row := unsafe.Slice((*uint32)(unsafe.Pointer(&a.addresses.mapped[canonical])), 4+d.capacity)
		same := true
		for i, v := range d.offsets[:state.visibleCount] {
			if v != row[4+i]+uint32((canonical-offset)/4) {
				same = false
				break
			}
		}
		if same {
			return d, canonical, true
		}
	}
	row := unsafe.Slice((*uint32)(unsafe.Pointer(&a.addresses.mapped[offset])), 4+d.capacity)
	row[0], row[1], row[2], row[3] = a.lookupMode(), uint32(state.visibleCount), tag, uint32(d.vertices)
	if a.relayShape != 0 {
		// Only activate a fenced row after checking the entire opaque stream.
		row[0], row[2] = 0, a.incidentTag()
	}
	copy(row[4:], d.offsets[:state.visibleCount])
	return d, offset, true
}
