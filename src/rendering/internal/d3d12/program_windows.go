//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"errors"
	"fmt"
	"slices"
	"syscall"
	"unsafe"

	"kaijuengine.com/rendering/dxil"
)

// Input describes a TEXCOORD semantic in the mesh (slot zero) or per-instance
// stream (slot one). The shader compiler flattens matrix columns into locations.
type Input struct {
	Location, Format, Slot, Offset uint32
}

// UI blend modes use coverage alpha, unlike additive world particles.
type UIBlend uint8

const (
	UIOver UIBlend = iota
	UIAdd
	UIMultiply
)

type Program struct {
	UIBlend                                          UIBlend
	mipFormat                                        uint32
	Points, Lines, Wireframe                         bool
	DepthCompare                                     uint32
	Distortion, Motion                               bool
	VS, PS                                           []byte // immutable for the lifetime of the program
	Inputs                                           []Input
	Blend, NoDepthWrite, NoDepthTest, Cull, FrontCCW bool
	OIT, DepthOnly, Integer, Selection, Additive     bool
}

// Bindings are keyed by the original descriptor binding numbers, before the
// shader compiler maps arrays to disjoint HLSL register ranges in space zero.
type Bindings struct {
	placementSource        uintptr
	staticTail             []byte
	Textured               []TexturedRange
	geometry               *GeometryDraw
	InstanceCapacity       int // reserved bytes for variable-length instance streams
	MaxAnisotropy          int // per-view material filtering cap
	FirstIndex, IndexCount uint32
	InstanceCount          uint32 // storage-only draws without a slot-one vertex stream
	Globals                []byte
	Push                   []byte
	Textures               map[uint32][]*Texture
	Cubes                  map[uint32]int
	Buffers                map[uint32][]byte
	post                   *cameraBuffer
	Sky                    *SkyField
	Probes                 *SkyField
	LocalLights            *LocalLightBuffer
}

type binding struct {
	index, count uint32
	dimension    uint32
}

const (
	viewBuffer = 1
	view2D     = 4
	viewCube   = 9
)

// Cache only immutable layout and shader identity. Resource content, including
// the identities of material textures, can change on every draw.
type pipelineKey struct {
	uiBlend                                             UIBlend
	paged                                               bool
	mipFormat                                           uint32
	points, lines, wireframe                            bool
	depthCompare                                        uint32
	probeCount                                          uint32
	distortion, motion                                  bool
	vs, ps                                              [32]byte
	blend, noDepthWrite, noDepthTest, cull, frontCCW    bool
	oit, depthOnly, integer, world, selection, additive bool
	inputs                                              [32]Input
	bindings                                            [32]binding
	inputCount, bindingCount                            int
}

func (g *graphicsCache) keyFor(p *Program, b Bindings) (pipelineKey, error) {
	var k pipelineKey
	if p == nil || len(p.VS) == 0 || len(p.PS) == 0 && !p.DepthOnly || p.DepthOnly && p.OIT || len(p.Inputs) > len(k.inputs) {
		return k, errors.New("invalid D3D12 shader program")
	}
	k.vs, k.ps = g.digest(p.VS), g.digest(p.PS)
	k.paged = b.placementSource != 0
	k.oit, k.depthOnly, k.integer = p.OIT, p.DepthOnly, p.Integer
	k.points = p.Points
	k.lines, k.wireframe, k.depthCompare = p.Lines, p.Wireframe, p.DepthCompare
	k.mipFormat = p.mipFormat
	k.motion = p.Motion
	k.selection = p.Selection
	k.additive = p.Additive
	k.uiBlend = p.UIBlend
	k.distortion = p.Distortion
	k.blend, k.noDepthWrite, k.noDepthTest, k.cull, k.frontCCW = p.Blend, p.NoDepthWrite, p.NoDepthTest, p.Cull, p.FrontCCW
	k.inputCount = copy(k.inputs[:], p.Inputs)
	var occupied uint32
	for _, input := range p.Inputs {
		if (input.Slot > 1 && !(k.paged && input.Slot == 2)) || input.Format == 0 || input.Location >= 32 || occupied&(1<<input.Location) != 0 {
			return k, fmt.Errorf("invalid D3D12 vertex input %+v", input)
		}
		occupied |= 1 << input.Location
	}
	add := func(index uint32, count int, dimension uint32) error {
		if index >= 1<<27 || count <= 0 || count > 32 || k.bindingCount == len(k.bindings) {
			return fmt.Errorf("invalid D3D12 resource binding %d, count %d", index, count)
		}
		k.bindings[k.bindingCount] = binding{index, uint32(count), dimension}
		k.bindingCount++
		return nil
	}
	for i, textures := range b.Textures {
		if err := add(i, len(textures), view2D); err != nil {
			return k, err
		}
	}
	for i, count := range b.Cubes {
		if err := add(i, count, viewCube); err != nil {
			return k, err
		}
	}
	for i := range b.Buffers {
		if err := add(i, 1, viewBuffer); err != nil {
			return k, err
		}
	}
	list := k.bindings[:k.bindingCount]
	slices.SortFunc(list, func(a, b binding) int { return int(a.index) - int(b.index) })
	for i := 1; i < len(list); i++ {
		if list[i-1].index == list[i].index {
			return k, fmt.Errorf("duplicate D3D12 binding %d", list[i].index)
		}
	}
	return k, nil
}

// D3D12_DESCRIPTOR_RANGE and D3D12_ROOT_PARAMETER (x64). The union stores
// either a descriptor table or a b0 root descriptor (both fields zero).
type descriptorRange struct {
	kind, count, register, space, offset uint32
}
type rootParameter struct {
	kind       uint32
	_          uint32
	count      uint32
	space      uint32
	ranges     *descriptorRange
	visibility uint32
}
type rootDescription struct {
	count          uint32
	params         *rootParameter
	samplers       uint32
	staticSamplers uintptr
	flags          uint32
}

// Root parameter 0 is the global CBV, 1 push data, 2 the SRV table and 3 the sampler
// table. Omit trailing tables when there are no resources for them.
func (d *Device) graphicsSignature(bindings []binding, paged bool) (uintptr, error) {
	params := []rootParameter{{kind: 2}, {kind: 2, space: 1}}
	for _, kind := range []uint32{0, 3} { // SRV, SAMPLER
		var ranges []descriptorRange
		for _, b := range bindings {
			if kind == 3 && b.dimension == viewBuffer {
				continue
			}
			ranges = append(ranges, descriptorRange{kind: kind, count: b.count, register: dxil.Register(b.index), offset: ^uint32(0)})
		}
		if len(ranges) != 0 {
			params = append(params, rootParameter{count: uint32(len(ranges)), ranges: &ranges[0]})
		}
	}
	if paged {
		// The paged vertex variants use raw SRVs at set 1. Both host and
		// local bindings reference the same immutable D3D12 source.
		params = append(params, rootParameter{kind: 3, space: 1}, rootParameter{kind: 3, count: dxil.Register(1), space: 1})
	}
	return d.createSignature(rootDescription{count: uint32(len(params)), params: &params[0], flags: 1}) // ALLOW_INPUT_ASSEMBLER_INPUT_LAYOUT
}

func (d *Device) createDesktopSignature(desc rootDescription) (uintptr, error) {
	serialize, err := d.d3d12.Lookup("D3D12SerializeRootSignature")
	if err != nil {
		return 0, err
	}
	var blob, diag uintptr
	hr, _, _ := syscall.SyscallN(serialize, uintptr(unsafe.Pointer(&desc)), 1, uintptr(unsafe.Pointer(&blob)), uintptr(unsafe.Pointer(&diag)))
	defer release(blob)
	defer release(diag)
	if err := check(hr, "D3D12SerializeRootSignature"); err != nil {
		if diag != 0 {
			address := scalarCall(diag, 3)
			ptr := *(*unsafe.Pointer)(unsafe.Pointer(&address))
			return 0, fmt.Errorf("%w: %s", err, unsafe.Slice((*byte)(ptr), scalarCall(diag, 4)))
		}
		return 0, err
	}
	var signature uintptr
	hr = call(d.device, 16, 0, call(blob, 3), call(blob, 4), uintptr(unsafe.Pointer(iidRootSignature)), uintptr(unsafe.Pointer(&signature)))
	return signature, check(hr, "CreateRootSignature")
}

func (d *Device) graphicsPipeline(k *pipelineKey, p *Program) (pipeline, error) {
	if cached, ok := d.graphics.states[*k]; ok {
		return cached, nil
	}
	sig, err := d.graphicsSignature(k.bindings[:k.bindingCount], k.paged)
	if err != nil {
		return pipeline{}, err
	}
	inputs := make([]inputElement, len(p.Inputs))
	for i, a := range p.Inputs {
		rate := min(a.Slot, 1)
		inputs[i] = inputElement{semantic: unsafe.StringData("TEXCOORD\x00"), semanticIndex: a.Location, format: a.Format, slot: a.Slot, offset: a.Offset, classification: rate, stepRate: rate}
	}
	keep := [4]uint32{1, 1, 1, 8}
	desc := graphicsPipelineDesc{
		root:       sig,
		vs:         shaderBytecode{&p.VS[0], uintptr(len(p.VS))},
		ps:         shaderBytecode{unsafe.SliceData(p.PS), uintptr(len(p.PS))},
		sampleMask: ^uint32(0),
		raster:     rasterizer{fill: 3, cull: 1, clip: 1},
		depth:      depthStencil{enabled: 1, write: 1, compare: 4, readMask: 0xff, writeMask: 0xff, front: keep, back: keep},
		inputs:     unsafe.SliceData(inputs), inputCount: uint32(len(inputs)),
		topology: 3, targetCount: 1, formats: [8]uint32{formatRGBA8UNorm}, depthFormat: formatDepth, samples: 1,
	}
	if p.DepthCompare != 0 {
		desc.depth.compare = p.DepthCompare
	}
	if p.Wireframe {
		desc.raster.fill = 2
	}
	if p.Points {
		desc.topology = 1
	} else if p.Lines {
		desc.topology = 2
	}
	if p.Cull {
		desc.raster.cull = 3
	}
	if p.FrontCCW {
		desc.raster.counterClockwise = 1
	}
	if p.NoDepthTest {
		desc.depth.enabled = 0
	}
	if p.NoDepthTest || p.NoDepthWrite {
		desc.depth.write = 0
	}
	desc.targets[0] = targetBlend{src: 2, dst: 1, op: 1, srcAlpha: 2, dstAlpha: 1, opAlpha: 1, mask: 0xf}
	if p.Blend {
		desc.targets[0] = targetBlend{blend: 1, src: 5, dst: 6, op: 1, srcAlpha: 2, dstAlpha: 6, opAlpha: 1, mask: 0xf}
		switch p.UIBlend {
		case UIAdd:
			desc.targets[0].dst = 2 // SRC_ALPHA, ONE
		case UIMultiply:
			// DEST_COLOR, INV_SRC_ALPHA with unchanged destination coverage.
			desc.targets[0].src = 9
			desc.targets[0].srcAlpha, desc.targets[0].dstAlpha = 1, 2
		}
	}
	if p.Additive {
		desc.targets[0] = targetBlend{blend: 1, src: 2, dst: 2, op: 1, srcAlpha: 1, dstAlpha: 2, opAlpha: 1, mask: 7}
	}
	if p.Distortion {
		desc.formats[0] = 34 // R16G16_FLOAT signed pixel offsets
		desc.targets[0] = targetBlend{blend: 1, src: 2, dst: 2, op: 1, srcAlpha: 1, dstAlpha: 2, opAlpha: 1, mask: 3}
	}
	if p.Additive || p.Distortion {
		desc.depth.write, desc.depth.compare = 0, 2
		if d.reversedZ {
			desc.depth.compare = 5 // GREATER
		}
	}
	if p.Integer {
		desc.formats[0] = formatR32Uint
		desc.targets[0].blend = 0
	}
	if p.Selection {
		desc.formats[0] = worldFormats[1]
		desc.targets[0].blend, desc.targets[0].mask = 0, 8
		desc.depth.enabled, desc.depth.write, desc.depthFormat = 0, 0, 0
	}
	if k.motion {
		desc.formats[0] = 10
		if p.Additive {
			// Particles sum weighted velocities and coverage in front of the
			// opaque surface. Retain the additive pipeline's depth test.
			desc.targets[0].srcAlpha, desc.targets[0].mask = 2, 0xf
		} else {
			desc.depth.write, desc.depth.compare = 0, 3 // EQUAL against the stored opaque depth
		}
	}
	if k.world {
		desc.targetCount = 3
		copy(desc.formats[:], worldFormats[:])
		if p.Blend || p.Additive {
			// Blended overlays affect radiance, leaving normal and position intact.
			desc.independentBlend = 1
			for i := 1; i < 3; i++ {
				desc.targets[i] = desc.targets[0]
				desc.targets[i].mask = 0
			}
		}
	}
	if k.probeCount != 0 {
		desc.targetCount = k.probeCount
		for i := range k.probeCount {
			desc.formats[i] = probeFormat(k.probeCount)
		}
		desc.targets[0].blend = 0
		if k.probeCount == 3 {
			// Coverage adds one count per surviving fragment.
			desc.targets[0] = targetBlend{blend: 1, src: 2, dst: 2, op: 1, srcAlpha: 2, dstAlpha: 2, opAlpha: 1, mask: 0xf}
		}
	}
	if p.mipFormat != 0 {
		desc.formats[0] = p.mipFormat
		desc.depthFormat = 0
	}
	if p.DepthOnly {
		desc.targetCount, desc.formats[0] = 0, 0
		desc.raster.slope = 1.5
	}
	if p.OIT {
		desc.targetCount, desc.independentBlend, desc.depth.write = 2, 1, 0
		desc.formats[0], desc.formats[1] = 10, 54 // R16G16B16A16_FLOAT, R16_FLOAT
		// Add weighted RGBA and multiply revealage by (1 - src.r).
		desc.targets[0] = targetBlend{blend: 1, src: 2, dst: 2, op: 1, srcAlpha: 2, dstAlpha: 2, opAlpha: 1, mask: 0xf}
		desc.targets[1] = targetBlend{blend: 1, src: 1, dst: 4, op: 1, srcAlpha: 1, dstAlpha: 2, opAlpha: 1, mask: 1}
	}
	state := pipeline{signature: sig}
	hr := call(d.device, 10, uintptr(unsafe.Pointer(&desc)), uintptr(unsafe.Pointer(iidPipelineState)), uintptr(unsafe.Pointer(&state.state)))
	if err := check(hr, "CreateGraphicsPipelineState (DXIL)"); err != nil {
		state.close()
		return pipeline{}, err
	}
	if d.graphics.states == nil {
		d.graphics.states = make(map[pipelineKey]pipeline)
	}
	d.graphics.states[*k] = state
	return state, nil
}

// PrepareWorldProgram fills the same graphics cache used by drawProgram.
func (d *Device) PrepareWorldProgram(p *Program, b Bindings) error {
	k, err := d.graphics.keyFor(p, b)
	if err != nil {
		return err
	}
	k.world = !p.OIT && !p.DepthOnly && !p.Integer && !p.Selection && !p.Distortion && !p.Motion
	_, err = d.graphicsPipeline(&k, p)
	return err
}
