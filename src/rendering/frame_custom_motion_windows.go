//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"unsafe"

	"kaijuengine.com/rendering/internal/d3d12"
)

// Programmable motion reconstructs both displaced positions in the vertex
// shader. Each batch starts at SV_InstanceID zero, so give each draw its
// own binding-4 table with offsets relative to the start of that table.
func (b *direct3D) drawCustomMotion(g *GPUDevice, t *gpuTemporal, u *GlobalShaderData) error {
	m := &t.rigid.custom
	viewportUniformLayout.pack(unsafe.Pointer(&b.globals[0]), unsafe.Pointer(u))
	for _, batch := range m.batches {
		mat := batch.material
		if mat.Shader.frameProgram == nil {
			g.Painter.caches.ShaderCache().CreatePending()
			if mat.Shader.frameProgram == nil {
				return fmt.Errorf("D3D12 motion shader unavailable for %s", mat.Id)
			}
		}
		draws := m.draws[batch.first : batch.first+batch.count]
		size := m.drawSize(draws, math.MaxUint32)
		if size == 0 {
			return errors.New("D3D12 motion buffer exceeds shader address range")
		}
		b.motionData = slices.Grow(b.motionData[:0], size)[:size]
		m.packDraws(b.motionData, t.push.previous, draws)
		bindings := d3d12.Bindings{
			Globals: b.globals, InstanceCount: uint32(batch.count),
			Buffers: map[uint32][]byte{jointBinding: b.motionData},
		}
		if len(batch.textures) != 0 {
			textures := make([]*d3d12.Texture, len(batch.textures))
			for i, tex := range batch.textures {
				if tex != nil {
					switch native := tex.native.(type) {
					case *d3d12.Texture:
						textures[i] = native
					case *d3d12.Target:
						textures[i] = native.Sample()
					}
				}
				if textures[i] == nil {
					return fmt.Errorf("D3D12 motion texture %d unavailable for %s", i, mat.Id)
				}
			}
			bindings.Textures = map[uint32][]*d3d12.Texture{1: textures}
		}
		if err := b.drawMotionBatch(mat, batch.mesh, nil, 0, bindings); err != nil {
			return err
		}
	}
	return nil
}
