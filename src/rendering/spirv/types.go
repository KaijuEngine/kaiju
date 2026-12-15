package spirv

import (
	"fmt"
	"math"
)

// A short graph of structs can describe exponentially many members. Bound
// both recursion and the cost of walking the resulting graph without a cache.
// Array lengths are metadata, never allocation counts.
const (
	maxTypeDepth = 64
	maxTypeNodes = 1 << 16
)

type resolvedType struct {
	typ          *Type
	depth, nodes int
}

type resolver struct {
	m       *Module
	types   map[uint32]resolvedType
	blocks  map[uint32]*Block
	depth   int
	members int
}

func newResolver(m *Module) *resolver {
	return &resolver{m: m, types: make(map[uint32]resolvedType), blocks: make(map[uint32]*Block)}
}

func (r *resolver) resolve(id uint32) (*Type, error) {
	if cached, ok := r.types[id]; ok {
		if cached.typ == nil {
			return nil, instructionError(r.m.defs[id], "cyclic type reference to ID %d", id)
		}
		return cached.typ, nil
	}
	i, ok := r.m.defs[id]
	if !ok {
		return nil, fmt.Errorf("undefined type ID %d", id)
	}
	if r.depth >= maxTypeDepth {
		return nil, instructionError(i, "type ID %d exceeds maximum nesting depth", id)
	}
	r.types[id] = resolvedType{} // in progress
	r.depth++
	t := &Type{ID: id, Name: r.m.names[id]}
	entry := resolvedType{typ: t, nodes: 1, depth: 1}
	err := r.readType(i, &entry)
	r.depth--
	if err != nil {
		delete(r.types, id)
		return nil, err
	}
	r.types[id] = entry
	return t, nil
}

func (r *resolver) readType(i instruction, entry *resolvedType) error {
	t := entry.typ
	a := i.args
	child := func(id uint32) (*Type, error) {
		typ, err := r.resolve(id)
		if err != nil {
			return nil, err
		}
		sub := r.types[id]
		entry.nodes += sub.nodes
		entry.depth = max(entry.depth, sub.depth+1)
		if entry.nodes > maxTypeNodes || entry.depth > maxTypeDepth {
			return nil, instructionError(i, "type ID %d exceeds nesting or expansion limit", t.ID)
		}
		return typ, nil
	}
	switch i.op {
	case opTypeBool:
		t.Kind = Bool
	case opTypeInt:
		t.Width = a[1]
		if (t.Width != 8 && t.Width != 16 && t.Width != 32 && t.Width != 64) || a[2] > 1 {
			return instructionError(i, "unsupported integer type ID %d (width %d, signedness %d)", t.ID, t.Width, a[2])
		}
		t.Kind = Uint
		if a[2] == 1 {
			t.Kind = Int
		}
	case opTypeFloat:
		t.Width = a[1]
		if len(a) != 2 || (t.Width != 16 && t.Width != 32 && t.Width != 64) {
			return instructionError(i, "unsupported floating-point type ID %d (width %d)", t.ID, t.Width)
		}
		t.Kind = Float
	case opTypeVector, opTypeMatrix:
		elem, err := child(a[1])
		if err != nil {
			return err
		}
		if a[2] < 2 || a[2] > 4 {
			return instructionError(i, "unsupported vector or matrix dimension %d", a[2])
		}
		t.Element, t.Length.Value = elem, a[2]
		if i.op == opTypeMatrix {
			if elem.Kind != Vector || elem.Element.Kind != Float {
				return instructionError(i, "matrix type ID %d requires floating-point vector columns", t.ID)
			}
			t.Kind = Matrix
		} else {
			switch elem.Kind {
			case Float, Bool, Int, Uint:
				t.Kind = Vector
			default:
				return instructionError(i, "vector type ID %d requires scalar components", t.ID)
			}
		}
	case opTypeArray, opTypeRuntimeArray:
		elem, err := child(a[1])
		if err != nil {
			return err
		}
		if elem.Length.Runtime {
			return instructionError(i, "array element ID %d is runtime-sized", elem.ID)
		}
		t.Kind, t.Element = Array, elem
		if stride, ok := r.m.decorations[t.ID][decorationArrayStride]; ok {
			t.ArrayStride = stride[0]
			if t.ArrayStride == 0 {
				return instructionError(i, "zero ArrayStride on type ID %d", t.ID)
			}
		}
		if i.op == opTypeRuntimeArray {
			t.Length.Runtime = true
		} else {
			t.Length, err = r.dimension(a[2])
			if err != nil {
				return err
			}
		}
	case opTypeStruct:
		t.Kind = Struct
		r.members += len(a) - 1
		if r.members > maxTypeNodes {
			return instructionError(i, "struct member budget exceeded at ID %d", t.ID)
		}
		t.Members = make([]Member, len(a)-1)
		for n, id := range a[1:] {
			typ, err := child(id)
			if err != nil {
				return err
			}
			key := memberKey{t.ID, uint32(n)}
			d := r.m.memberDecorations[key]
			member := &t.Members[n]
			member.Type, member.Name = typ, r.m.memberNames[key]
			member.Offset = decorationValue(d, decorationOffset)
			if stride, ok := d[decorationMatrixStride]; ok {
				member.MatrixStride = stride[0]
			}
			member.RowMajor = hasDecoration(d, decorationRowMajor)
			member.NonReadable = hasDecoration(d, decorationNonReadable)
			member.NonWritable = hasDecoration(d, decorationNonWritable)
		}
	case opTypeImage:
		t.Kind = ImageType
	case opTypeSampledImage:
		t.Kind = SampledImage
	case opTypeSampler:
		t.Kind = SamplerType
	case opTypeAccelerationStructureKHR:
		t.Kind = AccelerationStructureType
	default:
		return instructionError(i, "unsupported type ID %d", t.ID)
	}
	return nil
}

// block measures the declared occupied range, without guessing how much
// trailing padding an allocator might add. Offsets need not be monotonic.
func (r *resolver) block(id uint32) (*Block, error) {
	if b := r.blocks[id]; b != nil {
		return b, nil
	}
	t, err := r.resolve(id)
	if err != nil {
		return nil, err
	}
	i := r.m.defs[id]
	if t.Kind != Struct {
		return nil, instructionError(i, "expected block struct at ID %d", id)
	}
	b := &Block{Type: t}
	for n, m := range t.Members {
		if m.Offset == nil {
			return nil, instructionError(i, "struct ID %d member %d lacks Offset", id, n)
		}
		offset := uint64(*m.Offset)
		if n == 0 || offset < b.Start {
			b.Start = offset
		}
		if m.Type.Length.Runtime {
			if n != len(t.Members)-1 || offset < b.End {
				return nil, instructionError(i, "invalid runtime array tail at ID %d member %d", id, n)
			}
			b.RuntimeOffset, b.RuntimeStride = offset, uint64(m.Type.ArrayStride)
		}
		// Matrix layout belongs to the member, including beneath array
		// dimensions. Two members may use the same matrix type differently.
		leaf := m.Type
		for leaf.Kind == Array {
			leaf = leaf.Element
		}
		if leaf.Kind == Matrix {
			_, col := r.m.memberDecorations[memberKey{id, uint32(n)}][decorationColMajor]
			if col == m.RowMajor {
				return nil, instructionError(i, "struct ID %d member %d requires one matrix major order", id, n)
			}
		}
		size, unknown, err := r.extent(m.Type, m)
		if err != nil {
			return nil, err
		}
		if size > math.MaxUint64-offset {
			return nil, instructionError(i, "struct ID %d member %d overflows byte extent", id, n)
		}
		t.Members[n].Extent = size
		t.Members[n].Unresolved = unknown
		b.End = max(b.End, offset+size)
		b.Unresolved = b.Unresolved || unknown
	}
	r.blocks[id] = b
	return b, nil
}

// extent includes gaps between array elements or matrix vectors, but stops
// after the last occupied byte. An unresolved positive dimension contributes
// a lower bound of one element. A runtime tail can have zero elements.
func (r *resolver) extent(t *Type, m Member) (uint64, bool, error) {
	i := r.m.defs[t.ID]
	switch t.Kind {
	case Int, Uint, Float:
		return uint64(t.Width / 8), false, nil
	case Vector:
		size, _, err := r.extent(t.Element, m)
		return size * uint64(t.Length.Value), false, err
	case Matrix:
		major, minor := t.Length.Value, t.Element.Length.Value
		if m.RowMajor {
			major, minor = minor, major
		}
		vectorSize := minor * (t.Element.Element.Width / 8)
		if m.MatrixStride < vectorSize {
			return 0, false, instructionError(i, "missing or too small MatrixStride for type ID %d", t.ID)
		}
		return uint64(major-1)*uint64(m.MatrixStride) + uint64(vectorSize), false, nil
	case Array:
		size, unknown, err := r.extent(t.Element, m)
		if err != nil {
			return 0, false, err
		}
		if t.ArrayStride == 0 || uint64(t.ArrayStride) < size {
			return 0, false, instructionError(i, "missing or too small ArrayStride for type ID %d", t.ID)
		}
		if t.Length.Runtime {
			return 0, unknown, nil
		}
		if t.Length.Unresolved {
			return size, true, nil
		}
		// size <= stride and both stride and count fit in 32 bits.
		return uint64(t.Length.Value-1)*uint64(t.ArrayStride) + size, unknown, nil
	case Struct:
		sub, err := r.block(t.ID)
		if err != nil {
			return 0, false, err
		}
		if sub.RuntimeStride != 0 {
			return 0, false, instructionError(i, "nested runtime array in struct ID %d", t.ID)
		}
		return sub.End, sub.Unresolved, nil
	default:
		return 0, false, instructionError(i, "no physical block layout for %s ID %d", t.Kind, t.ID)
	}
}
