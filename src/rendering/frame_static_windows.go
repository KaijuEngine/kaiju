//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"bytes"
	"log/slog"
	"slices"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/internal/d3d12"
	"kaijuengine.com/rendering/scene_visibility"
)

type directStatic struct {
	chunks        []directChunk
	field         *StaticInstances
	stride        int
	attempted     bool
	cpu           *scene_visibility.View
	placementsKey directVisibilityKey
	ready         bool
	records       []byte
}

type directVisibilityKey struct {
	casterFrusta
	detail     scene_visibility.DetailBand
	indexCount uint32
}

type directChunk struct {
	visibility *d3d12.Visibility
	batch      scene_visibility.CellBatch
	key        directVisibilityKey
}

func (s *directStatic) Close() {
	for _, ch := range s.chunks {
		ch.visibility.Close()
	}
	s.chunks = nil
}

func (b *direct3D) drawStatic(draw directDraw, view RenderViewFrame, program *d3d12.Program, mesh *directMesh, bindings d3d12.Bindings, prototype []byte) error {
	state, field := draw.state, draw.group.static
	proj := b.shadowProjection
	if !program.DepthOnly {
		proj = view.geometryProjection()
	}
	key := directVisibilityKey{casterFrusta: proj.casterFrusta, indexCount: field.drawIndexCount(draw.group.Mesh)}
	if field.index != nil && (field.minPixels != 0 || field.maxPixels != 0) {
		key.detail = scene_visibility.DetailBand{Eye: proj.eye, PixelScale: proj.pixelScale, MinPixels: field.minPixels, MaxPixels: field.maxPixels}
		if program.DepthOnly {
			key.detail.PixelScale = field.shadowDetailScale(key.detail.PixelScale)
		}
	}
	if field.index == nil {
		key.casterFrusta = casterFrusta{}
	}
	if state.static == nil {
		state.static = &staticInstanceView{}
	}
	current, _ := state.static.native.(*directStatic)
	if current == nil || current.field != field || current.stride != len(prototype) {
		if current != nil {
			current.Close()
		}
		current = &directStatic{field: field, stride: len(prototype)}
		state.static.native = current
	}
	stride := len(prototype) / 4
	gpu := field.index != nil && field.affine && draw.group.Mesh.MeshId.indexCount != 0 && len(prototype) >= mat4Size && len(prototype)%4 == 0 && !program.Blend && !program.OIT && len(state.frameData.bound) == 0
	if gpu && !current.attempted {
		current.attempted = true
		err := state.static.packBatches(field, stride, func(batch scene_visibility.CellBatch, source []uint32) error {
			batch.Words = append(batch.Words, source...)
			cache, err := b.NewVisibility(batch)
			if err != nil {
				return err
			}
			current.chunks = append(current.chunks, directChunk{visibility: cache, batch: batch})
			return nil
		})
		if err != nil {
			slog.Warn("D3D12 static instances using CPU visibility", "error", err)
			current.Close()
		}
	}
	if !gpu || len(current.chunks) == 0 {
		records := current.placements(key, prototype)
		if len(records) == 0 {
			return nil
		}
		return b.DrawProgram(program, mesh.Mesh, records, uint32(len(prototype)), bindings)
	}
	tail := unsafe.Slice((*uint32)(unsafe.Pointer(&prototype[0])), stride)[16:]
	for i := range current.chunks {
		ch := &current.chunks[i]
		batch := &ch.batch
		refresh := ch.key != key || !slices.Equal(batch.SharedTail(), tail)
		if refresh {
			batch.PrepareDetail(0, key.frustum, key.detail)
			at := batch.CommandOffset(0)
			batch.Words[at], batch.Words[at+2] = key.indexCount, field.firstIndex
			batch.Words[batch.Words[1]-batch.Words[9]] = 0
			copy(batch.SharedTail(), tail)
		}
		if err := b.DrawVisible(ch.visibility, *batch, program, mesh.Mesh, bindings, refresh); err != nil {
			return err
		}
		if program.DepthOnly && refresh {
			b.detail.stats.ShadowStaticDispatches++
		}
		ch.key = key
		if len(batch.Words) > int(batch.Words[1]) {
			batch.Words = slices.Clone(batch.Words[:batch.Words[1]])
		}
	}
	return nil
}

// The fallback preserves placement order for blending. Keep both the query
// scratch and packed stream across frames. The prototype's model is replaced by
// each immutable placement, so only its trailing attributes can invalidate it.
func (s *directStatic) placements(key directVisibilityKey, prototype []byte) []byte {
	if s.ready && s.placementsKey == key && (len(s.records) == 0 || len(prototype) <= mat4Size || bytes.Equal(s.records[mat4Size:len(prototype)], prototype[mat4Size:])) {
		return s.records
	}
	s.ready = true
	s.placementsKey = key
	dst := s.records[:0]
	field := s.field
	add := func(model matrix.Mat4) {
		start := len(dst)
		dst = append(dst, prototype...)
		m := packMat4(model)
		copy(dst[start:], unsafe.Slice((*byte)(unsafe.Pointer(&m)), mat4Size))
	}
	if field.index == nil {
		dst = slices.Grow(dst, len(field.models)*len(prototype))
		for _, m := range field.models {
			add(m)
		}
	} else {
		if s.cpu == nil {
			s.cpu = field.index.NewView()
		}
		ids := field.index.PlacementIDs()
		result := s.cpu.Cull(key.frustum)
		for _, r := range result.Ranges {
			for j := r.First; j < r.First+r.Count; j++ {
				if field.index.InBand(j, key.detail) {
					add(field.models[ids[j]])
				}
			}
		}
	}
	s.records = dst
	return dst
}
