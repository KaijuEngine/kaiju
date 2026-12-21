//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"log/slog"
	"sync"

	"kaijuengine.com/rendering/dxil"
	"kaijuengine.com/rendering/gpu_enums"
	"kaijuengine.com/rendering/internal/d3d12"
	"kaijuengine.com/rendering/scene_visibility"
)

var (
	directPagedPBR    = sync.OnceValue(func() []byte { return dxil.LookupName("pbr_paged.vert.spv") })
	directPagedDepth  = sync.OnceValue(func() []byte { return dxil.LookupName("depth_paged.vert.spv") })
	directPagedMasked = sync.OnceValue(func() []byte { return dxil.LookupName("depth_masked_paged.vert.spv") })
)

type directPaged struct {
	source *frameProgram
	pass   uint64
	culled bool
	vertex []byte
	inputs []d3d12.Input
}

func (p *directPaged) init(sd *ShaderDataCompiled, inputs []d3d12.Input) {
	switch {
	case sd.staticPBR():
		p.vertex = directPagedPBR()
	case sd.Vertex == "depth.vert.spv" && sd.Fragment == "depth.frag.spv":
		p.vertex = directPagedDepth()
	case sd.Vertex == "depth_masked.vert.spv" && sd.Fragment == "depth_masked.frag.spv":
		p.vertex = directPagedMasked()
	default:
		return
	}
	// Paged variants retain all host locations except the mat4. Slot
	// one now advances by one uint and slot two repeats the same tail.
	p.inputs = make([]d3d12.Input, 0, len(inputs))
	for _, a := range inputs {
		if a.Slot == 1 {
			switch {
			case a.Location == 8:
				a.Format, a.Offset = 42, 0 // R32_UINT
			case a.Location < 12:
				continue
			case a.Offset >= 64:
				a.Slot, a.Offset = 2, a.Offset-64
			default:
				p.vertex = nil
				return
			}
		}
		p.inputs = append(p.inputs, a)
	}
}

func (key directVisibilityKey) strips(words []uint32) {
	at := words[1] - words[9]
	words[at] = 0
	if key.twoStrips {
		words[at] = 1
		for i, dot := range key.otherSides {
			words[int(at)+1+i] = floatWord(dot)
		}
	}
}

// Compute all independent paged visibility streams together. Raster still
// consumes the ordinary draw order, with live material and lighting data.
func (b *direct3D) preparePaged(pass *RenderPassGroup, view RenderViewFrame, cascade int) error {
	b.pagedPass++
	shadow := cascade >= 0
	if !shadow && (pass.renderPass.construction.Name != "opaque" || view.ViewMode() != RenderViewModeNormal) {
		return nil
	}
	defer b.FlushPaged()
	var proj geometryProjection
	if !shadow {
		proj = view.geometryProjection()
	}
	for i := range pass.draws {
		groups := pass.draws[i].instanceGroups
		for j := range groups {
			group := &groups[j]
			field := group.static
			if field == nil || field.pages == nil || !field.affine || group.destroyed || group.instanceSize <= mat4Size || !group.MatchesLayer(view.LayerMask()) {
				continue
			}
			state := group.viewStates[view.Key()]
			mesh, _ := group.Mesh.MeshId.native.(*directMesh)
			mat := group.MaterialInstance
			shader := mat.Shader
			if state == nil || state.frameData.visibleCount == 0 || mesh == nil || shader == nil || shader.frameProgram == nil || mat.IsTransparent() || mat.pipelineInfo.Rasterization.PolygonMode == gpu_enums.PolygonModeLine {
				continue
			}
			s := staticViewFor(state, field, group.instanceSize)
			p := &s.paged
			if p.source != shader.frameProgram {
				*p = directPaged{source: shader.frameProgram}
				p.init(&shader.data, p.source.inputs)
			}
			if len(p.vertex) == 0 || p.pass == b.pagedPass {
				continue
			}
			p.culled = shadow && !b.staticCaster(view, field, shader, cascade)
			if !p.culled {
				if shadow {
					proj = b.shadowProjection
				}
				ok, err := s.queuePaged(b, mesh, directStaticKey(group, proj, shadow))
				if err != nil {
					return err
				}
				if !ok {
					continue
				}
			}
			p.pass = b.pagedPass
		}
	}
	return nil
}

func (s *directStatic) queuePaged(b *direct3D, mesh *directMesh, key directVisibilityKey) (bool, error) {
	if len(s.chunks) == 0 {
		s.chunks = make([]directChunk, len(s.field.packed))
	}
	// Allocate before emitting any draws so a failed growth can still use
	// the CPU path for this whole section without rendering it twice.
	for i, src := range s.field.packed {
		list := s.field.pages.chunks[i].directList(key.shadow)
		ch := &s.chunks[i]
		if list.count <= ch.capacity {
			continue
		}
		capacity := min(int(src.PlacementCount()), max(1024, list.count+list.count/4))
		v, err := b.NewPagedVisibility(src, capacity)
		if err != nil {
			if err != d3d12.ErrVisibilityBudget {
				slog.Warn("D3D12 paged visibility unavailable", "error", err)
			}
			s.Close()
			s.paged.vertex = nil
			return false, nil
		}
		if ch.visibility != nil {
			ch.visibility.Close()
		}
		w := make([]uint32, src.Words[1]+src.Words[0])
		copy(w, src.Words[:src.Words[1]])
		w[2], w[5] = w[1], w[1]
		w[8] = (w[1] + w[0] + 15) &^ 15
		*ch = directChunk{visibility: v, capacity: capacity, batch: scene_visibility.CellBatch{GroupsY: 1, Words: w}}
	}
	for i := range s.chunks {
		list := s.field.pages.chunks[i].directList(key.shadow)
		if list.count == 0 {
			continue
		}
		ch := &s.chunks[i]
		batch := &ch.batch
		w := batch.Words
		key.version = list.version
		relist := batch.GroupsX == 0 || ch.key.version != key.version || ch.key.shadow != key.shadow
		if relist {
			n := uint32(0)
			for _, r := range list.spans {
				for leaf := r.First; leaf < r.First+r.Count; leaf++ {
					w[w[2]+n] = leaf
					n++
				}
			}
			batch.GroupsX, w[0], w[6] = n, n, uint32(list.count)
		}
		refresh := relist || ch.key != key
		if refresh {
			batch.PrepareDetail(0, key.frustum, key.detail)
			at := batch.CommandOffset(0)
			w[at], w[at+2] = key.indexCount, s.field.firstIndex
			key.strips(w)
			if err := b.QueuePaged(ch.visibility, *batch, mesh.Mesh, key.shadow, relist); err != nil {
				return false, err
			}
			ch.key = key
			if key.shadow {
				b.detail.stats.ShadowStaticDispatches++
			} else {
				b.detail.stats.Static.Dispatches++
			}
		}
	}
	return true, nil
}

func (s *directStatic) drawPaged(b *direct3D, group *DrawInstanceGroup, program *d3d12.Program, mesh *directMesh, bindings d3d12.Bindings, prototype []byte) error {
	pgm := *program
	pgm.VS, pgm.Inputs = s.paged.vertex, s.paged.inputs
	for i := range s.chunks {
		list := s.field.pages.chunks[i].directList(program.DepthOnly)
		if list.count == 0 {
			continue
		}
		ch := &s.chunks[i]
		if err := b.DrawPaged(ch.visibility, &pgm, mesh.Mesh, bindings, prototype[mat4Size:]); err != nil {
			return err
		}
		if !program.DepthOnly {
			b.countStatic(group, program, list.count, ch.visibility.Visible(), 4, ch.key.indexCount)
			b.detail.stats.Static.IndirectDraws++
		}
	}
	return nil
}
