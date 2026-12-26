// Copyright (c) 2015-present Brent Farris. MIT License.

package spirv

import (
	"encoding/binary"
	"slices"
)

// ReuseBindings recognizes a restricted, inlined Vulkan graphics stage with
// no clock access or effects outside its normal raster outputs. The caller
// must prove ownership and equality of every returned descriptor (including
// unused declarations), all other globals, vertex and draw inputs and raster
// state. Run on both actual pipeline stages. As with FragmentOutputW, this
// assumes valid SPIR-V, defined shader execution and a fixed device/pipeline.
// It is not a bytecode validator or a cross-driver reproducibility guarantee.
func ReuseBindings(data []byte, stage ExecutionModel) ([]Descriptor, bool) {
	return reuseBindings(data, stage, false, false)
}

// ReuseShadowBindings is the same proof, requiring the renderer's single
// uint32 projection push at offset 0 on the vertex stage. The caller must
// include the exact pushed word for each face or cascade in the comparison.
func ReuseShadowBindings(data []byte, stage ExecutionModel) ([]Descriptor, bool) {
	return reuseBindings(data, stage, true, false)
}

func reuseBindings(data []byte, stage ExecutionModel, shadow, tile bool) ([]Descriptor, bool) {
	if stage != Vertex && stage != Fragment || len(data) < 20 || len(data) > 256<<10 ||
		binary.LittleEndian.Uint32(data) != magicNumber {
		return nil, false
	}
	m, err := Parse(data)
	if err != nil || len(m.entries) != 1 || m.Bound > uint32(len(data)/4) {
		return nil, false
	}
	iface, err := m.Reflect("main", stage)
	if err != nil || len(iface.SpecializationConstants) != 0 {
		return nil, false
	}
	if shadow && stage == Vertex {
		if len(iface.PushConstants) != 1 {
			return nil, false
		}
		b := iface.PushConstants[0].Block
		if b.Start != 0 || b.End != 4 || b.Unresolved || len(b.Type.Members) != 1 || b.Type.Members[0].Type.Kind != Uint {
			return nil, false
		}
	} else if len(iface.PushConstants) != 0 {
		return nil, false
	}
	var input uint32
	if tile {
		input = tileInput(iface)
		if input == 0 {
			return nil, false
		}
	}
	globals, ok := reuseGlobals(iface.Descriptors, input)
	if !ok {
		return nil, false
	}
	for _, input := range iface.Inputs {
		if b := input.BuiltIn; b != nil {
			if tile && *b == builtInHelperInvocation {
				continue // tileRead checks the sole use in the subpassLoad guard.
			}
			// VertexIndex, InstanceIndex and FragCoord are functions of
			// the same draw and raster. No helper, subgroup or sample IDs.
			if stage == Vertex && *b != 42 && *b != 43 || stage == Fragment && *b != 15 {
				return nil, false
			}
		}
	}
	words := make([]uint32, len(data)/4)
	for i := range words {
		words[i] = binary.LittleEndian.Uint32(data[4*i:])
	}
	start := m.defs[iface.EntryPoint.ID].offset
	if !m.reuseHeader(words[5:start], iface, input) ||
		!m.reuseBody(words[start+int(words[start]>>16):], iface, globals, tile) {
		return nil, false
	}
	if tile {
		v := visibleStage(data, Fragment)
		if v == nil || !v.tileRead(input) {
			return nil, false
		}
	}
	return iface.Descriptors, true
}

// Binding zero is the renderer's GlobalShaderData. Check physical extents,
// not just member numbers: a second field must not alias the clock.
func reuseGlobals(ds []Descriptor, input uint32) (Descriptor, bool) {
	var globals Descriptor
	for i, d := range ds {
		if d.Set != 0 || d.Count == 0 || i > 0 && ds[i-1].Binding == d.Binding {
			return Descriptor{}, false
		}
		switch d.Binding {
		case 0:
			if d.Kind != UniformBuffer || len(d.Dimensions) != 0 || d.Block.Unresolved ||
				d.Block.RuntimeStride != 0 || len(d.Block.Type.Members) <= 6 {
				return Descriptor{}, false
			}
			for j, member := range d.Block.Type.Members {
				offset := uint64(*member.Offset)
				if j == 6 {
					if offset != 284 || member.Extent != 4 || member.Type.Kind != Float {
						return Descriptor{}, false
					}
				} else if offset < 288 && offset+member.Extent > 284 {
					return Descriptor{}, false
				}
			}
			globals = d
		case 1, 2, 3, 13:
			if d.Kind != CombinedImageSampler {
				return Descriptor{}, false
			}
		case 8, 9, 12, 14:
			if d.Kind != StorageBuffer || !d.NonWritable || len(d.Dimensions) != 0 {
				return Descriptor{}, false
			}
		case 15:
			if input == 0 || d.ID != input {
				return Descriptor{}, false
			}
		default:
			return Descriptor{}, false
		}
	}
	return globals, true
}

func (m *Module) reuseHeader(words []uint32, iface *Interface, input uint32) bool {
	known := make(map[uint32]bool)
	for _, v := range iface.Inputs {
		known[v.ID] = true
	}
	for _, v := range iface.Outputs {
		known[v.ID] = true
	}
	for _, d := range iface.Descriptors {
		known[d.ID] = true
	}
	for _, push := range iface.PushConstants {
		known[push.ID] = true
	}
	shader, logical, attachment := false, false, false
	for len(words) > 0 {
		n := int(words[0] >> 16)
		op, a := words[0]&0xffff, words[1:n]
		words = words[n:]
		switch op {
		case opCapability:
			if a[0] == capabilityInputAttachment && input != 0 && !attachment {
				attachment = true
				continue
			}
			if a[0] != 1 && a[0] != 50 { // Shader, ImageQuery
				return false
			}
			shader = shader || a[0] == 1
		case opMemoryModel:
			if logical || a[0] != 0 || a[1] != 1 { // Logical GLSL450
				return false
			}
			logical = true
		case opExecutionMode:
			if len(a) != 2 || a[1] != 7 && a[1] != 9 { // OriginUpperLeft, EarlyFragmentTests
				return false
			}
		case opExtInstImport:
			if name, err := singleString(instruction{op: op}, a[1:]); err != nil || name != "GLSL.std.450" {
				return false
			}
		case opVariable:
			if len(a) != 3 || !known[a[1]] {
				return false
			}
		case opTypeFloat, opTypeInt:
			if a[1] != 32 {
				return false
			}
		case opConstantComposite:
			for _, v := range a[2:] {
				if m.defs[v].op == opUndef {
					return false
				}
			}
		case opDecorate, opMemberDecorate:
			if op == opMemberDecorate {
				a = a[1:]
			}
			switch a[1] {
			case decorationInputAttachmentIndex:
				if op != opDecorate || input == 0 || a[0] != input || len(a) != 3 || a[2] != 0 {
					return false
				}
			case decorationNoContraction:
				// A direct arithmetic result can prohibit contraction.
				// Check every target against the validated body below.
				if op != opDecorate || len(a) != 2 {
					return false
				}
			case decorationBlock, decorationBufferBlock, decorationColMajor,
				decorationArrayStride, decorationMatrixStride, decorationBuiltIn,
				decorationFlat, decorationNonWritable, decorationLocation,
				decorationBinding, decorationDescriptorSet, decorationOffset:
			default:
				return false
			}
		case opEntryPoint, opName, opMemberName, opSource, opSourceExtension, opUndef,
			opTypeVoid, opTypeBool, opTypeVector, opTypeMatrix, opTypeImage, opTypeSampledImage,
			opTypeArray, opTypeRuntimeArray, opTypeStruct, opTypePointer, opTypeFunction,
			opConstantTrue, opConstantFalse, opConstant, opConstantNull:
		default:
			return false
		}
	}
	return shader && logical && attachment == (input != 0)
}

type reuseBlock struct {
	reads, writes uint64
	next          []uint32
}

// Every local read must follow a complete store, including on the first
// iteration of loops. Every normal exit must have initialized the outputs.
func reuseInitialized(entry uint32, blocks map[uint32]*reuseBlock) bool {
	type path struct {
		label uint32
		empty uint64
	}
	seen := make(map[uint32]uint64)
	work := []path{{entry, ^uint64(0)}}
	for len(work) != 0 {
		p := work[len(work)-1]
		work = work[:len(work)-1]
		b := blocks[p.label]
		if b == nil || p.empty&b.reads != 0 {
			return false
		}
		if mask, ok := seen[p.label]; ok && p.empty&^mask == 0 {
			continue
		}
		seen[p.label] |= p.empty
		for _, label := range b.next {
			work = append(work, path{label, p.empty &^ b.writes})
		}
	}
	return true
}

func (m *Module) reuseBody(body []uint32, iface *Interface, globals Descriptor, tile bool) bool {
	precise := 0
	for _, decorations := range m.decorations {
		if _, ok := decorations[decorationNoContraction]; ok {
			precise++
		}
	}
	defined := make([]bool, m.Bound)
	root := make([]uint32, m.Bound)
	for id, inst := range m.defs {
		defined[id] = true
		if inst.op == opVariable {
			root[id] = id
		}
	}
	// Track up to 64 whole variables. The only supported member output
	// is gl_PerVertex.Position. Other built-ins must remain unused.
	mask := make(map[uint32]uint64)
	var outputs, position uint64
	for _, v := range iface.Outputs {
		if v.BuiltIn != nil && *v.BuiltIn != 0 {
			continue
		}
		if len(mask) >= 64 || mask[v.ID] != 0 || v.MemberIndex != nil && (v.BuiltIn == nil || *v.MemberIndex != 0) {
			return false
		}
		mask[v.ID] = 1 << len(mask)
		outputs |= mask[v.ID]
		if v.MemberIndex != nil {
			position = mask[v.ID]
		}
	}
	blocks := make(map[uint32]*reuseBlock)
	var entry uint32
	var block *reuseBlock
	returned := false
	for words := body; len(words) > 0; {
		n := int(words[0] >> 16)
		op, a := words[0]&0xffff, words[1:n]
		words = words[n:]
		if op == opFunctionEnd {
			return n == 1 && len(words) == 0 && block == nil && returned && precise == 0 &&
				reuseInitialized(entry, blocks) && m.reuseDefined(body)
		}
		if (op == 248) != (block == nil) {
			return false
		}
		switch op {
		case 248: // Label
			if len(a) != 1 || a[0] == 0 || a[0] >= m.Bound || defined[a[0]] {
				return false
			}
			defined[a[0]] = true
			if entry == 0 {
				entry = a[0]
			}
			block = new(reuseBlock)
			blocks[a[0]] = block
		case 246, 247: // LoopMerge, SelectionMerge
			if op == 246 && len(a) != 3 || op == 247 && len(a) != 2 || a[len(a)-1] != 0 {
				return false
			}
		case 249, 250, 251: // Branch, BranchConditional, Switch
			switch op {
			case 249:
				if len(a) != 1 {
					return false
				}
				block.next = a
			case 250:
				if len(a) != 3 || a[0] >= m.Bound || !defined[a[0]] {
					return false
				}
				block.next = a[1:]
			case 251:
				if len(a) < 2 || len(a)%2 != 0 || a[0] >= m.Bound || !defined[a[0]] {
					return false
				}
				for i := 1; i < len(a); i += 2 {
					block.next = append(block.next, a[i])
				}
			}
			block = nil
		case 253: // Return
			if len(a) != 0 {
				return false
			}
			block.reads |= outputs &^ block.writes
			block, returned = nil, true
		case 62: // Store
			if len(a) != 2 || a[0] >= m.Bound || a[1] >= m.Bound || !defined[a[1]] {
				return false
			}
			id := root[a[0]]
			if mask[id] == 0 {
				return false
			}
			if a[0] == id || mask[id] == position {
				block.writes |= mask[id]
			}
		default:
			// Reuse the cooked data instruction list and operand checks.
			// FMod, MatrixTimesMatrix, SLessThanEqual and
			// FUnordNotEqual have the same two-input signature as IAdd.
			rule := op
			if op == 141 || op == 146 || op == 179 || op == 183 || tile && op == opReadTile {
				rule = 128
			}
			operands := a
			if op == 88 && len(a) == 7 && a[4] == 4 { // explicit Grad, two IDs
				rule = 80 // result type, result ID and all input IDs
				operands = []uint32{a[0], a[1], a[2], a[3], a[5], a[6]}
			}
			if !m.outputData(rule, operands, defined) {
				return false
			}
			if m.defs[a[0]].op == opTypePointer && op != opVariable && op != 65 {
				return false
			}
			switch op {
			case 127, 128, 129, 131, 133: // FNegate, IAdd, FAdd, FSub, FMul in precise projection
				if _, ok := m.decorations[a[1]][decorationNoContraction]; ok {
					precise--
				}
			case opVariable:
				if len(mask) >= 64 {
					return false
				}
				mask[a[1]] = 1 << len(mask)
				root[a[1]] = a[1]
			case 65: // AccessChain: only one direct chain per variable
				id := a[2]
				if root[id] != id {
					return false
				}
				if id == globals.ID || position != 0 && mask[id] == position {
					k := m.defs[a[3]]
					if k.op != opConstant || len(k.args) != 3 || m.defs[k.args[0]].op != opTypeInt {
						return false
					}
					if id == globals.ID {
						if k.args[2] == 6 || k.args[2] >= uint32(len(globals.Block.Type.Members)) {
							return false
						}
					} else if k.args[2] != 0 || len(a) != 4 {
						return false
					}
				}
				root[a[1]] = id
			case 61, 68: // Load, ArrayLength
				id := root[a[2]]
				if id == 0 || a[2] == globals.ID || mask[id]&outputs != 0 {
					return false
				}
				block.reads |= mask[id] &^ block.writes
			case opExtInst:
				// Only pure GLSL.std.450 operations. In particular no
				// Modf/Frexp out pointers or interpolation instructions.
				switch a[3] {
				case 13, 14: // Sin and Cos each take one value, no pointer.
					if len(a) != 5 {
						return false
					}
				case 50, 70: // Fma and FaceForward have three value operands, no pointer.
					if len(a) != 7 {
						return false
					}
				case 1, 4, 5, 6, 8, 10, 17, 25, 26, 27, 29, 30, 31, 32, 34,
					37, 38, 39, 40, 43, 45, 46, 49, 58, 61, 62, 64, 66, 68, 69, 71, 73:
				default:
					return false
				}
			case 79:
				if slices.Contains(a[4:], ^uint32(0)) {
					return false
				}
			}
		}
	}
	return false
}
