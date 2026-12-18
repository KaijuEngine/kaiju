/******************************************************************************/
/* shader_draw.go                                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"slices"
	"sort"
	"unsafe"

	"kaijuengine.com/klib"
)

type ShaderDraw struct {
	order            *DrawOrder
	material         *Material
	instanceGroups   []DrawInstanceGroup
	pushConstantData unsafe.Pointer
	occludersFirst   bool
}

func NewShaderDraw(material *Material) ShaderDraw {
	return ShaderDraw{
		material:       material,
		instanceGroups: make([]DrawInstanceGroup, 0),
		occludersFirst: material.depthWritingPBR() && material.renderPass.construction.currentDepth &&
			material.Shader.data.Fragment == "pbr_opaque.frag.spv",
	}
}

func (s *ShaderDraw) AddInstanceGroup(group DrawInstanceGroup) {
	// Feed the current-frame pyramid solid geometry even when the scene
	// interleaves large instance fields with terrain and architecture.
	// The dedicated opaque material opts into reordering equal-depth ties.
	// Insert once at registration, keeping both partitions in author order.
	if s.occludersFirst {
		i := len(s.instanceGroups)
		for i > 0 && s.instanceGroups[i-1].sort > group.sort {
			i--
		}
		if !group.shadowCaster && group.EffectiveLayer() == RenderLayerWorld && !group.currentDepthCandidate() {
			for i > 0 {
				prev := &s.instanceGroups[i-1]
				if prev.sort != group.sort || prev.EffectiveLayer() != RenderLayerWorld || !prev.currentDepthCandidate() {
					break
				}
				i--
			}
		}
		s.instanceGroups = slices.Insert(s.instanceGroups, i, group)
		return
	}
	s.instanceGroups = append(s.instanceGroups, group)
	sort.Slice(s.instanceGroups, func(i, j int) bool {
		return s.instanceGroups[i].sort < s.instanceGroups[j].sort
	})
}

func (s *ShaderDraw) Filter(filter func(*DrawInstanceGroup) bool) []*DrawInstanceGroup {
	selected := make([]*DrawInstanceGroup, 0, len(s.instanceGroups))
	for i := range s.instanceGroups {
		if filter(&s.instanceGroups[i]) {
			selected = append(selected, &s.instanceGroups[i])
		}
	}
	return selected
}

func (s *ShaderDraw) Destroy(device *GPUDevice) {
	for i := range s.instanceGroups {
		s.instanceGroups[i].Destroy(device)
	}
	s.material = nil
	s.instanceGroups = klib.WipeSlice(s.instanceGroups)
}

func (s *ShaderDraw) Clear() {
	for i := range s.instanceGroups {
		s.instanceGroups[i].Clear()
	}
}
