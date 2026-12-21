//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

var (
	iidRootSignature = guid("c54a6b66-72df-4ee8-8be5-a946a1429214")
	iidPipelineState = guid("765a30f3-f624-4c6f-a828-ace948622445")
)

type Vertex struct {
	Position     [3]float32
	UV           [2]float32
	Color        [4]float32
	Normal       [3]float32
	Tangent      [4]float32
	JointIds     [4]int32
	JointWeights [4]float32
	MorphTarget  [3]float32
}

type pipeline struct {
	signature, state uintptr
}

func (p *pipeline) close() {
	release(p.state)
	release(p.signature)
	*p = pipeline{}
}

// Native D3D12_GRAPHICS_PIPELINE_STATE_DESC and its nested descriptors.
type shaderBytecode struct {
	data *byte
	size uintptr
}

type inputElement struct {
	semantic                                                      *byte
	semanticIndex, format, slot, offset, classification, stepRate uint32
}

type targetBlend struct {
	blend, logic, src, dst, op, srcAlpha, dstAlpha, opAlpha, logicOp uint32
	mask                                                             uint8
}

type rasterizer struct {
	fill, cull, counterClockwise                                        uint32
	depthBias                                                           int32
	clamp, slope                                                        float32
	clip, multisample, antialiasedLine, forcedSampleCount, conservative uint32
}

type depthStencil struct {
	enabled, write, compare, stencil uint32
	readMask, writeMask              uint8
	front, back                      [4]uint32
}

type graphicsPipelineDesc struct {
	root                                    uintptr
	vs, ps, ds, hs, gs                      shaderBytecode
	streamOutput                            [4]uintptr // unused D3D12_STREAM_OUTPUT_DESC
	alphaToCoverage, independentBlend       uint32
	targets                                 [8]targetBlend
	sampleMask                              uint32
	raster                                  rasterizer
	depth                                   depthStencil
	inputs                                  *inputElement
	inputCount                              uint32
	_                                       uint32 // trailing padding of D3D12_INPUT_LAYOUT_DESC
	stripCut, topology, targetCount         uint32
	formats                                 [8]uint32
	depthFormat, samples, quality, nodeMask uint32
	cachedPSO                               [2]uintptr
	flags                                   uint32
}
