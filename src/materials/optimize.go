package materials

import "kaijuengine.com/matrix"

// A uniform rotation of mesh UVs is affine and commutes with perspective
// interpolation. Use the existing UV channel when this is its only consumer.
// Leave varying angles, dependent coordinates and multiple UV uses alone.
func planUV(vertex, fragment *stageBuilder) {
	ops := fragment.Instructions
	rotation := -1
	for i, ins := range ops {
		for _, arg := range ins.Args {
			if ops[arg].Op != "uv" {
				continue
			}
			if rotation >= 0 || ins.Op != "rotate_uv" {
				return
			}
			rotation = i
		}
	}
	if rotation < 0 {
		return
	}
	rot := ops[rotation]
	angle := ops[rot.Args[1]]
	switch angle.Op {
	case "param", "time", "const":
	default:
		return
	}
	uv := ops[rot.Args[0]]
	rot.Args = []int{vertex.intern(uv), vertex.intern(angle)}
	vertex.Outputs["uv"] = vertex.intern(rot)
	ops[rotation] = Instruction{Op: "uv", Type: UV, Origins: rot.Origins}
}

// Folding can orphan the instructions used to produce a constant. Mark
// backwards in topological order, then compact and renumber in one pass.
func (m *stageBuilder) prune() {
	live := make([]bool, len(m.Instructions))
	for _, id := range m.Outputs {
		live[id] = true
	}
	for i := len(live) - 1; i >= 0; i-- {
		if live[i] {
			for _, arg := range m.Instructions[i].Args {
				live[arg] = true
			}
		}
	}
	ids := make([]int, len(live))
	kept := m.Instructions[:0]
	for i, ins := range m.Instructions {
		if !live[i] {
			continue
		}
		for j, arg := range ins.Args {
			ins.Args[j] = ids[arg]
		}
		ids[i] = len(kept)
		kept = append(kept, ins)
	}
	clear(m.Instructions[len(kept):])
	m.Instructions = kept
	for name, id := range m.Outputs {
		m.Outputs[name] = ids[id]
	}
}

// Fold only operations whose rounding we can reproduce in f32. Leave matrix
// products, undefined domains and device-dependent transcendentals to targets.
func fold(ins Instruction, instructions []Instruction) []matrix.Float {
	if len(ins.Args) == 0 || ins.Type == Int || numericWidth(ins.Type) == 0 {
		return nil
	}
	for _, a := range ins.Args {
		if instructions[a].Op != "const" || instructions[a].Type == Int || len(instructions[a].Value) > 4 {
			return nil
		}
	}
	value := func(i, c int) float32 {
		v := instructions[ins.Args[i]].Value
		if len(v) == 1 {
			return float32(v[0])
		}
		return float32(v[c])
	}
	out := make([]matrix.Float, numericWidth(ins.Type))
	for i := range out {
		var x float32
		switch ins.Op {
		case "vec2", "vec3", "vec4", "color", "make_uv":
			x = value(i, 0)
		case "one_minus":
			x = 1 - value(0, i)
		case "saturate":
			x = min(max(value(0, i), 0), 1)
		case "not":
			x = 1 - value(0, 0)
		case "add", "sub", "mul", "div", "min", "max", "greater", "less", "equal", "and", "or":
			a, b := value(0, i), value(1, i)
			switch ins.Op {
			case "add":
				x = a + b
			case "sub":
				x = a - b
			case "mul":
				x = a * b
			case "div":
				if b == 0 {
					return nil
				}
				x = a / b
			case "min":
				x = min(a, b)
			case "max":
				x = max(a, b)
			case "greater":
				if a > b {
					x = 1
				}
			case "less":
				if a < b {
					x = 1
				}
			case "equal":
				if a == b {
					x = 1
				}
			case "and":
				x = min(a, b)
			case "or":
				x = max(a, b)
			}
		default:
			return nil
		}
		if matrix.IsInf(x, 0) || matrix.IsNaN(x) {
			return nil
		}
		out[i] = matrix.Float(x)
	}
	return out
}
