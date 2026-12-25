//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"errors"
	"fmt"
	"math"
	"os"
	"runtime"
	"time"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/charts"
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/rendering/gpu_types"
)

func (d *chartDraw) pieceMeshCurrent(m *skySurface) bool {
	return d.cacheSuffixEpoch == 0 || d.cacheSuffixEpoch == m.cacheSuffixEpoch
}

// Use the submitted matrices, including any subpixel projection shift.
// Projection * view is the transform checked by the rigid shader proof.
// Vulkan clips at z=0, so for the standard perspective matrix the near
// distance is P[14]/P[10], not the camera's nominal near setting.
func (t *surfaceTransfer) exteriorSafe(u *GlobalShaderData, src *SurfaceSources) bool {
	if t == nil || t.exterior == nil || u == nil || u.CameraPosition[3] != 0 || src == nil || src.failure != "" || src.count < 0 || src.count > 1 {
		return false
	}
	var lights [1]matrix.Vec3
	if src.count == 1 {
		if src.values[0].Kind != incident.PointSource {
			return false
		}
		lights[0] = src.values[0].Position
	}
	v, p := u.View, u.Projection
	if v[3] != 0 || v[7] != 0 || v[11] != 0 || v[15] != 1 || !(p[0] > 0 && p[5] < 0 && p[10] <= -1 && p[11] == -1 && p[14] < 0) {
		return false
	}
	for i := range p {
		if !(v[i] >= -1e6 && v[i] <= 1e6 && p[i] >= -1e6 && p[i] <= 1e6) {
			return false
		}
		if i != 0 && i != 5 && i != 8 && i != 9 && i != 10 && i != 11 && i != 14 && p[i] != 0 {
			return false
		}
	}
	axis := func(i int) matrix.Vec3T[float64] {
		return matrix.Vec3T[float64]{float64(v[i]), float64(v[i+4]), float64(v[i+8])}
	}
	x, y, z := axis(0), axis(1), axis(2)
	det := x.Dot(y.Cross(z))
	if !(math.Abs(det) > 1e-10) {
		return false
	}
	right, up, back := y.Cross(z).Scale(1/det), z.Cross(x).Scale(1/det), x.Cross(y).Scale(1/det)
	eye := right.Scale(-float64(v[12])).Add(up.Scale(-float64(v[13]))).Add(back.Scale(-float64(v[14])))
	depth := float64(p[14]) / float64(p[10])
	var near [4]matrix.Vec3
	for i := range near {
		sx := (float64(2*(i%2)-1) + float64(p[8])) / float64(p[0])
		sy := (float64(2*(i/2)-1) + float64(p[9])) / float64(p[5])
		q := eye.Add(right.Scale(sx).Add(up.Scale(sy)).Subtract(back).Scale(depth))
		near[i] = matrix.NewVec3(q[0], q[1], q[2])
	}
	return t.exterior.ExteriorSafe(matrix.NewVec3(eye[0], eye[1], eye[2]), near, lights[:src.count])
}

// Each placement starts with an offset and a local face ID per vertex.
// Only the original first corner provokes the flat frame. Use relative
// addresses throughout so every culled draw can bind its own fenced header.
func writePieceTables(dst []uint32, atlas *charts.PieceAtlas) error {
	r := &atlas.Regions
	nodes := 12 * len(r.Roots)
	rects := nodes + len(r.Nodes)
	if len(atlas.Axes) != len(r.Roots) || len(dst) != rects+3*len(atlas.Rects) ||
		len(r.Nodes)%5 != 0 || len(atlas.Rects) != len(r.Faces) {
		return errors.New("invalid surface piece table")
	}
	put := func(offset int, v matrix.Vec3) {
		for k, x := range v {
			dst[offset+k] = math.Float32bits(float32(x))
		}
	}
	for i, axis := range atlas.Axes {
		at := i * 12
		put(at, axis.Origin)
		put(at+4, axis.U)
		put(at+8, axis.V)
		dst[at+3], dst[at+7], dst[at+11] = r.Roots[i], uint32(nodes-at), uint32(rects-at)
	}
	copy(dst[nodes:], r.Nodes)
	hasBurial := atlas.ExteriorBytes() > 0
	for i, p := range atlas.Rects {
		at := rects + 3*i
		if hasBurial && p == (charts.PieceRect{}) {
			// The private reader rejects size zero before sampling.
			clear(dst[at : at+3])
			continue
		}
		if p.X < 0 || p.Y < 0 || p.W < 1 || p.H < 1 || p.X+p.W > atlas.Width || p.Y+p.H > atlas.Height ||
			p.U < math.MinInt16 || p.U > math.MaxInt16 || p.V < math.MinInt16 || p.V > math.MaxInt16 {
			return errors.New("invalid surface piece rectangle")
		}
		dst[at], dst[at+1] = uint32(p.X)|uint32(p.Y)<<16, uint32(p.W)|uint32(p.H)<<16
		dst[at+2] = uint32(uint16(p.U)) | uint32(uint16(p.V))<<16
	}
	return nil
}

// The centre trial adds the original triangle and three certified strips
// to the per-face contact directory. No per-view upload or extra taps.
var rasterCentreOption string

const centreHeaderWords = 26

type centreHeader [centreHeaderWords - 4]uint32

func centreHeaders(parts []charts.Placement, n int) ([]centreHeader, error) {
	if n < 1 || n > 1000000/(4*centreHeaderWords) {
		return nil, errors.New("raster centre budget")
	}
	layout, err := charts.BuildCompact(parts, 512, 256, 4)
	if err != nil {
		return nil, err
	}
	edges, err := charts.RasterEdges(parts, layout)
	if err != nil {
		return nil, err
	}
	if len(edges) != n {
		return nil, errors.New("invalid raster edge count")
	}
	out := make([]centreHeader, n)
	i := 0
	for _, p := range parts {
		for j := 0; j < len(p.Indices); j += 3 {
			h := &out[i]
			h[0] = 0x43454e31
			for k := range 3 {
				v := p.Positions[p.Indices[j+k]]
				for d, x := range v {
					h[1+k*3+d] = math.Float32bits(float32(x))
				}
				e := edges[i][k]
				if e.Step == 0 {
					continue
				}
				if e.Axis < 0 || e.Axis >= 3 || e.Along < 0 || e.Along >= 3 || e.Axis == e.Along || !(e.Low < e.High) || matrix.Abs(e.Step) != .00025 {
					return nil, errors.New("invalid raster edge")
				}
				at := 10 + 4*k
				h[at] = uint32(e.Axis | e.Along<<2)
				if e.Step > 0 {
					h[at] |= 16
				}
				for d, x := range [...]matrix.Float{e.Bound, e.Low, e.High} {
					h[at+1+d] = math.Float32bits(float32(x))
				}
			}
			i++
		}
	}
	return out, nil
}

// Legacy readers see an unknown root and never chase its offset.
func writeBandTables(base, extra []uint32, a *charts.PieceAtlas, centres []centreHeader) error {
	n := len(a.Regions.Roots)
	stride := 4
	if len(centres) > 0 {
		if len(centres) != n {
			return errors.New("invalid raster header count")
		}
		stride = centreHeaderWords
	}
	if n == 0 || len(base) < 12*n || len(extra) != stride*n+a.BandWords() || len(extra) < 6*n {
		return errors.New("invalid contact directory")
	}
	packed := extra[stride*n:]
	if err := a.PackBands(packed); err != nil {
		return err
	}
	for i := range n {
		count, start := int(packed[2*i]), int(packed[2*i+1])
		if count == 0 && len(centres) == 0 {
			continue
		}
		if count > 64 || start < 2*n || start > len(packed)-16*count {
			return errors.New("invalid contact interval span")
		}
		at := i * 12
		h := extra[i*stride:][:stride]
		if len(centres) > 0 {
			copy(h[4:], centres[i][:])
		}
		h[0], h[1] = base[at+3], base[at+7]
		h[2], h[3] = uint32(count), uint32(stride*n+start-i*stride)
		base[at+3] = ^uint32(0)
		base[at+7] = 0x40000000 | uint32(len(base)+i*stride-at)
	}
	return nil
}

func (s *surfaceGPU) pieceAddresses(g *GPUDevice, meshes []*skySurface, atlas *charts.PieceAtlas, centres []centreHeader, allocate surfaceBlockAllocator) error {
	alignment := max(4, int(g.PhysicalDevice.Properties.Limits.MinStorageBufferOffsetAlignment))
	if alignment > 4096 || alignment&(alignment-1) != 0 {
		return errors.New("invalid piece storage alignment")
	}
	a := &chartGPU{draws: make(map[*DrawInstanceViewState]*chartDraw), pieces: true, fixed: g.stationary.enabled}
	a.indirectOnly = s.settings.Mode == SurfaceGIIndirect
	s.chart = a
	var c cacheDirectory
	// On any failure keep all partially allocated blocks reachable for retirement.
	defer func() { a.meshes = c.meshes }()
	type geometry struct {
		d   *chartDraw
		ids []uint32
	}
	geometryFor := make(map[*skySurface]geometry)
	ordered := make([]*chartDraw, 0, len(meshes))
	prefix := 0
	for i, o := range s.scene.objects {
		k, m := o.chart, meshes[i]
		d := a.draws[k.group]
		if d == nil {
			d = &chartDraw{mesh: m, count: uint32(len(m.indices)), bases: make(map[*ShaderDataBase]uint32)}
			if v, ok := geometryFor[m]; ok {
				d.replacement, d.first, d.cacheSuffixEpoch, d.vertices = v.d.replacement, v.d.first, v.d.cacheSuffixEpoch, len(v.ids)
			} else {
				ids, err := c.geometry(g, m, d)
				if err != nil {
					return err
				}
				d.vertices = len(ids)
				geometryFor[m] = geometry{d, ids}
				if d.replacement != nil {
					if surfacePeakEnabled {
						surfacePeakMesh(g, d.replacement)
					}
					s.stats.GPUBytes += d.replacement.capacity
					s.stats.UploadedBytes += d.replacement.capacity
				}
				s.stats.CPUBytes += 4 * cap(ids)
			}
			a.draws[k.group] = d
			ordered = append(ordered, d)
		}
		if _, ok := d.bases[k.item]; ok || d.mesh != m || d.vertices > 3*65536 {
			return errors.New("inconsistent piece placement")
		}
		d.bases[k.item] = uint32(prefix)
		prefix += 1 + d.vertices
		d.capacity++
	}
	for _, d := range ordered {
		d.offset = a.stride
		a.stride += (4*(4+d.capacity) + alignment - 1) &^ (alignment - 1)
	}
	start := maxFramesInFlight * a.stride
	if a.fixed {
		start += a.stride
	}
	words := prefix + 12*len(atlas.Regions.Roots) + len(atlas.Regions.Nodes) + 3*len(atlas.Rects)
	ordinary := words
	words += atlas.FanWords()
	bandStart := words
	if s.settings.ChartCheck == SurfaceChartBands {
		extra := 4*len(atlas.Regions.Roots) + atlas.BandWords() + (centreHeaderWords-4)*len(centres)
		if extra < 0 || extra > 250000 {
			return errors.New("contact band address capacity")
		}
		words += extra
	}
	relay := s.settings.ChartCheck == SurfaceChartRelayZero
	tile := s.settings.ChartCheck.tileInput()
	bins := relay || s.settings.ChartCheck == SurfaceChartBinsZero
	if bins {
		n, err := atlas.PackBins(nil, 3<<20)
		if err != nil {
			return err
		}
		words = prefix + n
	}
	size := start + 4*words
	if size > 12<<20 || uint32(size) > g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange {
		return errors.New("piece address budget exceeded")
	}
	payload := size
	if tile {
		if !a.fixed || !opaqueDepthRequested || !opaqueTileRequested {
			return errors.New("tile incident requires opaque depth and reuse")
		}
		a.relayShape, a.relayStart = 1, payload
	}
	if relay {
		w, h := int(g.LogicalDevice.SwapChain.Extent.Width()), int(g.LogicalDevice.SwapChain.Extent.Height())
		if !a.fixed || !opaqueDepthRequested || !g.PhysicalDevice.Features.FragmentStoresAndAtomics || w < 1 || h < 1 || w > 65535 || h > 65535 || w > (1<<20)/h {
			return errors.New("unsupported depth winner relay")
		}
		a.relayShape = uint32(w) | uint32(h)<<16
		a.relayStart = payload
		size += 4 * w * h
		if uint32(size) > g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange {
			return errors.New("depth winner buffer exceeds storage range")
		}
	}
	a.addresses = allocate(g, size, gpu_types.BufferUsageStorageBufferBit)
	if a.addresses == nil {
		return errors.New("piece address allocation failed")
	}
	if relay && (a.addresses.capacity < size || a.addresses.capacity%4 != 0 || uint32(a.addresses.capacity) > g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange) {
		return errors.New("invalid depth winner allocation")
	}
	s.stats.UploadedBytes += payload - start
	s.stats.GPUBytes += a.addresses.capacity
	if a.fixed {
		clear(a.addresses.mapped[start-a.stride : start])
		s.stats.UploadedBytes += a.stride
	}
	dst := unsafe.Slice((*uint32)(unsafe.Pointer(&a.addresses.mapped[start])), words)
	face := 0
	cursor := make(map[*chartDraw]int)
	for i, o := range s.scene.objects {
		d := a.draws[o.chart.group]
		base := int(d.bases[o.chart.item])
		dst[base] = uint32(prefix + 12*face - base)
		copy(dst[base+1:], geometryFor[meshes[i]].ids)
		face += len(meshes[i].indices) / 3
		if a.fixed {
			offset := start - a.stride + d.offset
			row := unsafe.Slice((*uint32)(unsafe.Pointer(&a.addresses.mapped[offset])), 4+d.capacity)
			row[0], row[1], row[2], row[3] = a.lookupMode(), uint32(d.capacity), pieceTag, uint32(d.vertices)
			if relay || tile {
				row[0], row[2] = a.relayShape, a.incidentTag()
			}
			row[4+cursor[d]] = uint32((start-offset)/4 + base)
			cursor[d]++
		}
	}
	if face != len(atlas.Regions.Roots) {
		return errors.New("missing piece root")
	}
	if bins {
		n, err := atlas.PackBins(dst[prefix:], 3<<20)
		if err != nil {
			return err
		}
		if n != words-prefix {
			return errors.New("changed bin table size")
		}
		return nil
	}
	if err := writePieceTables(dst[prefix:ordinary], atlas); err != nil {
		return err
	}
	if s.settings.ChartCheck == SurfaceChartBands {
		if err := writeBandTables(dst[prefix:ordinary], dst[bandStart:], atlas, centres); err != nil {
			return err
		}
		if atlas.FanWords() > 0 {
			for i := range atlas.Axes {
				at := prefix + i*12 + 7
				if dst[at]&0xc0000000 == 0x40000000 {
					dst[at] += uint32(atlas.FanWords())
				}
			}
			return atlas.PackFans(dst[ordinary-3*len(atlas.Rects):ordinary], dst[ordinary:bandStart])
		}
	}
	return nil
}

// Only the Windows comparison player opts in. Cache lifetime is identical
// to the containing piece atlas, including geometry edit retirement.
var runtimeHitOption string

func flexibleRuntimeHits() bool {
	return runtimeHitOption == "7" || runtimeHitOption == "8" || runtimeHitOption == "9"
}

func (s *surfaceGPU) preparePieces(g *GPUDevice, parts []charts.Placement, meshes []*skySurface, count int, allocate surfaceBlockAllocator) error {
	zero := s.settings.ChartCheck == SurfaceChartRelayZero || s.settings.ChartCheck == SurfaceChartExposedZero || s.settings.ChartCheck == SurfaceChartBinsZero
	bands := s.settings.ChartCheck == SurfaceChartBands
	pooled := bands && (runtimeHitOption == "5" || runtimeHitOption == "6" || flexibleRuntimeHits())
	cubature := pooled || bands && runtimeHitOption == "4"
	balance := cubature || bands && (runtimeHitOption == "2" || runtimeHitOption == "3")
	hits := balance || bands && runtimeHitOption == "1"
	if hits && (runtime.GOOS != "windows" || os.Getenv("KAIJU_GI_PREPARE") != "" || os.Getenv("KAIJU_GI_PREPARED") != "") {
		return errors.New("runtime hit comparison requires Windows and live geometry")
	}
	flux := bands || s.settings.ChartCheck == SurfaceChartFlux
	deviceIntervals := flux || s.settings.ChartCheck == SurfaceChartDeviceIntervals
	intervals := deviceIntervals || s.settings.ChartCheck == SurfaceChartIntervals || s.settings.ChartCheck.tileInput()
	if (runtime.GOOS != "windows" && !((zero || intervals && !deviceIntervals) && runtime.GOOS == "android")) || s.settings.Directions != 32 {
		return errors.New("unsupported surface piece platform or link count")
	}
	if zero && s.settings.Mode != SurfaceGILookup {
		return errors.New("exposed zero requires lookup")
	}
	var prep piecePreparation
	live := s.settings.Mode == SurfaceGILive || s.settings.Mode == SurfaceGIIndirect && s.settings.ChartCheck.supportsIntervalDiagnostic()
	prep.flux = flux
	prep.bands = bands
	prep.intervals = intervals
	exposed := s.settings.ChartCheck.guardedPieces()
	prep.packet = s.settings.ChartCheck == SurfaceChartPackets
	prep.compressed = s.settings.ChartCheck == SurfaceChartCompressed
	fresh := prep.compressed && surfaceQueryRequest && freshOption != "3"
	if fresh && (os.Getenv("KAIJU_GI_PREPARED") != "" || os.Getenv("KAIJU_GI_PREPARE") != "" || os.Getenv("KAIJU_GI_PREPARED_SHA256") != "") {
		return errors.New("fresh queries require current scene geometry")
	}
	if exposed && !zero {
		if !live {
			return errors.New("exposed pieces require live transfer")
		}
		defer prep.close()
		if os.Getenv("KAIJU_GI_TRANSFER_STATS") == "1" || os.Getenv("KAIJU_GI_PREPARE") != "" || os.Getenv("KAIJU_GI_PREPARED") != "" {
			defer reportPiecePreparation(time.Now())
		}
		if err := prep.open(parts, os.Getenv("KAIJU_GI_PREPARE"), os.Getenv("KAIJU_GI_PREPARED"), os.Getenv("KAIJU_GI_PREPARED_SHA256")); err != nil {
			return err
		}
	}
	atlas, l, err := prep.atlas(parts, count, exposed)
	if err != nil {
		return err
	}
	if atlas.Unrepresented != 0 || len(atlas.Taps) == 0 || len(atlas.Taps) > pieceTexelLimit || len(atlas.Taps) != len(atlas.Queries) || atlas.Width < 1 || atlas.Height < 1 || atlas.Width > pieceTexelLimit/atlas.Height {
		return errors.New("invalid piece atlas coverage")
	}
	var centres []centreHeader
	if bands && rasterCentreOption == "1" {
		centres, err = centreHeaders(parts, len(atlas.Axes))
		if err != nil {
			return err
		}
	}
	if err = s.pieceAddresses(g, meshes, &atlas, centres, allocate); err != nil {
		return err
	}
	if os.Getenv("KAIJU_GI_TRANSFER_STATS") == "1" {
		fmt.Fprintf(os.Stderr, "KAIJU_PIECES size=%dx%d leaves=%d nodes=%d sites=%d fallback=%d depthExhausted=%d addresses=%d\n", atlas.Width, atlas.Height, len(atlas.Rects), len(atlas.Regions.Nodes)/5, len(atlas.Taps), atlas.Fallback, atlas.DepthExhausted, s.chart.addresses.capacity)
	}
	// Geometry records are now device-owned. Drop partition scratch before
	// building visibility and the temporary host operator.
	width, height := atlas.Width, atlas.Height
	queries, taps := atlas.Queries, atlas.Taps
	var demand *surfaceDemand
	if s.settings.ChartCheck == SurfaceChartTileDemand {
		demand = &surfaceDemand{}
		if s.demandTransforms(meshes) {
			demand.coverage, err = atlas.BuildDemand(parts)
			if err != nil {
				return err
			}
		}
	}
	var guard *charts.ExteriorGuard
	if exposed {
		proof := atlas.ExteriorGuard
		guard = &proof
		s.stats.CPUBytes += proof.ExteriorBytes() + int(unsafe.Sizeof(proof))
	}
	if (!prep.packet && !prep.compressed && !intervals) || prep.reader != nil {
		atlas = charts.PieceAtlas{}
	}
	var basis []firsthit.Query
	if !hits && !fresh {
		basis, err = prep.basis(parts, l)
		if err != nil {
			return err
		}
	}
	s.stats.Faces, s.stats.Sites, s.stats.SiteCount, s.stats.Donors = count, len(queries), uint32(len(queries)), len(basis)
	s.stats.CPUBytes += (cap(queries)+cap(basis))*int(unsafe.Sizeof(firsthit.Query{})) + 4*cap(taps)
	t := &surfaceTransfer{width: width, height: height, taps: taps, exterior: guard, demand: demand}
	s.transfer = t
	if live {
		faces, materials, err := s.scene.firstHitInputs(meshes)
		if err != nil {
			return err
		}
		if fresh {
			s.stats.Orders, s.stats.Donors = 1, len(faces)
			if err := s.prepareFresh(g, allocate, faces, materials, queries, taps, width, height); err != nil {
				return err
			}
		} else if hits {
			s.stats.Orders = 1
			s.stats.Donors = len(taps) * firsthit.RuntimeHitLanes
			pack, code, name := firsthit.PackRuntimeHits, firsthit.RuntimeHitShader, "runtime_hit.comp.spv"
			if balance {
				pack, code, name = firsthit.PackBalance, firsthit.BalanceShader, "balance.comp.spv"
				s.stats.Donors = firsthit.BalanceDonors
				if cubature {
					pack, code, name = firsthit.PackCubature, firsthit.CubatureShader, "cubature.comp.spv"
					s.stats.Donors = firsthit.CubatureDonors
					if pooled {
						code, name = firsthit.PoolShader, "pool.comp.spv"
						if flexibleRuntimeHits() {
							pack, code, name = firsthit.PackFlexible, firsthit.FlexibleShader, "flexible.comp.spv"
						}
					}
				}
			}
			err = s.prepareComputeTransfer(g, allocate, code, name, func(alloc func(int) []uint32) error {
				return pack(faces, materials, queries, taps, width, height, alloc)
			})
			if err != nil {
				return err
			}
		} else if intervals {
			if len(taps) > 40000 || len(basis) > 16384 {
				return errors.New("interval field capacity exceeded")
			}
			paged := s.settings.ChartCheck == SurfaceChartTilePages || demand != nil
			var offsets, rows []uint32
			var pages [][]uint32
			if paged {
				offsets, pages, err = prep.intervalPages(parts, l, &atlas, basis, len(taps))
			} else {
				offsets, rows, err = prep.intervalRows(parts, l, &atlas, basis, len(taps), deviceIntervals)
			}
			if err != nil {
				if os.Getenv("KAIJU_GI_TRANSFER_STATS") == "1" {
					fmt.Fprintln(os.Stderr, "KAIJU_INTERVAL_BUILD failed:", err)
				}
				return err
			}
			s.stats.Orders = 1
			fieldBytes := 0
			if deviceIntervals {
				atlas = charts.PieceAtlas{}
				if err = s.prepareComputeTransfer(g, allocate, firsthit.IntervalTransferShader, "interval_transfer.comp.spv", func(alloc func(int) []uint32) error {
					pack := firsthit.PackIntervalTransfer
					if flux {
						pack = firsthit.PackFluxTransfer
					}
					return pack(faces, materials, basis, taps, width, height, offsets, rows, alloc)
				}); err != nil {
					return err
				}
			} else {
				if demand != nil {
					demand.rows, err = firsthit.NewIntervalDemand(faces, materials, queries, basis, offsets, pages)
				} else if paged {
					t.field, err = firsthit.NewIntervalPages(faces, materials, queries, basis, offsets, pages)
				} else {
					t.field, err = firsthit.NewIntervalRanges(faces, materials, queries, basis, offsets, rows)
				}
				if err != nil {
					return err
				}
				if demand != nil {
					fieldBytes = demand.rows.Bytes() + demand.coverage.Bytes() + int(unsafe.Sizeof(*demand)+unsafe.Sizeof(t.demand))
				} else {
					fieldBytes = t.field.Bytes()
				}
				s.stats.CPUBytes += fieldBytes
				if os.Getenv("KAIJU_GI_TRANSFER_STATS") == "1" {
					fmt.Fprintf(os.Stderr, "KAIJU_INTERVALS size=%dx%d sites=%d donors=%d slots=%d fieldBytes=%d\n", width, height, len(taps), len(basis), offsets[len(taps)], fieldBytes)
				}
			}
			if surfacePeakEnabled {
				surfacePeakBuild(prep.reader != nil, offsets, rows, pages, fieldBytes,
					guard.ExteriorBytes()+int(unsafe.Sizeof(*guard)), 4*cap(t.taps))
			}
		} else if prep.compressed {
			s.stats.Orders = 1
			err = prep.compressedRows(parts, l, &atlas, basis, len(taps), func(words int, fill func([]uint32) error) error {
				atlas = charts.PieceAtlas{}
				return s.prepareComputeTransfer(g, allocate, firsthit.CompressedTransferShader, "compressed_transfer.comp.spv", func(alloc func(int) []uint32) error {
					return firsthit.PackCompressedTransfer(faces, materials, basis, taps, width, height, words, fill, alloc)
				})
			})
			if err != nil {
				return err
			}
		} else if prep.packet {
			stride := 384
			if count > 10000 {
				stride = 128
			}
			if len(taps) > 60_000_000/(4*stride) {
				return errors.New("packet association capacity exceeded")
			}
			s.stats.Orders = 1
			if err = s.prepareComputeTransfer(g, allocate, firsthit.PacketTransferShader, "packet_transfer.comp.spv", func(alloc func(int) []uint32) error {
				if prep.reader != nil {
					if err := firsthit.StreamPacketTransfer(faces, materials, basis, taps, width, height, stride, prep.readPacketRows, alloc); err != nil {
						return err
					}
					return prep.finishPacketRead()
				}
				return firsthit.PackPacketTransfer(faces, materials, basis, taps, width, height, stride, func(words []uint32) error {
					return prep.packetRows(parts, l, &atlas, basis, stride, words)
				}, alloc)
			}); err != nil {
				return err
			}
		} else {
			field, err := prep.transfer(faces, materials, queries, basis)
			if err != nil {
				return err
			}
			t.field = field
			s.stats.CPUBytes += field.Bytes()
			s.stats.Orders = 1
			if os.Getenv("KAIJU_GI_TRANSFER_STATS") == "1" {
				fmt.Fprintf(os.Stderr, "KAIJU_TRANSFER size=%dx%d sites=%d donors=%d unsupported=%d links=%d fieldBytes=%d\n", width, height, len(taps), field.Donors(), field.Unsupported(), field.EdgeCount(), field.Bytes())
			}
			if err = s.prepareDeviceTransfer(g, allocate, faces); err != nil {
				return err
			}
		}
	} else {
		s.revision, s.stats.Updates = 1, 1
		t.taps = nil
	}
	pixels := make([]byte, 8*width*height)
	id, peak, err := g.uploadAtlasTexture(width, height, pixels, nil, pieceTexelLimit)
	if err != nil {
		return err
	}
	s.chartTexture = id
	s.stats.GPUBytes += peak
	s.stats.UploadedBytes += len(pixels)
	return nil
}

// Limit cancellation in the original FP32 model transform. A large
// local translation can otherwise yield an apparently small world point
// with large error. Such scenes keep the complete field.
func (s *surfaceGPU) demandTransforms(meshes []*skySurface) bool {
	for i, m := range meshes {
		model := s.scene.objects[i].model
		if model[3] != 0 || model[7] != 0 || model[11] != 0 || model[15] != 1 {
			return false
		}
		for _, p := range m.points {
			for j := range 3 {
				magnitude := math.Abs(float64(model[j]*p[0])) + math.Abs(float64(model[j+4]*p[1])) +
					math.Abs(float64(model[j+8]*p[2])) + math.Abs(float64(model[j+12]))
				if !(magnitude <= 2048) {
					return false
				}
			}
		}
	}
	return true
}
