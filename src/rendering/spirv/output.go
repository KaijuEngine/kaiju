// Copyright (c) 2015-present Brent Farris. MIT License.

package spirv

import (
	"encoding/binary"
	"slices"
)

// FragmentOutputW recognizes a single unconditional vec4 store in a cooked
// fragment shader. It returns the raw bits of its finite float32 W literal.
// Only use on otherwise valid shaders. Like Parse, this is not a validator
// for arbitrary executable code. Unsupported shapes require normal shading.
func FragmentOutputW(data []byte, location uint32) (uint32, bool) {
	return fragmentOutputW(data, location, false)
}

// SurvivingFragmentOutputW proves the same literal on every non-discarded
// path. Only use for color writes, never to infer depth or stencil coverage.
func SurvivingFragmentOutputW(data []byte, location uint32) (uint32, bool) {
	return fragmentOutputW(data, location, true)
}

func fragmentOutputW(data []byte, location uint32, allowDiscard bool) (uint32, bool) {
	if len(data) < 20 || binary.LittleEndian.Uint32(data) != magicNumber {
		return 0, false
	}
	m, err := Parse(data)
	if err != nil || len(m.entries) != 1 {
		return 0, false
	}
	iface, err := m.Reflect("main", Fragment)
	if err != nil {
		return 0, false
	}
	var output Variable
	for _, v := range iface.Outputs {
		if v.Location == nil || v.Locations != 1 || v.MemberIndex != nil || v.Index != 0 || v.Component != 0 {
			return 0, false
		}
		if *v.Location == location {
			// Require just a location decoration and no initializer.
			if output.ID != 0 || len(m.decorations[v.ID]) != 1 || len(m.defs[v.ID].args) != 3 {
				return 0, false
			}
			output = v
		}
	}
	t := output.Type
	if t == nil || t.Kind != Vector || t.Length.Value != 4 || t.Element.Kind != Float || t.Element.Width != 32 {
		return 0, false
	}
	// Parse has already checked instruction framing. Restrict this scan
	// to logical-address shaders with a single, fully inlined entry point.
	words := make([]uint32, len(data)/4)
	for i := range words {
		words[i] = binary.LittleEndian.Uint32(data[i*4:])
	}
	start := m.defs[iface.EntryPoint.ID].offset
	shader, logical, tile := false, false, false
	for at := 5; at < start; at += int(words[at] >> 16) {
		op := words[at] & 0xffff
		args := words[at+1 : at+int(words[at]>>16)]
		switch op {
		case opFunction, opFunctionCall, opExtension, opSpecConstantOp:
			return 0, false
		case opMemoryModel:
			if logical || args[0] != 0 || args[1] != 1 { // Logical GLSL450
				return 0, false
			}
			logical = true
		case opCapability:
			if args[0] == capabilityInputAttachment {
				if _, ok := TileBindings(data); !ok {
					return 0, false
				}
				tile = true
				continue
			}
			if args[0] != 1 && args[0] != 50 { // Shader, ImageQuery
				return 0, false
			}
			shader = shader || args[0] == 1
		case opTypeInt:
			if args[1] != 32 {
				return 0, false // switch literals must occupy one word
			}
		case opExtInstImport:
			if name, err := singleString(instruction{op: op}, args[1:]); err != nil || name != "GLSL.std.450" {
				return 0, false
			}
		case opEntryPoint, opName, opDecorate:
		case opMemberDecorate:
			// A uniform member offset can numerically equal the output
			// ID. In this form only the struct operand is an ID. Keep the
			// conservative alias check for every other decoration.
			if len(args) == 4 && args[2] == decorationOffset {
				args = args[:1]
			}
			if slices.Contains(args, output.ID) {
				return 0, false
			}
		case opVariable:
			if len(args) != 3 || args[1] != output.ID && slices.Contains(args, output.ID) {
				return 0, false
			}
		default:
			if declarationRule(op).name == "" || slices.Contains(args, output.ID) {
				return 0, false
			}
		}
	}
	if !shader || !logical {
		return 0, false
	}
	// Accept dense cooked modules only. Bound scratch by the bytecode,
	// even if the advertised ID space is much larger.
	defined := make([]bool, min(len(words), int(m.Bound)))
	for id := range m.defs {
		if int(id) >= len(defined) {
			return 0, false
		}
		defined[id] = true
	}
	return m.outputStore(words[start+int(words[start]>>16):], output, defined, tile, allowDiscard)
}

func (m *Module) outputStore(body []uint32, output Variable, defined []bool, tile, allowDiscard bool) (uint32, bool) {
	const (
		store       = 62
		construct   = 80
		label       = 248
		branch      = 249
		conditional = 250
		switchOp    = 251
		kill        = 252
		ret         = 253
	)
	// Before the store, every edge must go forward and land by the
	// store's block. No surviving exit or back edge may bypass or repeat it.
	// Only the suffix can have loops.
	const (
		pending = iota + 1
		beforeStore
		afterStore
	)
	labels := make(map[uint32]int)
	unresolved := 0
	var previous []uint32
	var bits uint32
	written, returned, needLabel := false, false, true
	valid := func(id uint32) bool { return id > 0 && id < uint32(len(defined)) }
	for len(body) > 0 {
		n := int(body[0] >> 16)
		op, args := body[0]&0xffff, body[1:n]
		if op == opFunctionEnd {
			return bits, n == len(body) && returned && needLabel && unresolved == 0
		}
		if (op == label) != needLabel {
			return 0, false
		}
		// Treat even a literal collision as a possible alias. This covers
		// access chains, partial writes, pointer copies and function inputs.
		if op != store && slices.Contains(args, output.ID) {
			return 0, false
		}
		switch op {
		case label:
			if len(args) != 1 || !valid(args[0]) || defined[args[0]] {
				return 0, false
			}
			defined[args[0]] = true
			if labels[args[0]] == pending {
				unresolved--
			}
			labels[args[0]] = beforeStore
			if written {
				labels[args[0]] = afterStore
			}
			needLabel = false
		case branch, conditional, switchOp:
			first, step := 0, 1
			switch op {
			case branch:
				if len(args) != 1 {
					return 0, false
				}
			case conditional:
				if len(args) != 3 || !valid(args[0]) || !defined[args[0]] {
					return 0, false
				}
				first = 1
			case switchOp:
				if len(args) < 2 || len(args)%2 != 0 || !valid(args[0]) || !defined[args[0]] {
					return 0, false
				}
				// Shader without Int64 has one word per case literal.
				first, step = 1, 2
			}
			for i := first; i < len(args); i += step {
				id := args[i]
				if !valid(id) || labels[id] == beforeStore {
					return 0, false
				}
				if labels[id] == 0 {
					labels[id] = pending
					unresolved++
				}
			}
			needLabel = true
		case kill:
			// An alpha cutout ends the invocation without committing color.
			// It cannot satisfy the required return after the literal store.
			if !allowDiscard || written || len(args) != 0 {
				return 0, false
			}
			needLabel = true
		case ret:
			if !written || len(args) != 0 {
				return 0, false
			}
			returned, needLabel = true, true
		case store:
			if len(args) != 2 || !valid(args[0]) || !valid(args[1]) ||
				!defined[args[0]] || !defined[args[1]] || args[1] == output.ID {
				return 0, false
			}
			if args[0] == output.ID {
				if written || unresolved != 0 || len(previous) != 7 || previous[0]&0xffff != construct ||
					previous[1] != output.Type.ID || previous[2] != args[1] {
					return 0, false
				}
				c := m.defs[previous[6]]
				if c.op != opConstant || len(c.args) != 3 || c.args[0] != output.Type.Element.ID || c.args[2]&0x7f800000 == 0x7f800000 {
					return 0, false
				}
				bits, written = c.args[2], true
			}
		case 246, 247: // LoopMerge or SelectionMerge with no controls
			if op == 246 && len(args) != 3 || op == 247 && len(args) != 2 || args[len(args)-1] != 0 {
				return 0, false
			}
			for _, id := range args[:len(args)-1] {
				if !valid(id) {
					return 0, false
				}
			}
		default:
			if tile && op == opReadTile {
				op = 128 // TileBindings proved a direct, two-operand OpImageRead.
			}
			if !m.outputData(op, args, defined) {
				return 0, false
			}
		}
		previous, body = body[:n], body[n:]
	}
	return 0, false
}

// Parse skips body operands. Accept only known data-producing operations
// with the operand counts used by the cook. Calls, discard, copies and
// unknown instructions fail closed. The core opcodes aren't in opRules.
func (m *Module) outputData(op uint32, a []uint32, defined []bool) bool {
	n := len(a)
	if n < 3 {
		return false
	}
	switch op {
	case opExtInst:
		if n < 5 || n > 7 || m.defs[a[2]].op != opExtInstImport || a[3] == 0 || a[3] > 81 {
			return false
		}
	case opVariable:
		if n != 3 || a[2] != storageClassFunction {
			return false
		}
		a = a[:2]
	case 68, 81: // ArrayLength, CompositeExtract
		if n != 4 {
			return false
		}
		a = a[:3]
	case 79, 82: // VectorShuffle, CompositeInsert
		if n < 5 || n > 8 || op == 82 && n != 5 {
			return false
		}
		a = a[:4]
	case 65, 80: // AccessChain, CompositeConstruct
		if n < 4 {
			return false
		}
	case 245: // Phi, including forward references from loop back edges
		if n < 4 || n%2 != 0 {
			return false
		}
	case 61, 84, 100, 109, 110, 111, 112, 124, 127, 154, 155, 156, 168, 207, 208:
		if n != 3 {
			return false
		}
	// SMod (139), SLessThanEqual (179) and FUnordNotEqual (183)
	// each consume two value IDs.
	case 87, 103, 128, 129, 130, 131, 132, 133, 134, 135, 136, 139, 142, 145, 148, 166, 167,
		170, 171, 172, 173, 174, 175, 176, 177, 178, 179, 180, 183, 184, 186, 188, 190, 194, 195, 196, 197, 199:
		if n != 4 {
			return false
		}
	case 88, 95: // OpImageSampleExplicitLod or OpImageFetch, Lod only
		// The mask is a literal. The following level is still an ID.
		if n != 6 || a[4] != 2 {
			return false
		}
	case 96, 169: // ImageGather, Select
		if n != 5 {
			return false
		}
	default:
		return false
	}
	for i, id := range a {
		if op == opExtInst && i == 3 || (op == 88 || op == 95) && i == 4 {
			continue // instruction number or image operands mask
		}
		if id == 0 || id >= uint32(len(defined)) {
			return false
		}
		if i == 1 && defined[id] || i != 1 && !defined[id] && (op != 245 || i == 0) {
			return false
		}
	}
	defined[a[1]] = true
	return true
}
