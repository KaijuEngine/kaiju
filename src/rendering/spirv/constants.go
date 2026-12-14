package spirv

import (
	"cmp"
	"fmt"
	"math"
	"slices"
)

// Scalar literals are encoded low word first, even in a big-endian module.
// Preserve floating-point payloads and strip sign extension on narrow ints.
func scalarBits(i instruction, t *Type) (uint64, error) {
	switch i.op {
	case opSpecConstantTrue, opSpecConstantFalse:
		if t.Kind != Bool {
			return 0, instructionError(i, "boolean constant requires bool type")
		}
		if i.op == opSpecConstantTrue {
			return 1, nil
		}
		return 0, nil
	case opConstant, opSpecConstant:
		if t.Kind != Float && t.Kind != Int && t.Kind != Uint {
			return 0, instructionError(i, "invalid literal constant type ID %d", t.ID)
		}
		words := i.args[2:]
		if len(words) != int((t.Width+31)/32) {
			return 0, instructionError(i, "wrong literal word count for %d-bit constant", t.Width)
		}
		if t.Width == 64 {
			return uint64(words[0]) | uint64(words[1])<<32, nil
		}
		return uint64(words[0]) & ((1 << t.Width) - 1), nil
	default:
		return 0, instructionError(i, "expected scalar constant")
	}
}

func (r *resolver) dimension(id uint32) (Dimension, error) {
	i, ok := r.m.defs[id]
	if !ok {
		return Dimension{}, fmt.Errorf("undefined dimension ID %d", id)
	}
	switch i.op {
	case opConstant, opSpecConstant, opSpecConstantOp:
	default:
		return Dimension{}, instructionError(i, "dimension ID %d must be an integer constant", id)
	}
	t, err := r.resolve(i.args[0])
	if err != nil {
		return Dimension{}, err
	}
	if t.Kind != Int && t.Kind != Uint {
		return Dimension{}, instructionError(i, "dimension ID %d must have integer type", id)
	}
	d := Dimension{ID: id}
	if i.op == opSpecConstantOp {
		// Preserve the expression ID rather than interpreting shader code.
		d.Unresolved = true
		return d, nil
	}
	value, err := scalarBits(i, t)
	if err != nil {
		return Dimension{}, err
	}
	if value == 0 || value > math.MaxUint32 || (t.Kind == Int && value>>(t.Width-1) != 0) {
		return Dimension{}, instructionError(i, "dimension ID %d must be a positive 32-bit value", id)
	}
	d.Value = uint32(value)
	d.SpecID = decorationValue(r.m.decorations[id], decorationSpecId)
	return d, nil
}

// Only SpecId-decorated scalar constants are independently configurable.
// Composite and derived constants may depend on these leaves.
func (r *resolver) specializations() ([]SpecializationConstant, error) {
	var out []SpecializationConstant
	for id, decorations := range r.m.decorations {
		if spec, ok := decorations[decorationSpecId]; ok {
			out = append(out, SpecializationConstant{ID: id, SpecID: spec[0], Name: r.m.names[id]})
		}
	}
	slices.SortFunc(out, func(a, b SpecializationConstant) int {
		return cmp.Or(cmp.Compare(a.SpecID, b.SpecID), cmp.Compare(a.ID, b.ID))
	})
	for n := range out {
		c := &out[n]
		i, ok := r.m.defs[c.ID]
		if !ok {
			return nil, fmt.Errorf("undefined specialization constant ID %d", c.ID)
		}
		switch i.op {
		case opSpecConstant, opSpecConstantTrue, opSpecConstantFalse:
		default:
			return nil, instructionError(i, "SpecId requires a scalar specialization constant at ID %d", c.ID)
		}
		t, err := r.resolve(i.args[0])
		if err != nil {
			return nil, err
		}
		c.Type = t
		c.DefaultBits, err = scalarBits(i, t)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}
