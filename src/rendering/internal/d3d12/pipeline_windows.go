//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	_ "embed"
	"errors"
	"unsafe"
)

// Compile offline. The vertex shader carries the serialized root signature
// so deployment needs neither DXC nor a shader source tree.
//go:generate dxc -T vs_6_0 -E vertexMain -force-rootsig-ver rootsig_1_0 -Qstrip_reflect -Fo textured.vs.dxil textured.hlsl
//go:generate dxc -T ps_6_0 -E pixelMain -Qstrip_reflect -Fo textured.ps.dxil textured.hlsl

//go:embed textured.vs.dxil
var texturedVS []byte

//go:embed textured.ps.dxil
var texturedPS []byte

var (
	iidRootSignature = guid("c54a6b66-72df-4ee8-8be5-a946a1429214")
	iidPipelineState = guid("765a30f3-f624-4c6f-a828-ace948622445")
)

type Vertex struct {
	Position [3]float32
	UV       [2]float32
	Color    [4]float32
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

func (d *Device) initPipeline() error {
	var p pipeline
	hr := call(d.device, 16, 0, uintptr(unsafe.Pointer(&texturedVS[0])), uintptr(len(texturedVS)),
		uintptr(unsafe.Pointer(iidRootSignature)), uintptr(unsafe.Pointer(&p.signature)))
	if err := check(hr, "CreateRootSignature"); err != nil {
		return err
	}

	// DXGI_FORMAT_R32G32B32_FLOAT, R32G32_FLOAT, R32G32B32A32_FLOAT.
	inputs := [...]inputElement{
		{semantic: unsafe.StringData("POSITION\x00"), format: 6},
		{semantic: unsafe.StringData("TEXCOORD\x00"), format: 16, offset: uint32(unsafe.Offsetof(Vertex{}.UV))},
		{semantic: unsafe.StringData("COLOR\x00"), format: 2, offset: uint32(unsafe.Offsetof(Vertex{}.Color))},
	}
	stencilKeep := [4]uint32{1, 1, 1, 8} // KEEP, KEEP, KEEP, ALWAYS
	desc := graphicsPipelineDesc{
		root:       p.signature,
		vs:         shaderBytecode{&texturedVS[0], uintptr(len(texturedVS))},
		ps:         shaderBytecode{&texturedPS[0], uintptr(len(texturedPS))},
		sampleMask: ^uint32(0),
		raster:     rasterizer{fill: 3, cull: 1, clip: 1}, // solid, two-sided
		depth: depthStencil{enabled: 1, write: 1, compare: 4, // LESS_EQUAL
			readMask: 0xff, writeMask: 0xff, front: stencilKeep, back: stencilKeep},
		inputs: &inputs[0], inputCount: uint32(len(inputs)),
		topology:    3, // D3D12_PRIMITIVE_TOPOLOGY_TYPE_TRIANGLE
		targetCount: 1, formats: [8]uint32{formatRGBA8UNorm}, depthFormat: formatDepth, samples: 1,
	}
	desc.targets[0] = targetBlend{src: 2, dst: 1, op: 1, srcAlpha: 2, dstAlpha: 1, opAlpha: 1, mask: 0xf}
	hr = call(d.device, 10, uintptr(unsafe.Pointer(&desc)), uintptr(unsafe.Pointer(iidPipelineState)), uintptr(unsafe.Pointer(&p.state)))
	if err := check(hr, "CreateGraphicsPipelineState (textured, shader model 6.0)"); err != nil {
		p.close()
		return err
	}
	d.pipeline = p
	return nil
}

// Draw submits one opaque triangle list between Begin and End. The command
// list copies the root constants before returning. No Go pointer is retained.
func (d *Device) Draw(mesh *Mesh, tex *Texture, mvp [16]float32, tint, uvs [4]float32) error {
	if !d.recording {
		return errors.New("D3D12 draw outside frame")
	}
	if mesh == nil || mesh.buffer == 0 || tex == nil || tex.heap == 0 || tex.image == 0 {
		return errors.New("D3D12 draw requires a mesh and texture")
	}
	constants := struct {
		mvp       [16]float32
		tint, uvs [4]float32
		nearest   uint32
	}{mvp, tint, uvs, 0}
	if !tex.linear {
		constants.nearest = 1
	}
	call(d.list, 25, d.pipeline.state)     // SetPipelineState
	call(d.list, 30, d.pipeline.signature) // SetGraphicsRootSignature
	call(d.list, 36, 0, unsafe.Sizeof(constants)/4, uintptr(unsafe.Pointer(&constants)), 0)
	tex.bind(d.list, 1)
	call(d.list, 20, 4) // IASetPrimitiveTopology(TRIANGLELIST)
	if count := mesh.bind(d.list); count != 0 {
		call(d.list, 13, uintptr(count), 1, 0, 0, 0) // DrawIndexedInstanced
	} else {
		call(d.list, 12, uintptr(mesh.vertexCount), 1, 0, 0) // DrawInstanced
	}
	return nil
}
