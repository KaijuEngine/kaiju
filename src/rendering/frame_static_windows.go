//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"log/slog"
	"slices"
	"unsafe"

	"kaijuengine.com/rendering/internal/d3d12"
	"kaijuengine.com/rendering/scene_visibility"
)

type directStatic struct {
	chunks []directChunk
	field  *StaticInstances
	stride int
}

type directChunk struct {
	visibility *d3d12.Visibility
	batch      scene_visibility.CellBatch
	key        staticInstanceKey
}

func (s *directStatic) Close() {
	for _, ch := range s.chunks {
		ch.visibility.Close()
	}
	s.chunks = nil
}

func (b *direct3D) drawStatic(draw directDraw, view RenderViewFrame, program *d3d12.Program, mesh *directMesh, bindings d3d12.Bindings, prototype []byte) (bool, error) {
	state, field := draw.state, draw.group.static
	if state.static == nil {
		state.static = &staticInstanceView{}
	}
	current, _ := state.static.native.(*directStatic)
	stride := len(prototype) / 4
	if current == nil || current.field != field || current.stride != stride {
		if current != nil {
			current.Close()
		}
		current = &directStatic{field: field, stride: stride}
		state.static.native = current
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
	if len(current.chunks) == 0 {
		return false, nil
	}
	proj := view.geometryProjection()
	key := staticInstanceKey{casterFrusta: proj.casterFrusta, indexCount: field.drawIndexCount(draw.group.Mesh), detail: scene_visibility.DetailBand{
		Eye: proj.eye, PixelScale: proj.pixelScale, MinPixels: field.minPixels, MaxPixels: field.maxPixels,
	}}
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
			return true, err
		}
		ch.key = key
		if len(batch.Words) > int(batch.Words[1]) {
			batch.Words = slices.Clone(batch.Words[:batch.Words[1]])
		}
	}
	return true, nil
}
