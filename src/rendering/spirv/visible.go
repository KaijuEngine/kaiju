// Copyright (c) 2015-present Brent Farris. MIT License.

package spirv

import "encoding/binary"

// VisibleSurface recognizes the renderer's rigid position and packed visible
// incident-light reader. Like ReuseBindings, this assumes valid cooked SPIR-V.
// The caller still owns raster state, model input layout, screen extent, and
// the descriptor range of four header words followed by two full uint planes.
func VisibleSurface(vertex, fragment []byte) bool {
	if _, ok := ReuseBindings(vertex, Vertex); !ok || !OpaqueAlphaOne(fragment) {
		return false
	}
	v := visibleStage(vertex, Vertex)
	if v == nil || !v.rigidPosition() || !v.readsSafe(visiblePixel{}, false) {
		return false
	}
	f := visibleStage(fragment, Fragment)
	return f != nil && f.pixelReader()
}

const visibleABI = 0x56495331

// CacheReader is an additional version check for modules which already
// passed VisibleSurface. Require both stages to branch on the new directory
// tag. An old chart or visible shader would interpret that tag as a grid.
func CacheReader(vertex, fragment []byte) bool {
	return directoryReader(vertex, fragment, 0x53434636)
}

// PieceReader checks for the private contact rectangle ABI on both stages.
func PieceReader(vertex, fragment []byte) bool {
	return directoryReader(vertex, fragment, 0x50434531)
}

// RelayReader checks the per-pixel incident relay tag in both material
// stages. The renderer separately verifies the intermediate interface.
func RelayReader(vertex, fragment []byte) bool {
	return directoryReader(vertex, fragment, 0x524c5931)
}

func directoryReader(vertex, fragment []byte, tag uint32) bool {
	for stage, data := range map[ExecutionModel][]byte{Vertex: vertex, Fragment: fragment} {
		v := visibleStage(data, stage)
		if v == nil {
			return false
		}
		found := false
		for _, block := range v.blocks {
			for _, i := range block {
				if i.op == 250 {
					test := v.operands(i.args[0], 170, 2)
					if test != nil && v.header(test[0], 2) && v.literal(test[1], tag) {
						found = true
					}
				}
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// Index only the inlined instruction forms admitted by ReuseBindings.
// Keep body definitions separate from the declaration index.
type visibleShader struct {
	*Module
	iface                        *Interface
	globals, field, entry, coord uint32
	body                         map[uint32]instruction
	blocks                       map[uint32][]instruction
}

func visibleStage(data []byte, stage ExecutionModel) *visibleShader {
	m, err := Parse(data)
	if err != nil {
		return nil
	}
	iface, err := m.Reflect("main", stage)
	if err != nil {
		return nil
	}
	v := &visibleShader{Module: m, iface: iface, body: make(map[uint32]instruction), blocks: make(map[uint32][]instruction)}
	for _, d := range iface.Descriptors {
		switch d.Binding {
		case 0:
			v.globals = d.ID
			for i, a := range d.Block.Type.Members[:2] {
				if a.Offset == nil || *a.Offset != uint32(i*64) || a.MatrixStride != 16 || a.RowMajor || !visibleMatrix(a.Type) {
					return nil
				}
			}
		case 12:
			b := d.Block
			if b == nil || b.Unresolved || len(b.Type.Members) != 1 || b.RuntimeStride != 4 || b.RuntimeOffset != 0 {
				return nil
			}
			a := b.Type.Members[0].Type
			if a.Kind != Array || !a.Length.Runtime || a.Element.Kind != Uint || a.Element.Width != 32 {
				return nil
			}
			v.field = d.ID
		}
	}
	if v.field == 0 || v.globals == 0 {
		return nil
	}
	for _, x := range iface.Inputs {
		if x.BuiltIn != nil && *x.BuiltIn == 15 {
			v.coord = x.ID
		}
	}
	words := make([]uint32, len(data)/4)
	for i := range words {
		words[i] = binary.LittleEndian.Uint32(data[4*i:])
	}
	start := m.defs[iface.EntryPoint.ID].offset
	var label uint32
	for at := start + int(words[start]>>16); at < len(words); {
		n := int(words[at] >> 16)
		inst := instruction{words[at] & 0xffff, words[at+1 : at+n], at}
		at += n
		switch inst.op {
		case 248: // Label
			label = inst.args[0]
			if v.entry == 0 {
				v.entry = label
			}
			continue
		case opFunctionEnd:
			return v
		case 62, 246, 247, 249, 250, 251, 253: // Store, merges and terminators
		default:
			v.body[inst.args[1]] = inst
		}
		v.blocks[label] = append(v.blocks[label], inst)
	}
	return nil
}

func visibleVector(t *Type, n uint32) bool {
	return t.Kind == Vector && t.Length.Value == n && t.Element.Kind == Float && t.Element.Width == 32
}

func visibleMatrix(t *Type) bool {
	return t.Kind == Matrix && t.Length.Value == 4 && visibleVector(t.Element, 4)
}

// Return exactly n input operands, excluding result type and ID.
func (v *visibleShader) operands(id, op uint32, n int) []uint32 {
	d := v.body[id]
	if d.op != op || len(d.args) != n+2 {
		return nil
	}
	return d.args[2:]
}

func (v *visibleShader) literal(id, bits uint32) bool {
	k := v.defs[id]
	return k.op == opConstant && len(k.args) == 3 && k.args[2] == bits
}

func (v *visibleShader) pointer(id uint32) uint32 {
	if a := v.operands(id, 61, 1); a != nil {
		return a[0]
	}
	return 0
}

func (v *visibleShader) header(id, word uint32) bool {
	a := v.operands(v.pointer(id), 65, 3)
	return a != nil && a[0] == v.field && v.literal(a[1], 0) && v.literal(a[2], word)
}

// Trace the sole store of gl_PerVertex.Position all the way to the
// original input. Even a perfectly ordinary Studio graph can displace
// vertices, and a matching descriptor layout alone says nothing about it.
func (v *visibleShader) rigidPosition() bool {
	var pos, model, out, clip uint32
	for _, a := range v.iface.Inputs {
		if a.Location == nil || a.MemberIndex != nil || a.Component != 0 {
			continue
		}
		if *a.Location == 0 && visibleVector(a.Type, 3) {
			pos = a.ID
		}
		if *a.Location == 8 && visibleMatrix(a.Type) {
			model = a.ID
		}
	}
	for _, a := range v.iface.Outputs {
		if a.BuiltIn != nil && *a.BuiltIn == 0 && a.MemberIndex != nil && *a.MemberIndex == 0 && visibleVector(a.Type, 4) {
			out = a.ID
		}
	}
	if pos == 0 || model == 0 || out == 0 {
		return false
	}
	for _, block := range v.blocks {
		for _, i := range block {
			if i.op != 62 {
				continue
			}
			if i.args[0] == out {
				return false
			}
			a := v.operands(i.args[0], 65, 2)
			if a != nil && a[0] == out {
				if clip != 0 || !v.literal(a[1], 0) {
					return false
				}
				clip = i.args[1]
			}
		}
	}
	// (projection * view) * (model * vec4(Position, 1)).
	c := v.operands(clip, 145, 2)
	if c == nil {
		return false
	}
	camera, world := v.operands(c[0], 146, 2), v.operands(c[1], 145, 2)
	if camera == nil || world == nil || v.pointer(world[0]) != model {
		return false
	}
	for i, id := range camera {
		a := v.operands(v.pointer(id), 65, 2)
		if a == nil || a[0] != v.globals || !v.literal(a[1], uint32(1-i)) {
			return false
		}
	}
	vec := v.operands(world[1], 80, 4)
	if vec == nil || !v.literal(vec[3], 0x3f800000) {
		return false
	}
	for i, x := range vec[:3] {
		a := v.operands(x, 81, 2)
		if a == nil || a[1] != uint32(i) || v.pointer(a[0]) != pos {
			return false
		}
	}
	return true
}

// The shader receives [mode, width, tag, height, RG..., B0...].
// Both packed loads must be indexed by this fragment's actual coordinate.
type visiblePixel struct{ rg, b, xy uint32 }

func (v *visibleShader) half(component, channel uint32) uint32 {
	x := v.operands(component, 81, 2)
	if x == nil || x[1] != channel {
		return 0
	}
	a := v.operands(x[0], opExtInst, 3)
	if a == nil || a[1] != 62 {
		return 0
	} // GLSL.std.450 UnpackHalf2x16
	return v.pointer(a[2])
}

func (v *visibleShader) pixelReader() bool {
	if v.coord == 0 {
		return false
	}
	var pixel visiblePixel
	for id := range v.body {
		rgb := v.operands(id, 80, 3)
		if rgb == nil {
			continue
		}
		rg := v.half(rgb[0], 0)
		if rg == 0 || v.half(rgb[1], 1) != rg {
			continue
		}
		b := v.half(rgb[2], 0)
		xy := v.pixelAddress(rg, b)
		if xy == 0 {
			continue
		}
		if pixel.xy != 0 {
			return false
		}
		pixel = visiblePixel{rg, b, xy}
	}
	return pixel.xy != 0 && v.readsSafe(pixel, false) && v.readsSafe(pixel, true)
}

func (v *visibleShader) pixelAddress(rg, b uint32) uint32 {
	lo, hi := v.operands(rg, 65, 3), v.operands(b, 65, 3)
	if lo == nil || hi == nil || lo[0] != v.field || hi[0] != v.field || !v.literal(lo[1], 0) || !v.literal(hi[1], 0) {
		return 0
	}
	// at = (4 + width*y) + x, next = at + width*height.
	at, next := v.operands(lo[2], 128, 2), v.operands(hi[2], 128, 2)
	if at == nil || next == nil || next[0] != lo[2] {
		return 0
	}
	base, area := v.operands(at[0], 128, 2), v.operands(next[1], 132, 2)
	if base == nil || !v.literal(base[0], 4) || area == nil || !v.header(area[0], 1) || !v.header(area[1], 3) {
		return 0
	}
	row, x := v.operands(base[1], 132, 2), v.operands(at[1], 81, 2)
	if row == nil || row[0] != area[0] || x == nil || x[1] != 0 {
		return 0
	}
	y, xy := v.operands(row[1], 81, 2), v.operands(x[0], 109, 1)
	if y == nil || y[0] != x[0] || y[1] != 1 || xy == nil {
		return 0
	}
	coord := v.operands(xy[0], 79, 4)
	if coord == nil || coord[0] != coord[1] || coord[2] != 0 || coord[3] != 1 || v.pointer(coord[0]) != v.coord {
		return 0
	}
	return x[0]
}

// Only these two predicates have known values: comparisons of the tag
// word against a literal and all(xy < uvec2(width,height)). Fork every
// other branch. A phi can use its incoming edge only in its own block.
func (v *visibleShader) predicate(id uint32, pixel visiblePixel, inside bool) (value, known, tag bool) {
	x := v.body[id]
	if (x.op == 170 || x.op == 171) && len(x.args) == 4 && v.header(x.args[2], 2) {
		k := v.defs[x.args[3]]
		if k.op == opConstant && len(k.args) == 3 {
			match := k.args[2] == visibleABI
			return match == (x.op == 170), true, match && x.op == 170
		}
	}
	if a := v.operands(id, 155, 1); a != nil && pixel.xy != 0 {
		lt := v.operands(a[0], 176, 2)
		if lt != nil && lt[0] == pixel.xy {
			size := v.operands(lt[1], 80, 2)
			if size != nil && v.header(size[0], 1) && v.header(size[1], 3) {
				return inside, true, false
			}
		}
	}
	return false, false, false
}

// ReuseBindings excludes calls, aliases and indirect access chains. Follow
// every possible edge for the visible tag, including the legacy vertex
// lookup. Neither the fallback (zero height) nor any other out-of-bounds
// pixel may reach a dynamic read. The in-bounds path may only fetch the
// two verified plane addresses, after passing the explicit tag check.
func (v *visibleShader) readsSafe(pixel visiblePixel, inside bool) bool {
	type edge struct {
		from, to uint32
		tagged   bool
	}
	seen := make(map[edge]bool)
	stack := []edge{{to: v.entry}}
	var rg, b bool
	for len(stack) > 0 {
		e := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[e] {
			continue
		}
		seen[e] = true
		block := v.blocks[e.to]
		if len(block) == 0 {
			return false
		}
		for _, i := range block {
			a := i.args
			switch i.op {
			case 65: // AccessChain
				if a[2] != v.field {
					continue
				}
				if len(a) != 5 || !v.literal(a[3], 0) {
					return false
				}
				if k := v.defs[a[4]]; k.op == opConstant && len(k.args) == 3 && k.args[2] < 4 {
					continue
				}
				if !inside || !e.tagged {
					return false
				}
				switch a[1] {
				case pixel.rg:
					rg = true
				case pixel.b:
					b = true
				default:
					return false
				}
			case 249: // Branch
				stack = append(stack, edge{e.to, a[0], e.tagged})
			case 251: // Switch
				for j := 1; j < len(a); j += 2 {
					stack = append(stack, edge{e.to, a[j], e.tagged})
				}
			case 250: // BranchConditional
				cond := a[0]
				if phi := v.body[cond]; phi.op == 245 && phi.offset >= block[0].offset && phi.offset < i.offset {
					for j := 3; j < len(phi.args); j += 2 {
						if phi.args[j] == e.from {
							cond = phi.args[j-1]
							break
						}
					}
				}
				negate := v.operands(cond, 168, 1)
				if negate != nil {
					cond = negate[0]
				}
				value, known, tag := v.predicate(cond, pixel, inside)
				// Short-circuit && chains carry the preceding branch
				// condition through a phi on the skipped edge.
				if prev := v.blocks[e.from]; !known && len(prev) > 0 {
					last := prev[len(prev)-1]
					if last.op == 250 && last.args[0] == cond && last.args[1] != last.args[2] {
						value, known = last.args[1] == e.to, true
					}
				}
				if negate != nil {
					value = !value
				}
				if !known || value {
					stack = append(stack, edge{e.to, a[1], e.tagged || tag})
				}
				if !known || !value {
					stack = append(stack, edge{e.to, a[2], e.tagged || tag})
				}
			}
		}
	}
	return rg == inside && b == inside
}
