// Copyright (c) 2015-present Brent Farris. MIT License.

package materials

import "strconv"

// VertexMotion retains the original query for callers tracking time and view.
func (p Program) VertexMotion() (supported, usesTime, usesView bool) {
	supported, usesTime, usesView, _ = p.VertexMotionInputs()
	return
}

// VertexMotionInputs reports dependencies of the mesh position alone.
// Time or lighting used only for varyings does not trigger a motion draw.
func (p Program) VertexMotionInputs() (supported, usesTime, usesView, usesLight bool) {
	if len(p.Modules) != 2 || p.Modules[0].Stage != Vertex {
		return false, false, false, false
	}
	vertex := p.Modules[0]
	id, ok := vertex.Outputs["position"]
	if !ok || id < 0 || id >= len(vertex.Instructions) {
		return false, false, false, false
	}
	live := make([]bool, id+1)
	live[id] = true
	for i := id; i >= 0; i-- {
		if !live[i] {
			continue
		}
		ins := vertex.Instructions[i]
		for _, input := range ins.Args {
			if input < 0 || input >= i {
				return false, false, false, false
			}
			live[input] = true
		}
		switch ins.Op {
		case "time":
			usesTime = true
		case "view":
			usesView = true
		case "light":
			usesLight = true
		}
	}
	return true, usesTime, usesView, usesLight
}

// Each instance record starts with four model columns. The remaining
// attributes, including individual matrix columns, occupy one uvec4 each.
func motionAttribute(index int, typ string) string {
	word := "skinData[recordBase + " + strconv.Itoa(4+index) + "u]"
	switch typ {
	case "int":
		return "int(" + word + ".x)"
	case "uint":
		return word + ".x"
	case "float":
		word += ".x"
	case "vec2":
		word += ".xy"
	case "vec3":
		word += ".xyz"
	}
	return "uintBitsToFloat(" + word + ")"
}
