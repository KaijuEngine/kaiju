//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"kaijuengine.com/rendering/internal/d3d12"
	"kaijuengine.com/rendering/spirv"
)

// Instances under one ShaderDraw share the material pipeline. Pack adjacent
// texture changes into a single instance stream without changing draw order.
type directTextureBatch struct {
	ranges   []d3d12.TexturedRange
	data     []byte
	geometry d3d12.GeometryDraw
}

func (b *directTextureBatch) collect(groups []DrawInstanceGroup, view RenderViewFrame) (directDraw, bool) {
	clear(b.ranges)
	b.ranges, b.data = b.ranges[:0], b.data[:0]
	b.geometry.Reset()
	var first directDraw
	sameTexture, sameMesh := true, true
	for i := range groups {
		group := &groups[i]
		if group.destroyed || !group.MatchesLayer(view.LayerMask()) {
			continue
		}
		state := group.viewStates[view.Key()]
		if state == nil || state.frameData.visibleCount == 0 {
			continue
		}
		mat := group.MaterialInstance
		if group.static != nil || group.spriteBatch || group.Mesh.virtual != nil || group.Mesh.MeshId.indexCount == 0 ||
			mat.Shader == nil || len(mat.Textures) != 1 || mat.Textures[0] == nil {
			return directDraw{}, false
		}
		tex, ok := mat.Textures[0].native.(*d3d12.Texture)
		if !ok || tex == nil {
			return directDraw{}, false
		}
		if first.group == nil {
			if !singleTextureProgram(&mat.Shader.data) {
				return directDraw{}, false
			}
			first = directDraw{group: group, state: state, batch: b}
		} else if first.group.instanceSize != group.instanceSize || first.group.MaterialInstance.Shader != mat.Shader {
			return directDraw{}, false
		}
		if len(b.ranges) > 0 {
			sameMesh = sameMesh && first.group.Mesh == group.Mesh
			sameTexture = sameTexture && tex == b.ranges[0].Texture
			if !sameMesh && !sameTexture {
				return directDraw{}, false
			}
		}
		f := &state.frameData
		if group.instanceSize <= 0 || f.visibleCount > len(f.raw)/group.instanceSize || len(f.bound) != 0 {
			return directDraw{}, false
		}
		if sameTexture {
			mesh, _ := group.Mesh.MeshId.native.(*directMesh)
			if mesh == nil || b.geometry.AddInstances(mesh.Mesh, uint32(first.count), uint32(f.visibleCount)) != nil {
				return directDraw{}, false
			}
		}
		b.data = append(b.data, f.raw[:f.visibleCount*group.instanceSize]...)
		b.ranges = append(b.ranges, d3d12.TexturedRange{Texture: tex, Count: uint32(f.visibleCount)})
		first.count += f.visibleCount
	}
	if sameMesh {
		b.geometry.Reset()
	}
	return first, len(b.ranges) > 1
}

func singleTextureProgram(sd *ShaderDataCompiled) bool {
	found := false
	for _, stage := range sd.LayoutGroups {
		for _, l := range stage.Layouts {
			if l.Binding < 0 || l.Source == "in" || l.Source == "out" {
				continue
			}
			if l.Binding == 0 && l.Kind == spirv.UniformBuffer {
				continue
			}
			if l.Set > 0 || l.Binding != 1 || l.Kind != spirv.CombinedImageSampler || l.Type != "sampler2D" || l.Count != 1 {
				return false
			}
			found = true
		}
	}
	return found
}
