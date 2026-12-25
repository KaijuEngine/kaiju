// Copyright (c) 2015-present Brent Farris. MIT License.
package spirv

import "slices"

const (
	tileABI                   = 0x54494c31
	capabilityInputAttachment = 40
	opReadTile                = 98 // OpImageRead
)

// TileReader checks the opt-in material pair used with the opaque incident
// producer. The renderer must also prove the render pass, its dependency,
// the actual descriptor and the identity of the writer and depth winner.
func TileReader(vertex, fragment []byte) bool {
	if _, ok := ReuseBindings(vertex, Vertex); !ok {
		return false
	}
	if _, ok := TileBindings(fragment); !ok {
		return false
	}
	v := visibleStage(vertex, Vertex)
	return v != nil && v.rigidPosition() && directoryReader(vertex, fragment, tileABI)
}

// TileBindings extends the ordinary reuse proof solely for this fragment's
// guarded read of the local color attachment. It never admits a shadow,
// vertex or ordinary material under that exception.
func TileBindings(fragment []byte) ([]Descriptor, bool) {
	return reuseBindings(fragment, Fragment, false, true)
}

func tileInput(f *Interface) uint32 {
	var modes uint32
	for _, m := range f.ExecutionModes {
		if m.IDs || len(m.Operands) != 0 || (m.Mode != 7 && m.Mode != 9) {
			return 0
		}
		modes |= 1 << m.Mode
	}
	if modes != 1<<7|1<<9 { // OriginUpperLeft and EarlyFragmentTests
		return 0
	}
	var input uint32
	for _, d := range f.Descriptors {
		if d.Kind != InputAttachment {
			continue
		}
		i := d.Image
		if input != 0 || d.Set != 0 || d.Binding != 15 || d.Count != 1 || len(d.Dimensions) != 0 ||
			d.InputAttachmentIndex == nil || *d.InputAttachmentIndex != 0 || d.NonReadable ||
			i == nil || i.Dim != "SubpassData" || i.Multisampled || i.Arrayed || i.Sampled != 2 ||
			i.Depth != 0 || i.Format != 0 || i.Scalar == nil || i.Scalar.Kind != Float || i.Scalar.Width != 32 {
			return 0
		}
		input = d.ID
	}
	return input
}

// Only accept the compiler's subpassLoad(input) form: one direct
// OpImageRead with a constant zero ivec2 and no optional operands.
// Two nested guards certify the tile tag and the current frame's active
// writer. Helpers must not race updates from a neighboring primitive.
func (v *visibleShader) tileRead(input uint32) bool {
	var helper uint32
	for _, x := range v.iface.Inputs {
		if x.BuiltIn != nil && *x.BuiltIn == builtInHelperInvocation {
			if helper != 0 || x.Type.Kind != Bool {
				return false
			}
			helper = x.ID
		}
	}
	var dst uint32
	for id, block := range v.blocks {
		for _, i := range block {
			if i.op != opReadTile {
				continue
			}
			a := i.args
			if dst != 0 || len(a) != 4 || v.pointer(a[2]) != input {
				return false
			}
			z := v.defs[a[3]]
			if z.op != opConstantComposite || len(z.args) != 4 || !v.literal(z.args[2], 0) || z.args[2] != z.args[3] {
				return false
			}
			t := v.defs[z.args[0]]
			if t.op != opTypeVector || len(t.args) != 3 || t.args[2] != 2 || v.defs[t.args[1]].op != opTypeInt {
				return false
			}
			dst = id
		}
	}
	if dst == 0 || helper == 0 {
		return false
	}
	parent, active := v.tileGuard(dst)
	// The short-circuit "enabled && !helper" compiles to a two-way
	// phi. A disabled writer goes directly to the merge with false.
	both := v.operands(active, 245, 4)
	if both == nil || v.blocks[parent][0].op != 245 || v.blocks[parent][0].args[1] != active {
		return false
	}
	on, enabled := v.tileGuard(both[3])
	if on == 0 || on != both[1] || enabled != both[0] {
		return false
	}
	branch, skip := v.blocks[on], v.blocks[both[3]]
	if branch[len(branch)-1].args[2] != parent || skip[len(skip)-1].op != 249 || skip[len(skip)-1].args[0] != parent {
		return false
	}
	tagBlock, tag := v.tileGuard(on)
	test := v.operands(tag, 170, 2)
	if test == nil || !v.header(test[0], 2) || !v.literal(test[1], tileABI) {
		return false
	}
	_, size := v.tileGuard(tagBlock)
	gt := v.operands(size, 173, 2) // signed array length > 4
	if gt == nil || !v.literal(gt[1], 4) {
		return false
	}
	cast := v.operands(gt[0], 124, 1)
	if cast == nil {
		return false
	}
	length := v.operands(cast[0], 68, 2)
	if length == nil || length[0] != v.field || length[1] != 0 {
		return false
	}
	enable, nonhelper := v.operands(both[0], 170, 2), v.operands(both[2], 168, 1)
	if enable == nil || !v.header(enable[0], 0) || !v.literal(enable[1], 1) ||
		nonhelper == nil || v.pointer(nonhelper[0]) != helper {
		return false
	}
	// Reject any other helper-dependent operation. ReuseBindings normally
	// forbids this builtin completely. Count literal collisions as uses.
	for _, id := range []uint32{helper, nonhelper[0], both[2], active} {
		uses := 0
		for _, block := range v.blocks {
			for _, i := range block {
				if i.offset != v.body[id].offset && slices.Contains(i.args, id) {
					uses++
				}
			}
		}
		if uses != 1 {
			return false
		}
	}
	return true
}

// Require one incoming edge, the true successor of a conditional. Reject
// alternative entry via an unconditional branch, switch or backedge.
func (v *visibleShader) tileGuard(dst uint32) (parent, condition uint32) {
	if dst == 0 || dst == v.entry {
		return 0, 0
	}
	for id, block := range v.blocks {
		last := block[len(block)-1]
		a := last.args
		switch last.op {
		case 249:
			if a[0] == dst {
				return 0, 0
			}
		case 250:
			if a[2] == dst || a[1] == dst && parent != 0 {
				return 0, 0
			}
			if a[1] == dst {
				parent, condition = id, a[0]
			}
		case 251:
			for j := 1; j < len(a); j += 2 {
				if a[j] == dst {
					return 0, 0
				}
			}
		}
	}
	return parent, condition
}
