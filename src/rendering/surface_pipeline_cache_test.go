// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"testing"
	"unsafe"

	vk "kaijuengine.com/rendering/vulkan"
)

func TestSurfacePipelineSharing(t *testing.T) {
	var cache surfacePipelineCache
	pass := new(RenderPass)
	state := ShaderPipelineDataCompiled{Name: "first", ColorBlendAttachments: make([]ShaderPipelineColorBlendAttachmentsCompiled, 3)}
	layout := []DescriptorSetLayoutStructureType{{Binding: 12, Count: 1}}
	bindings := []vk.VertexInputBindingDescription{{Stride: 64}}
	attrs := []vk.VertexInputAttributeDescription{{Location: 1}}
	vertex, fragment := []byte{1}, []byte{2}
	builds := 0
	acquire := func(allow bool) ShaderId {
		var id ShaderId
		ok := cache.acquire(&id, pass, &state, layout, bindings, attrs, vertex, fragment, func() bool {
			builds++
			if !allow {
				return false
			}
			id.graphicsPipeline.Handle = unsafe.Pointer(new(int))
			id.shortSurfacePipeline.Handle = unsafe.Pointer(new(int))
			id.pipelineLayout.Handle = unsafe.Pointer(new(int))
			return true
		})
		if ok != allow {
			t.Fatal("unexpected pipeline creation result")
		}
		return id
	}
	if bad := acquire(false); bad.sharedSurface != nil || len(cache.entries) != 0 {
		t.Fatal("cached a failed creation")
	}
	a := acquire(true)
	state.Name = "second"
	b := acquire(true)
	if builds != 2 || a.sharedSurface == nil || b.sharedSurface != a.sharedSurface || !a.pipelineLayout.IsValid() || a.pipelineLayout != b.pipelineLayout ||
		a.graphicsPipeline != b.graphicsPipeline || a.shortSurfacePipeline != b.shortSurfacePipeline {
		t.Fatal("expected identical immutable pipeline state to be shared")
	}
	// Mutations also check that no caller-owned backing array is retained.
	checkDistinct := func(field string) {
		t.Helper()
		id := acquire(true)
		if id.sharedSurface == a.sharedSurface || !cache.release(id.sharedSurface) {
			t.Fatalf("incorrect sharing for %s", field)
		}
	}
	fragment[0]++
	checkDistinct("fragment")
	fragment[0]--
	vertex[0]++
	checkDistinct("vertex")
	vertex[0]--
	layout[0].Count++
	checkDistinct("descriptor layout")
	layout[0].Count--
	bindings[0].Stride++
	checkDistinct("stride")
	bindings[0].Stride--
	attrs[0].Offset++
	checkDistinct("attribute offset")
	attrs[0].Offset--
	state.ColorBlendAttachments[1].BlendEnable = true
	checkDistinct("blend")
	state.ColorBlendAttachments[1].BlendEnable = false
	state.DepthStencil.DepthWriteEnable = true
	checkDistinct("depth")
	state.DepthStencil.DepthWriteEnable = false
	state.PushConstant.Size = 4
	checkDistinct("push constants")
	state.PushConstant.Size = 0
	state.GraphicsPipeline.Subpass++
	checkDistinct("subpass")
	state.GraphicsPipeline.Subpass--
	old := pass
	pass = new(RenderPass)
	checkDistinct("render pass")
	pass = old
	if cache.release(a.sharedSurface) {
		t.Fatal("premature destruction")
	}
	c := acquire(true)
	if c.sharedSurface != b.sharedSurface || cache.release(c.sharedSurface) ||
		!cache.release(b.sharedSurface) || len(cache.entries) != 0 {
		t.Fatal("expected one final release after the last live owner")
	}
}
