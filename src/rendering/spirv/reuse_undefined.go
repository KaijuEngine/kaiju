// Copyright (c) 2015-present Brent Farris. MIT License.

package spirv

import "slices"

// Optimized shaders use OpUndef for dead vector lanes and guarded loop
// results. Follow only these two cases, refusing any observable use. The
// extra sweeps are capped regardless of the number of uses or loop edges.
func (m *Module) reuseDefined(body []uint32) bool {
	type lanes struct{ id, mask, width uint32 }
	var work []lanes
	for id, inst := range m.defs {
		if inst.op == opUndef {
			work = append(work, lanes{id, 15, 0})
		}
	}
	guards := 8
	for budget := 32; len(work) > 0; budget-- {
		if budget == 0 || len(work) > budget {
			return false
		}
		v := work[len(work)-1]
		work = work[:len(work)-1]
		var label uint32
		for w := body; len(w) > 0; {
			n := int(w[0] >> 16)
			op, a := w[0]&0xffff, w[1:n]
			w = w[n:]
			if op == 248 {
				label = a[0]
			}
			if !slices.Contains(a, v.id) {
				continue
			}
			var mask, width uint32
			switch op {
			case 80, 82, 245: // vector construct, insert or phi
				if a[1] == v.id {
					if slices.Contains(a[2:], v.id) {
						return false
					}
					continue
				}
				if op == 245 && m.defs[v.id].op == opUndef {
					if guards == 0 || !m.reuseGuardedPhi(body, label, a, v.id) {
						return false
					}
					guards--
					continue
				}
				t := m.defs[a[0]]
				if t.op != opTypeVector || t.args[2] > 4 {
					return false
				}
				width = t.args[2]
				switch op {
				case 80:
					// Exactly one scalar per lane.
					if uint32(len(a)-2) != t.args[2] {
						return false
					}
					for j, arg := range a[2:] {
						if arg == v.id {
							mask |= 1 << j
						}
					}
				case 82:
					if a[2] == v.id || a[3] != v.id || a[4] >= t.args[2] {
						return false
					}
					mask = v.mask &^ (1 << a[4])
				case 245:
					mask = v.mask
				}
			case 79: // Shuffle from the same vector, reading only known lanes.
				if a[2] != v.id || a[3] != v.id {
					return false
				}
				for _, lane := range a[4:] {
					if lane >= v.width || v.mask&(1<<lane) != 0 {
						return false
					}
				}
			case 81: // Extract a single initialized component.
				if a[2] != v.id || a[3] >= v.width || v.mask&(1<<a[3]) != 0 {
					return false
				}
			default:
				return false
			}
			if mask != 0 {
				work = append(work, lanes{a[1], mask, width})
			}
		}
	}
	return true
}

// An inlined early return can leave a value undefined when a loop found
// nothing. In that block a parallel boolean phi must be false on *each*
// such predecessor. The only allowed use is a phi in the true successor
// taking the result specifically on that true edge.
func (m *Module) reuseGuardedPhi(body []uint32, from uint32, phi []uint32, undef uint32) bool {
	var label, target uint32
	var selectors [][]uint32
	for w := body; len(w) > 0; {
		n := int(w[0] >> 16)
		op, a := w[0]&0xffff, w[1:n]
		w = w[n:]
		if op == 248 {
			label = a[0]
		}
		if label == from {
			if op == 245 && m.defs[a[0]].op == opTypeBool {
				selectors = append(selectors, a)
			}
			if op == 250 && a[1] != a[2] {
				for _, b := range selectors {
					if b[1] != a[0] || len(b) != len(phi) {
						continue
					}
					for j := 2; j < len(phi); j += 2 {
						if b[j+1] != phi[j+1] || phi[j] == undef && m.defs[b[j]].op != opConstantFalse {
							return false
						}
					}
					target = a[1]
				}
			}
		}
		if !slices.Contains(a, phi[1]) {
			continue
		}
		if op != 245 || slices.Contains(a[2:], phi[1]) && (target == 0 || label != target) {
			return false
		}
		for j := 2; j < len(a); j += 2 {
			if a[j] == phi[1] && a[j+1] != from {
				return false
			}
		}
	}
	return target != 0
}
