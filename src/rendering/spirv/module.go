//go:generate go run ./internal/gen

package spirv

import (
	"encoding/binary"
	"fmt"
	"slices"
	"unicode/utf8"
)

// Module holds a decoded shader's declarations. Treat the header fields as
// read-only. The input byte slice can be reused as soon as Parse returns.
type Module struct {
	Version   uint32 // SPIR-V version word, e.g. 0x00010300 for 1.3
	Generator uint32 // tool ID in the upper half, tool-defined value below
	Bound     uint32 // exclusive upper bound on IDs

	entries           []EntryPoint
	defs              map[uint32]instruction
	variables         []uint32
	modes             map[uint32][]instruction
	names             map[uint32]string
	memberNames       map[memberKey]string
	decorations       map[uint32]decorationSet
	memberDecorations map[memberKey]decorationSet
}

type memberKey struct{ id, index uint32 }
type decorationSet map[uint32][]uint32

type instruction struct {
	op     uint32
	args   []uint32
	offset int // index of the opcode word, including the header
}

type operandRule struct {
	name     string
	min, max int    // -1 for variable maximum
	result   int    // result ID operand, or -1
	ids      uint32 // bit mask of fixed ID operands, including the result
	tailIDs  bool   // variadic ID list follows the required operands
}

func instructionError(i instruction, format string, args ...any) error {
	if i.offset == 0 {
		return fmt.Errorf("spirv: %s", fmt.Sprintf(format, args...))
	}
	return fmt.Errorf("spirv: word %d, %s (%d): %s", i.offset, opRules[i.op].name, i.op, fmt.Sprintf(format, args...))
}

// EntryPoints returns independent copies in declaration order.
func (m *Module) EntryPoints() []EntryPoint {
	entries := slices.Clone(m.entries)
	for n := range entries {
		entries[n].Interfaces = slices.Clone(entries[n].Interfaces)
	}
	return entries
}

// Parse indexes declarations for reflection in either SPIR-V byte order.
// This checks module framing and the supported declarations, not the full
// SPIR-V validation rules. Function bodies and unknown instructions are
// skipped using their encoded word counts.
func Parse(data []byte) (*Module, error) {
	if len(data) < 20 || len(data)%4 != 0 {
		return nil, fmt.Errorf("spirv: invalid module size %d bytes", len(data))
	}
	var order binary.ByteOrder
	switch {
	case binary.LittleEndian.Uint32(data) == magicNumber:
		order = binary.LittleEndian
	case binary.BigEndian.Uint32(data) == magicNumber:
		order = binary.BigEndian
	default:
		return nil, fmt.Errorf("spirv: word 0: invalid magic number")
	}
	m := &Module{Version: order.Uint32(data[4:]), Generator: order.Uint32(data[8:]), Bound: order.Uint32(data[12:])}
	if m.Version < 0x10000 || m.Version > maxVersion || m.Version&0xff != 0 {
		return nil, fmt.Errorf("spirv: word 1: unsupported version %#x", m.Version)
	}
	if m.Bound == 0 || m.Bound > 0x3fffff {
		return nil, fmt.Errorf("spirv: word 3: invalid shader ID bound %d", m.Bound)
	}
	if order.Uint32(data[16:]) != 0 {
		return nil, fmt.Errorf("spirv: word 4: unsupported schema")
	}
	// Never allocate according to an untrusted ID bound.
	m.defs = make(map[uint32]instruction)
	m.modes = make(map[uint32][]instruction)
	m.names = make(map[uint32]string)
	m.memberNames = make(map[memberKey]string)
	m.decorations = make(map[uint32]decorationSet)
	m.memberDecorations = make(map[memberKey]decorationSet)
	var pending []instruction
	var function instruction
	var operands []uint32
	for off := 5; off < len(data)/4; {
		first := order.Uint32(data[off*4:])
		count, op := int(first>>16), first&0xffff
		if count == 0 || count > len(data)/4-off {
			return nil, fmt.Errorf("spirv: word %d, opcode %d: invalid word count %d", off, op, count)
		}
		i := instruction{op: op, offset: off}
		off += count
		if function.op != 0 && op != opFunctionEnd && op != opFunction {
			continue
		}
		if op == opUntypedVariableKHR || op == opConditionalEntryPointINTEL {
			return nil, fmt.Errorf("spirv: word %d: unsupported interface declaration (opcode %d)", i.offset, op)
		}
		if op >= uint32(len(opRules)) || opRules[op].name == "" {
			continue
		}
		rule := opRules[op]
		if count-1 < rule.min || (rule.max >= 0 && count-1 > rule.max) {
			return nil, instructionError(i, "invalid operand count %d", count-1)
		}
		// Most declarations have only a few operands. Store their words in
		// chunks, without keeping a copy of the executable instruction stream.
		nargs := count - 1
		if len(operands) < nargs {
			operands = make([]uint32, max(nargs, min(len(data)/4, 1024)))
		}
		i.args, operands = operands[:nargs:nargs], operands[nargs:]
		for n := range i.args {
			v := order.Uint32(data[(i.offset+1+n)*4:])
			i.args[n] = v
			// The OpEntryPoint string varies in length. Check its trailing IDs
			// only once we know the end of that string.
			if rule.ids&(1<<n) != 0 || (rule.tailIDs && n >= rule.min && op != opEntryPoint) {
				if v == 0 || v >= m.Bound {
					return nil, instructionError(i, "ID %d outside bound %d", v, m.Bound)
				}
			}
		}
		if rule.result >= 0 {
			id := i.args[rule.result]
			if prev, ok := m.defs[id]; ok {
				return nil, instructionError(i, "ID %d already defined at word %d", id, prev.offset)
			}
			m.defs[id] = i
		}
		switch op {
		case opSourceContinued, opSourceExtension, opExtension, opModuleProcessed:
			if _, err := singleString(i, i.args); err != nil {
				return nil, err
			}
		case opSource:
			if len(i.args) > 3 {
				if _, err := singleString(i, i.args[3:]); err != nil {
					return nil, err
				}
			}
		case opString, opTypeOpaque, opExtInstImport:
			if _, err := singleString(i, i.args[1:]); err != nil {
				return nil, err
			}
		case opFunction:
			if function.op != 0 {
				return nil, instructionError(i, "nested function")
			}
			function = i
		case opFunctionEnd:
			if function.op == 0 {
				return nil, instructionError(i, "unexpected function end")
			}
			function = instruction{}
		case opVariable:
			if i.args[2] == storageClassFunction {
				return nil, instructionError(i, "function variable outside function")
			}
			m.variables = append(m.variables, i.args[1])
		case opDecorationGroup, opGroupDecorate, opGroupMemberDecorate:
			return nil, instructionError(i, "grouped decorations are unsupported")
		case opEntryPoint, opName, opMemberName, opExecutionMode, opExecutionModeId, opDecorate, opDecorateId, opMemberDecorate:
			pending = append(pending, i)
		}
	}
	if function.op != 0 {
		return nil, instructionError(function, "missing OpFunctionEnd")
	}
	// Entry points, names and annotations precede the declarations they
	// reference. Resolve them in source order for deterministic diagnostics.
	type entryKey struct {
		name  string
		model ExecutionModel
	}
	seen := make(map[entryKey]bool)
	for _, i := range pending {
		if err := m.annotate(i); err != nil {
			return nil, err
		}
		if i.op == opEntryPoint {
			e := m.entries[len(m.entries)-1]
			key := entryKey{e.Name, e.Model}
			if seen[key] {
				return nil, instructionError(i, "duplicate entry %q for model %d", e.Name, e.Model)
			}
			seen[key] = true
		}
	}
	if len(m.entries) == 0 {
		return nil, fmt.Errorf("spirv: missing shader entry point")
	}
	return m, nil
}

func (m *Module) annotate(i instruction) error {
	a := i.args
	id := a[0]
	switch i.op {
	case opEntryPoint:
		return m.addEntry(i)
	case opExecutionMode, opExecutionModeId:
		if m.defs[id].op != opFunction {
			return instructionError(i, "mode target ID %d is not a function", id)
		}
		if want, ok := executionModeArgs[a[1]]; ok && len(a)-2 != want {
			return instructionError(i, "invalid operand count for execution mode %d", a[1])
		}
		if i.op == opExecutionModeId {
			for _, v := range a[2:] {
				if v == 0 || v >= m.Bound {
					return instructionError(i, "mode ID %d outside bound %d", v, m.Bound)
				}
			}
		}
		m.modes[id] = append(m.modes[id], i)
		return nil
	}
	member := i.op == opMemberName || i.op == opMemberDecorate
	var key memberKey
	rest := a[1:]
	if member {
		key = memberKey{id, a[1]}
		def := m.defs[id]
		if def.op != opTypeStruct || key.index >= uint32(len(def.args)-1) {
			return instructionError(i, "invalid member %d of type ID %d", key.index, id)
		}
		rest = rest[1:]
	}
	if i.op == opName || i.op == opMemberName {
		name, err := singleString(i, rest)
		if err != nil {
			return err
		}
		if member {
			m.memberNames[key] = name
		} else {
			m.names[id] = name
		}
		return nil
	}
	kind, payload := rest[0], rest[1:]
	if want, ok := decorationArgs[kind]; ok && want >= 0 && len(payload) != want {
		return instructionError(i, "invalid operand count for decoration %d", kind)
	}
	if kind == decorationLinkageAttributes {
		if _, tail, err := literalString(i, payload); err != nil || len(tail) != 1 {
			return instructionError(i, "invalid linkage attributes")
		}
	}
	if i.op == opDecorateId {
		for _, id := range payload {
			if id == 0 || id >= m.Bound {
				return instructionError(i, "decoration ID %d outside bound %d", id, m.Bound)
			}
		}
	}
	decorations := m.decorations[id]
	if member {
		decorations = m.memberDecorations[key]
	}
	if decorations == nil {
		decorations = make(decorationSet)
		if member {
			m.memberDecorations[key] = decorations
		} else {
			m.decorations[id] = decorations
		}
	}
	if prev, ok := decorations[kind]; ok && !slices.Equal(prev, payload) {
		return instructionError(i, "conflicting decoration %d for ID %d", kind, id)
	}
	decorations[kind] = payload
	return nil
}

func (m *Module) addEntry(i instruction) error {
	name, interfaces, err := literalString(i, i.args[2:])
	if err != nil {
		return err
	}
	entry := EntryPoint{Name: name, Model: ExecutionModel(i.args[0]), ID: i.args[1], Interfaces: interfaces}
	if m.defs[entry.ID].op != opFunction {
		return instructionError(i, "entry ID %d is not a function", entry.ID)
	}
	seen := make(map[uint32]bool)
	for _, id := range interfaces {
		v := m.defs[id]
		if v.op != opVariable {
			return instructionError(i, "interface ID %d is not a global variable", id)
		}
		if m.Version < 0x10400 {
			if v.args[2] != storageClassInput && v.args[2] != storageClassOutput {
				return instructionError(i, "non-I/O interface ID %d before SPIR-V 1.4", id)
			}
		} else {
			if seen[id] {
				return instructionError(i, "duplicate interface ID %d", id)
			}
			seen[id] = true
		}
	}
	m.entries = append(m.entries, entry)
	return nil
}

func singleString(i instruction, words []uint32) (string, error) {
	name, tail, err := literalString(i, words)
	if len(tail) != 0 {
		return "", instructionError(i, "unexpected words after name")
	}
	return name, err
}

// SPIR-V strings pack the first byte into the low end of each decoded
// word, independent of the module's byte order.
func literalString(i instruction, words []uint32) (string, []uint32, error) {
	var buf []byte
	for n, word := range words {
		for range 4 {
			if byte(word) == 0 {
				if word != 0 || !utf8.Valid(buf) {
					return "", nil, instructionError(i, "invalid literal string or padding")
				}
				return string(buf), words[n+1:], nil
			}
			buf = append(buf, byte(word))
			word >>= 8
		}
	}
	return "", nil, instructionError(i, "unterminated literal string")
}
