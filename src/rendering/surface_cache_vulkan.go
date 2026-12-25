//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math"
	"sync/atomic"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/charts"
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// A new immutable scene owns a new directory and retires with its last
// graphics reader. The epoch is only a request stamp, never a lighting version.
type cacheDirectory struct {
	draws                             map[*DrawInstanceViewState]*chartDraw
	meshes                            []*geometryBlock
	directory, stride, stamps, leaves int
	epoch                             uint32
	drawBytes                         atomic.Uint32
}

// Duplicate only vertices that provoke more than one triangle. The first
// corner supplies a flat local primitive ID without requiring an optional
// fragment PrimitiveId capability. Preserve the order of every corner.
func cacheTopology(indices []uint32, vertices int) (sources, ids, remap []uint32, err error) {
	if vertices <= 0 || vertices > 3*65536 || len(indices) == 0 || len(indices)%3 != 0 || len(indices) > 3*65536 {
		return nil, nil, nil, errors.New("invalid cache topology")
	}
	sources = make([]uint32, vertices)
	ids = make([]uint32, vertices)
	used := make([]bool, vertices)
	for i := range sources {
		sources[i] = uint32(i)
	}
	for i, id := range indices {
		if id >= uint32(vertices) {
			return nil, nil, nil, errors.New("invalid cache corner")
		}
		if i%3 != 0 {
			continue
		}
		if used[id] {
			if remap == nil {
				remap = append([]uint32(nil), indices...)
			}
			remap[i] = uint32(len(ids))
			sources = append(sources, id)
			ids = append(ids, uint32(i/3))
		} else {
			used[id] = true
			ids[id] = uint32(i / 3)
		}
	}
	return
}

func (c *cacheDirectory) geometry(g *GPUDevice, m *skySurface, d *chartDraw) ([]uint32, error) {
	if m == nil || len(m.chartSource) != len(m.points) && len(m.chartVertices) != len(m.points) {
		return nil, errors.New("cache needs original vertex attributes")
	}
	sources, ids, remap, err := cacheTopology(m.indices, len(m.points))
	if err != nil {
		return nil, err
	}
	if remap == nil {
		return ids, nil
	}
	// An uploaded suffix duplicates only first corners shared by multiple
	// triangles. Reuse the original vertex allocation whenever it still
	// represents this captured mesh. Keep unmodified order and winding.
	if m.cacheSuffixEpoch != 0 && m.cacheSuffixBytes == (len(sources)-len(m.points))*geometryStride {
		b := newChartBlock(g, len(remap)*4, gpu_types.BufferUsageIndexBufferBit)
		if b == nil {
			return nil, errors.New("cache index allocation failed")
		}
		c.meshes = append(c.meshes, b)
		d.replacement, d.cacheSuffixEpoch = b, m.cacheSuffixEpoch
		copy(unsafe.Slice((*uint32)(unsafe.Pointer(&b.mapped[0])), len(remap)), remap)
		return ids, nil
	}
	size := len(sources)*geometryStride + len(remap)*4
	b := newChartBlock(g, size, gpu_types.BufferUsageVertexBufferBit|gpu_types.BufferUsageIndexBufferBit)
	if b == nil {
		return nil, errors.New("cache corner allocation failed")
	}
	c.meshes = append(c.meshes, b)
	d.replacement = b
	d.first = uint32(len(sources) * geometryStride / 4)
	dst := unsafe.Slice((*gpuVertex)(unsafe.Pointer(&b.mapped[0])), len(sources))
	for i, src := range sources {
		if len(m.chartSource) == len(m.points) {
			copyGPUVertices(dst[i:i+1], m.chartSource[src:src+1])
		} else {
			dst[i] = m.chartVertices[src]
		}
	}
	copy(unsafe.Slice((*uint32)(unsafe.Pointer(&b.mapped[4*d.first])), len(remap)), remap)
	return ids, nil
}

// Descriptor headers are fenced by frame. The immutable suffix is shared
// across draws. InstanceIndex is local to the currently culled draw.
func (c *cacheDirectory) bind(b *geometryBlock, state *DrawInstanceViewState, m *skySurface, frame int) (*chartDraw, int, bool) {
	d := c.draws[state]
	if state == nil || m == nil || b == nil || d == nil || m != d.mesh || frame < 0 || frame >= maxFramesInFlight || state.visibleCount <= 0 || len(state.visible) != state.visibleCount || state.visibleCount > d.capacity {
		return nil, 0, false
	}
	if d.cacheSuffixEpoch != 0 && d.cacheSuffixEpoch != m.cacheSuffixEpoch {
		return nil, 0, false
	}
	off := d.offset + c.stride*frame
	if off < 0 || off+5+d.capacity > len(b.mapped)/4 || d.cacheCorners < off+5+d.capacity || d.cacheCorners >= c.directory || c.directory >= len(b.mapped)/4 {
		return nil, 0, false
	}
	row := unsafe.Slice((*uint32)(unsafe.Pointer(&b.mapped[4*off])), 5+d.capacity)
	row[0], row[1], row[2], row[3], row[4] = uint32(SurfaceGILookup), uint32(state.visibleCount), 0x53434636, uint32(c.directory-off), uint32(d.cacheCorners-off)
	clear(d.seen)
	for i, item := range state.visible {
		if item == nil {
			return nil, 0, false
		}
		first, ok := d.bases[item.Base()]
		if !ok || d.seen[first] {
			return nil, 0, false
		}
		d.seen[first] = true
		row[5+i] = first
	}
	c.drawBytes.Add(uint32(4 * (5 + state.visibleCount)))
	return d, 4 * off, true
}

// Packed half values have a placement color and a separate local signature.
// Magenta marks unknown support. Neither arm copies lighting across a cut.
func cacheMarker(placement, key uint32) (uint32, uint32) {
	x := (key + 1) * 2654435761
	r := 0x2c00 + ((placement * 1973) & 0xfff)
	g := 0x2c00 + ((x >> 20) & 0xfff)
	b := 0x2c00 + ((x >> 8) & 0xfff)
	return r | g<<16, b
}

// The request writer has the same interface as older modules that used a
// different directory. Review offsets and dispatch contracts before updating.
func cacheRequestModules(vert, frag []byte) bool {
	v, f := sha256.Sum256(vert), sha256.Sum256(frag)
	return hex.EncodeToString(v[:]) == "9fe61e322639aa85c502f0834352562303c684cfbe35666fbe39ada37d8fc9b5" &&
		hex.EncodeToString(f[:]) == "e2b2f45fef87ccb345f84a4f982f6ff605702c11d913e10634fb757a503e7fa7"
}

func (s *surfaceGPU) prepareCache(g *GPUDevice, parts []charts.Placement, l charts.Layout, faces []incident.Triangle, materials []firsthit.MaterialFace, guards []uint32, corners []matrix.Vec3, order []ownershipPlacement, w, h, align int) error {
	if s.settings.ChartCheck == SurfaceChartCacheDirect {
		return errors.New("direct-only diagnostic requires SCF3")
	}
	if s.settings.Mode != SurfaceGILookup {
		return errors.New("surface cache transport unavailable")
	}
	v := s.visible
	c := &cacheDirectory{draws: make(map[*DrawInstanceViewState]*chartDraw)}
	v.cache = c
	rw, rh := (w+3)/4, (h+3)/4
	f, err := firsthit.PreflightCache(faces, materials, guards, rw, rh, align)
	if err != nil {
		return err
	}
	v.field = f
	axes := make([]charts.CacheAxes, len(faces))
	for i, face := range faces {
		a := &axes[i]
		a.Origin, a.U, a.V, a.Cols, a.Rows = firsthit.RequestAxes(face)
	}
	regions, err := charts.BuildCacheRegions(parts, l, axes)
	if err != nil {
		return err
	}
	c.leaves = len(regions.Faces)
	if len(regions.Anchors) == 0 {
		return errors.New("empty cache directory")
	}
	byMesh := make(map[*skySurface]*chartDraw)
	var locals []uint32
	var draws []*chartDraw
	for i, o := range s.scene.objects {
		key, m := o.chart, v.meshes[i]
		d := c.draws[key.group]
		if d == nil {
			d = &chartDraw{mesh: m, count: uint32(len(m.indices)), bases: make(map[*ShaderDataBase]uint32), seen: make(map[uint32]bool)}
			if prev := byMesh[m]; prev != nil {
				d.replacement, d.first, d.cacheCorners = prev.replacement, prev.first, prev.cacheCorners
				d.cacheSuffixEpoch = prev.cacheSuffixEpoch
			} else {
				ids, err := c.geometry(g, m, d)
				if err != nil {
					return err
				}
				d.cacheCorners = len(locals)
				locals = append(locals, ids...)
				byMesh[m] = d
			}
			c.draws[key.group] = d
			draws = append(draws, d)
		}
		if d.mesh != m {
			return errors.New("ambiguous cache mesh")
		}
		d.bases[key.item] = order[i].FirstFace
		d.capacity++
	}
	for _, d := range draws {
		d.offset = f.Display + c.stride
		c.stride += (5 + d.capacity + align/4 - 1) &^ (align/4 - 1)
	}
	start := f.Display + maxFramesInFlight*c.stride
	for _, d := range draws {
		d.cacheCorners += start
	}
	c.directory = (start + len(locals) + 3) &^ 3
	records := 8 + 12*len(faces)
	packed, err := cachePairWords(regions)
	if err != nil {
		return err
	}
	stamps := records + packed
	c.stamps = c.directory + stamps
	f.Queries = c.stamps + c.leaves
	f.Size = f.Queries + firsthit.MaxQueries
	f.Owners = f.Size
	f.Results = f.Size
	f.Header[5], f.Header[7] = uint32(f.Queries), 0
	f.Camera[3] = uint32(c.directory)
	if f.Size*4 > int(g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange) || f.Size*4 > 32_000_000 {
		return errors.New("surface cache binding exceeds budget")
	}
	v.block = newChartBlock(g, f.Size*4, gpu_types.BufferUsageStorageBufferBit|gpu_types.BufferUsageTransferDstBit|gpu_types.BufferUsageTransferSrcBit)
	v.feedback = newGeometryBlock(g, 64*maxFramesInFlight, gpu_types.BufferUsageTransferDstBit)
	if v.block == nil || v.feedback == nil {
		return errors.New("cache allocation failed")
	}
	data := unsafe.Slice((*uint32)(unsafe.Pointer(&v.block.mapped[0])), f.Size)
	if err := f.FillCache(data[:f.Display], faces, materials); err != nil {
		return err
	}
	clear(data[f.Display:])
	copy(data[start:], locals)
	table := data[c.directory:]
	table[1], table[2], table[3], table[4] = uint32(records), 0, uint32(c.leaves), uint32(stamps)
	at := 0
	// Recreate these cheap axes instead of retaining a face-sized host
	// array through the final allocation and first-hit upload.
	for i, face := range faces {
		var a charts.CacheAxes
		a.Origin, a.U, a.V, a.Cols, a.Rows = firsthit.RequestAxes(face)
		if a.Cols > 65535 || a.Rows > 65535 {
			return errors.New("cache grid exceeds packed dimensions")
		}
		row := table[8+12*i:]
		for j, p := range [3]matrix.Vec3{a.Origin, a.U, a.V} {
			for k, x := range p {
				row[4*j+k] = math.Float32bits(float32(x))
			}
		}
		row[3], row[7], row[11] = uint32(at), uint32(a.Cols), uint32(a.Rows)
		at += a.Cols * a.Rows
	}
	if err := packCachePairs(table[records:stamps], regions, order, s.settings.ChartCheck == SurfaceChartCacheFrozen); err != nil {
		return err
	}
	db := g.Painter.caches.AssetDatabase()
	vert, err := db.Read("firsthit_owner.vert.spv")
	if err != nil {
		return err
	}
	frag, err := db.Read("firsthit_cache.frag.spv")
	if err != nil {
		return err
	}
	if !cacheRequestModules(vert, frag) {
		return errors.New("incompatible surface cache request modules")
	}
	depth := v.pass.construction.AttachmentDescriptions[3].Format
	if err = v.raster.prepare(g, rw, rh, depth, corners, order, vert, frag, v.block); err != nil {
		return err
	}
	s.stats.Faces, s.stats.Sites = len(faces), firsthit.MaxQueries
	s.stats.GPUBytes = v.block.capacity + v.feedback.capacity + int(v.raster.bytes)
	for _, m := range c.meshes {
		s.stats.GPUBytes += m.capacity
	}
	s.stats.GPUBytes += int(g.cacheSuffixBytes.Load())
	if s.stats.GPUBytes > 32_000_000 {
		return errors.New("cache records exceed allocation limit")
	}
	s.stats.CPUBytes = int(unsafe.Sizeof(*v)+unsafe.Sizeof(*f)+unsafe.Sizeof(*c)) + len(order)*(4+8+int(unsafe.Sizeof(chartPlacementKey{}))) + len(draws)*int(unsafe.Sizeof(chartDraw{}))
	return nil
}

func (v *surfaceVisible) recordCache(cmd vk.CommandBuffer, u *GlobalShaderData) {
	c, f := v.cache, v.field
	buf := vk.Buffer(v.block.buffer.Handle)
	const transfer = vk.PipelineStageFlags(vc.PipelineStageTransferBit)
	const graphics = vk.PipelineStageFlags(vc.PipelineStageVertexShaderBit | vc.PipelineStageFragmentShaderBit)
	const shader = vk.AccessFlags(vc.AccessShaderReadBit | vc.AccessShaderWriteBit)
	const copies = vk.AccessFlags(vc.AccessTransferReadBit | vc.AccessTransferWriteBit)
	c.epoch++
	if c.epoch == 0 {
		vk.CmdFillBuffer(cmd, buf, vk.DeviceSize(4*c.stamps), vk.DeviceSize(4*c.leaves), 0)
		c.epoch = 1
	}
	f.Camera[7] = c.epoch
	vk.CmdUpdateBuffer(cmd, buf, 0, vk.DeviceSize(4*len(f.Header)), &f.Header[0])
	vk.CmdUpdateBuffer(cmd, buf, vk.DeviceSize(4*f.CameraOffset), vk.DeviceSize(4*len(f.Camera)), &f.Camera[0])
	visibleBarrier(cmd, transfer|graphics, graphics, copies|shader, shader)
	if err := v.raster.record(cmd, u.View, u.Projection, v.order); err != nil {
		v.failed = err.Error()
	}
	visibleBarrier(cmd, graphics|transfer, transfer, shader|copies, copies)
}
