// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"crypto/sha256"
	"reflect"
	"slices"
	"sync"
	"weak"

	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
)

// Material Studio instances have different property identities, but may
// compile to the same program. Share only immutable native pipelines, never
// shader objects, descriptor sets, draw order or material parameters.
type surfacePipelineCache struct {
	mu      sync.Mutex
	entries map[surfaceProgram][]*surfacePipelinePair
}

type surfaceProgram struct {
	pass             weak.Pointer[RenderPass]
	handle           vk.RenderPass
	vertex, fragment [sha256.Size]byte
}

type surfacePipelinePair struct {
	program        surfaceProgram
	state          ShaderPipelineDataCompiled
	layout         []DescriptorSetLayoutStructureType
	bindings       []vk.VertexInputBindingDescription
	attributes     []vk.VertexInputAttributeDescription
	full, short    gpu_types.Pipeline
	pipelineLayout gpu_types.PipelineLayout
	refs           int
}

// Called only for unspecialized main vertex/fragment stages with dynamic
// viewport and scissor. Retain the original pipeline layout with the pair
// until the last user retires, including on Vulkan 1.0 devices.
func (c *surfacePipelineCache) acquire(id *ShaderId, pass *RenderPass, state *ShaderPipelineDataCompiled,
	layout []DescriptorSetLayoutStructureType, bindings []vk.VertexInputBindingDescription,
	attrs []vk.VertexInputAttributeDescription, vertex, fragment []byte, create func() bool) bool {
	key := surfaceProgram{weak.Make(pass), pass.Handle, sha256.Sum256(vertex), sha256.Sum256(fragment)}
	config := *state
	config.Name = "" // A label does not affect Vulkan state.
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, pair := range c.entries[key] {
		if slices.Equal(layout, pair.layout) && slices.Equal(bindings, pair.bindings) &&
			slices.Equal(attrs, pair.attributes) && reflect.DeepEqual(config, pair.state) {
			pair.refs++
			id.sharedSurface = pair
			id.pipelineLayout = pair.pipelineLayout
			id.graphicsPipeline, id.shortSurfacePipeline = pair.full, pair.short
			return true
		}
	}
	if !create() {
		return false
	}
	if c.entries == nil {
		c.entries = make(map[surfaceProgram][]*surfacePipelinePair)
	}
	// The static input variants may rewrite the caller's slices next.
	config.ColorBlendAttachments = slices.Clone(config.ColorBlendAttachments)
	pair := &surfacePipelinePair{
		program: key, state: config, layout: slices.Clone(layout),
		bindings: slices.Clone(bindings), attributes: slices.Clone(attrs),
		full: id.graphicsPipeline, short: id.shortSurfacePipeline, pipelineLayout: id.pipelineLayout, refs: 1,
	}
	c.entries[key] = append(c.entries[key], pair)
	id.sharedSurface = pair
	return true
}

// Only the last owner destroys both pipelines and their layout after the GPU drain.
func (c *surfacePipelineCache) release(pair *surfacePipelinePair) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	pair.refs--
	if pair.refs != 0 {
		return false
	}
	bucket := c.entries[pair.program]
	i := slices.Index(bucket, pair)
	if len(bucket) == 1 {
		delete(c.entries, pair.program)
	} else {
		c.entries[pair.program] = slices.Delete(bucket, i, i+1)
	}
	return true
}
