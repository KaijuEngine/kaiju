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
	paged         directPaged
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
	version    uint64
	shadow     bool
}

type directChunk struct {
	capacity   int
	visibility *d3d12.Visibility
	batch      scene_visibility.CellBatch
	key        directVisibilityKey
}

func (s *directStatic) Close() {
	for _, ch := range s.chunks {
		if ch.visibility != nil {
			ch.visibility.Close()
		}
	}
	s.chunks = nil
}

func staticViewFor(state *DrawInstanceViewState, field *StaticInstances, stride int) *directStatic {
	if state.static == nil {
		state.static = &staticInstanceView{}
	}
	current, _ := state.static.native.(*directStatic)
	if current == nil || current.field != field || current.stride != stride {
		if current != nil {
			current.Close()
		}
		current = &directStatic{field: field, stride: stride}
		state.static.native = current
	}
	return current
}

func directStaticKey(group *DrawInstanceGroup, proj geometryProjection, shadow bool) directVisibilityKey {
	field := group.static
	key := directVisibilityKey{casterFrusta: proj.casterFrusta, shadow: shadow, indexCount: field.drawIndexCount(group.Mesh)}
	if field.index != nil && (field.minPixels != 0 || field.maxPixels != 0) {
		key.detail = scene_visibility.DetailBand{Eye: proj.eye, PixelScale: proj.pixelScale, MinPixels: field.minPixels, MaxPixels: field.maxPixels}
		if shadow {
			key.detail.PixelScale = field.shadowDetailScale(key.detail.PixelScale)
		}
	}
	if field.index == nil {
		key.casterFrusta = casterFrusta{}
	}
	return key
}

func (b *direct3D) drawStatic(draw directDraw, view RenderViewFrame, cascade int, program *d3d12.Program, mesh *directMesh, bindings d3d12.Bindings, prototype []byte) error {
	state, field := draw.state, draw.group.static
	current := staticViewFor(state, field, len(prototype))
	if current.paged.pass != 0 && current.paged.pass == b.pagedPass {
		if current.paged.culled {
			return nil
		}
		return current.drawPaged(b, draw.group, program, mesh, bindings, prototype)
	}
	var proj geometryProjection
	if program.DepthOnly {
		if !b.staticCaster(view, field, draw.group.MaterialInstance.Shader, cascade) {
			return nil
		}
		proj = b.shadowProjection
	} else {
		proj = view.geometryProjection()
	}
	key := directStaticKey(draw.group, proj, program.DepthOnly)
	stride := len(prototype) / 4
	// Paged fields share their full source arrays between bands, sections
	// and cascades. Never expand these into a resident buffer per draw.
	gpu := field.pages == nil && len(field.models) <= 32768 && field.index != nil && field.affine &&
		draw.group.Mesh.MeshId.indexCount != 0 && len(prototype) >= mat4Size && len(prototype)%4 == 0 &&
		!program.Blend && !program.OIT && len(state.frameData.bound) == 0
	if gpu && !current.attempted {
		current.attempted = true
		err := state.static.packBatches(field, stride, func(batch scene_visibility.CellBatch, source []uint32) error {
			cache, err := b.NewVisibilitySource(batch, source)
			if err != nil {
				return err
			}
			current.chunks = append(current.chunks, directChunk{visibility: cache, batch: batch})
			return nil
		})
		if err != nil {
			if err != d3d12.ErrVisibilityBudget {
				slog.Warn("D3D12 static instances using CPU visibility", "error", err)
			}
			current.Close()
		}
	}
	if !gpu || len(current.chunks) == 0 {
		placements := len(field.models)
		if field.pages != nil {
			placements = 0
			for i := range field.pages.chunks {
				list := field.pages.chunks[i].directList(key.shadow)
				key.version += list.version
				placements += list.count
			}
		}
		records := current.placements(key, prototype)
		if !program.DepthOnly {
			n := len(records) / len(prototype)
			b.countStatic(draw.group, program, placements, n, len(prototype), key.indexCount)
		}
		// Keep variable-size uploads in ordinary 1 MiB pages. Otherwise
		// each new peak can leave behind a larger dedicated arena page.
		chunk := max(1, (1<<20)/len(prototype)) * len(prototype)
		for len(records) != 0 {
			n := min(chunk, len(records))
			if err := b.DrawProgram(program, mesh.Mesh, records[:n], uint32(len(prototype)), bindings); err != nil {
				return err
			}
			if !program.DepthOnly {
				b.detail.stats.Static.DirectDraws++
			}
			records = records[n:]
		}
		return nil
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
			key.strips(batch.Words)
			copy(batch.SharedTail(), tail)
		}
		if err := b.DrawVisible(ch.visibility, *batch, program, mesh.Mesh, bindings, refresh); err != nil {
			return err
		}
		if program.DepthOnly {
			if refresh {
				b.detail.stats.ShadowStaticDispatches++
			}
		} else {
			b.countStatic(draw.group, program, int(batch.PlacementCount()), ch.visibility.Visible(), len(prototype), key.indexCount)
			b.detail.stats.Static.IndirectDraws++
			if refresh {
				b.detail.stats.Static.Dispatches++
			}
		}
		ch.key = key
		if len(batch.Words) > int(batch.Words[1]) {
			batch.Words = slices.Clone(batch.Words[:batch.Words[1]])
		}
	}
	return nil
}

func (p *staticPageSelection) directList(shadow bool) *staticLeafList {
	if shadow {
		return &p.shadow
	}
	return &p.camera
}

func (b *direct3D) countStatic(group *DrawInstanceGroup, program *d3d12.Program, placements, visible, stride int, indices uint32) {
	s := &b.detail.stats.Static
	// Spatial subdivisions report one logical placement on the first
	// section, while every section contributes its actual triangle count.
	if group.static.firstIndex == 0 {
		s.addPlacements(placements, visible, 0, false)
	}
	s.InstanceBytes += visible * stride
	if !program.Lines {
		triangles := visible * int(indices/3)
		s.Triangles += triangles
		if group.MaterialInstance.Shader.data.Fragment == "pbr_masked.frag.spv" {
			s.MaskedTriangles += triangles
			s.MaskedInstances += visible
		}
	}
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
	} else if field.pages != nil {
		// Reuse the immutable ordered index. Visit only resident leaves,
		// then apply the exact LOD boundary after conservative rejection.
		query := field.index.DetailLeaves(key.frustum, key.detail)
		var second scene_visibility.DetailLeafQuery
		if key.twoStrips {
			second = field.index.DetailLeaves(key.otherFrustum(), key.detail)
		}
		var seen uint32
		visit := func(id uint32) bool {
			if key.twoStrips {
				bit := uint32(1) << (id % placementsPerLeaf)
				if seen&bit != 0 {
					return true
				}
				seen |= bit
			}
			if field.index.InBand(id, key.detail) {
				add(field.models[id])
			}
			return true
		}
		var base uint32
		for i, batch := range field.packed {
			list := field.pages.chunks[i].directList(key.shadow)
			for _, span := range list.spans {
				for leaf := span.First; leaf < span.First+span.Count; leaf++ {
					seen = 0
					query.Visit(batch, base, leaf, key.detail.Eye, visit)
					if key.twoStrips {
						second.Visit(batch, base, leaf, key.detail.Eye, visit)
					}
				}
			}
			base += batch.PlacementCount()
		}
	} else {
		if s.cpu == nil {
			s.cpu = field.index.NewView()
		}
		ids := field.index.PlacementIDs()
		for second := false; ; second = true {
			f := key.frustum
			if second {
				f = key.otherFrustum()
			}
			for _, r := range s.cpu.Cull(f).Ranges {
				for j := r.First; j < r.First+r.Count; j++ {
					if second {
						box := field.index.PlacementBounds(j)
						if box.IntersectsFrustum(key.frustum) {
							continue
						}
					}
					if field.index.InBand(j, key.detail) {
						add(field.models[ids[j]])
					}
				}
			}
			if second || !key.twoStrips {
				break
			}
		}
	}
	s.records = dst
	return dst
}
