//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"encoding/binary"
	"fmt"
	"math"
	"slices"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/internal/d3d12"
	"kaijuengine.com/rendering/textures"
)

type direct3D struct{ *d3d12.Device }

func newD3D12(window RenderingContainer, w, h int32, warp bool) (frameBackend, error) {
	dev, err := d3d12.New(uintptr(window.PlatformWindow()), int(w), int(h), warp)
	if err != nil {
		return nil, err
	}
	return &direct3D{dev}, nil
}

type directMesh struct {
	*d3d12.Mesh
	// A queued vertex-only refresh reuses the original topology.
	indices []uint32
}

func (b *direct3D) uploadMesh(m *Mesh, verts []Vertex, indices []uint32) error {
	vertices := make([]d3d12.Vertex, len(verts))
	for i, v := range verts {
		vertices[i] = d3d12.Vertex{
			Position: [3]float32{float32(v.Position[0]), float32(v.Position[1]), float32(v.Position[2])},
			UV:       [2]float32{float32(v.UV0[0]), float32(v.UV0[1])},
			Color:    [4]float32{float32(v.Color[0]), float32(v.Color[1]), float32(v.Color[2]), float32(v.Color[3])},
		}
	}
	old, _ := m.MeshId.native.(*directMesh)
	if old != nil && len(indices) == 0 {
		indices = old.indices
	} else {
		indices = slices.Clone(indices)
	}
	mesh, err := b.NewMesh(vertices, indices)
	if err != nil {
		return err
	}
	if old != nil {
		old.Close()
	}
	m.MeshId = MeshId{native: &directMesh{mesh, indices}, vertexCount: uint32(len(vertices)), indexCount: uint32(len(indices))}
	if old == nil {
		m.resetVertexHistory()
	} else {
		m.captureVertexUpdate(verts)
	}
	return nil
}

func (b *direct3D) uploadTexture(t *Texture, data *textures.TextureData) error {
	if data.InternalFormat != textures.TextureInputTypeRgba8 || data.Dimensions != textures.TextureDimensions2 {
		return fmt.Errorf("D3D12 requires a 2D RGBA8 texture")
	}
	w, h := data.Width, data.Height
	if w == 0 && h == 0 {
		w, h = t.Width, t.Height
	}
	tex, err := b.NewTexture(data.Mem, w, h, t.Filter != textures.TextureFilterNearest)
	if err != nil {
		return err
	}
	t.TextureId = TextureId{native: tex, Width: w, Height: h, LayerCount: 1, MipLevels: 1}
	return nil
}

func unlitVector(src []byte) (out [4]float32) {
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(src[4*i:]))
	}
	return
}

func (b *direct3D) draw(group *DrawInstanceGroup, view RenderViewFrame, vp matrix.Mat4) error {
	state := group.viewStates[view.Key()]
	if state == nil || state.visibleCount == 0 {
		return nil
	}
	mat := group.MaterialInstance
	// ShaderDataUnlit follows its model matrix with a tint, UV rectangle and flags.
	const tintOffset = mat4Size
	const uvOffset = tintOffset + vec4Size
	const stride = uvOffset + vec4Size + uint32Size
	if mat == nil || len(mat.Textures) != 1 || mat.Textures[0] == nil || group.instanceSize != stride || group.static != nil {
		return fmt.Errorf("D3D12 requires one opaque unlit texture and standard unlit instance data")
	}
	mesh, _ := group.Mesh.MeshId.native.(*directMesh)
	tex, _ := mat.Textures[0].TextureId.native.(*d3d12.Texture)
	// Upload may be deferred by the cache budget.
	if mesh == nil || tex == nil {
		return nil
	}
	// The capture packer always provides tightly-packed 32-bit records,
	// including in F64 builds. Do not read live transforms on the render thread.
	raw := state.frameData.raw
	for range state.visibleCount {
		model := readMat4(raw)
		mvp := packMat4(matrix.Mat4Multiply(model, vp))
		if err := b.Draw(mesh.Mesh, tex, mvp, unlitVector(raw[tintOffset:]), unlitVector(raw[uvOffset:])); err != nil {
			return err
		}
		raw = raw[group.instanceSize:]
	}
	return nil
}
