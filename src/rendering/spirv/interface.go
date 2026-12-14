package spirv

import (
	"cmp"
	"fmt"
	"math"
)

func compareVariables(a, b Variable) int {
	if a.Location == nil && b.Location != nil {
		return 1
	}
	if a.Location != nil && b.Location == nil {
		return -1
	}
	if a.Location == nil {
		return cmp.Compare(*a.BuiltIn, *b.BuiltIn)
	}
	return cmp.Or(cmp.Compare(*a.Location, *b.Location), cmp.Compare(a.Component, b.Component), cmp.Compare(a.Index, b.Index), cmp.Compare(a.ID, b.ID))
}

func (v *Variable) decorate(d decorationSet) {
	if x := decorationValue(d, decorationLocation); x != nil {
		v.Location = x
	}
	if x := decorationValue(d, decorationBuiltIn); x != nil {
		v.BuiltIn = x
	}
	if x := decorationValue(d, decorationComponent); x != nil {
		v.Component = *x
	}
	if x := decorationValue(d, decorationIndex); x != nil {
		v.Index = *x
	}
	v.Flat = v.Flat || hasDecoration(d, decorationFlat)
	v.NoPerspective = v.NoPerspective || hasDecoration(d, decorationNoPerspective)
	v.Centroid = v.Centroid || hasDecoration(d, decorationCentroid)
	v.Sample = v.Sample || hasDecoration(d, decorationSample)
	v.Patch = v.Patch || hasDecoration(d, decorationPatch)
}

func (m *Module) addIO(out *Interface, id uint32, t *Type, input bool) error {
	dest := &out.Outputs
	if input {
		dest = &out.Inputs
	}
	base := Variable{ID: id, Name: m.names[id], Type: t}
	base.decorate(m.decorations[id])
	model := out.EntryPoint.Model
	// Geometry inputs and tessellation per-vertex variables carry an extra
	// array dimension. Its length does not multiply the interface locations.
	perVertex := !base.Patch && (model == TessellationControl || input && (model == Geometry || model == TessellationEvaluation))
	inner := t
	if perVertex && t.Kind == Array {
		inner = t.Element
	}
	emit := func(v Variable, shape *Type) error {
		if (v.Location == nil) == (v.BuiltIn == nil) || v.Component > 3 || v.Index > 1 {
			return instructionError(m.defs[id], "invalid or missing interface decorations for variable %d", id)
		}
		if v.Location != nil {
			count, err := locationSpan(shape)
			if err != nil {
				return instructionError(m.defs[id], "variable %d: %v", id, err)
			}
			if uint64(*v.Location)+uint64(count) > 1<<32 {
				return instructionError(m.defs[id], "location overflow for variable %d", id)
			}
			v.Locations = count
		}
		*dest = append(*dest, v)
		return nil
	}
	if inner.Kind != Struct {
		return emit(base, inner)
	}

	// A block may have a single starting location or individually decorated
	// members. Keep the original variable ID and member ordinal even when
	// debug names are stripped.
	var next uint64
	if base.Location != nil {
		next = uint64(*base.Location)
	}
	for j, member := range inner.Members {
		v := base
		v.MemberIndex = new(uint32(j))
		v.Name = member.Name
		v.Type = member.Type
		if inner != t {
			v.Type = &Type{Kind: Array, Length: t.Length, Element: member.Type}
		}
		if base.Location != nil {
			if next > math.MaxUint32 {
				return instructionError(m.defs[id], "block %d location overflow", id)
			}
			v.Location = new(uint32(next))
		}
		v.decorate(m.memberDecorations[memberKey{inner.ID, uint32(j)}])
		if err := emit(v, member.Type); err != nil {
			return err
		}
		next += uint64((*dest)[len(*dest)-1].Locations)
	}
	return nil
}

// Location consumption is independent of the physical vertex buffer format.
// 64-bit vectors with three or four components consume two locations.
func locationSpan(t *Type) (uint32, error) {
	var n uint64
	switch t.Kind {
	case Bool, Float, Int, Uint:
		return 1, nil
	case Vector:
		if t.Element.Width == 64 && t.Length.Value > 2 {
			return 2, nil
		}
		return 1, nil
	case Matrix, Array:
		width, err := locationSpan(t.Element)
		if err != nil {
			return 0, err
		}
		n = uint64(width) * uint64(t.Length.Value)
	case Struct:
		for _, member := range t.Members {
			width, err := locationSpan(member.Type)
			if err != nil {
				return 0, err
			}
			n += uint64(width)
		}
	default:
		return 0, fmt.Errorf("unsupported interface type %d", t.ID)
	}
	if n == 0 || n > math.MaxUint32 {
		return 0, fmt.Errorf("unresolved or overflowing location count for type %d", t.ID)
	}
	return uint32(n), nil
}
