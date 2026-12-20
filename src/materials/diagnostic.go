// Copyright (c) 2015-present Brent Farris. MIT License.

package materials

import (
	"fmt"
	"slices"
)

// DiagnosticOutput selects a private, uncombined replay of a Studio surface.
// Origin identifies an invocation, e.g. nodes/paint/highlight/threshold.
type DiagnosticOutput struct {
	Origin   string
	Coverage bool
}

// Trace finds a value by its exact inlined source path. Multiple paths may
// refer to the same instruction after common subexpression elimination.
func (m Module) Trace(origin string) (int, []string, error) {
	id := -1
	for i, v := range m.Instructions {
		if slices.Contains(v.Origins, origin) {
			id = i
			break
		}
	}
	if id < 0 {
		return -1, nil, fmt.Errorf("%s: no active %s value at this path", origin, m.Stage)
	}
	seen := make([]bool, len(m.Instructions))
	seen[id] = true
	var paths []string
	for i := id; i >= 0; i-- {
		if !seen[i] {
			continue
		}
		v := m.Instructions[i]
		paths = append(paths, v.Origins...)
		for _, a := range v.Args {
			seen[a] = true
		}
	}
	return id, paths, nil
}

// The signed UV frame is computed before discard, while derivatives are valid.
// A zero tangent means the UVs do not determine a basis at this fragment.
const probeFrame = `    vec3 probeDX = dFdx(fragPos), probeDY = dFdy(fragPos);
    vec2 probeDU = dFdx(probeUV), probeDV = dFdy(probeUV);
    float probeDet = probeDU.x*probeDV.y - probeDU.y*probeDV.x;
    vec3 probeT = (probeDX*probeDV.y - probeDY*probeDU.y)*sign(probeDet);
    vec3 probeB = (probeDY*probeDU.x - probeDX*probeDV.x)*sign(probeDet);
    probeT -= N*dot(N,probeT);
    probeT = dot(probeT,probeT)>1e-24 ? normalize(probeT) : vec3(0.0);`

func (e *rendererEmitter) emitDiagnostic() error {
	if e.Blend == "transparent" {
		e.write("    if (materialValue.a < 0.001) discard;")
	}
	if e.DiagnosticOutput.Coverage {
		e.write("    outColor = vec4(1.0);")
		e.write("    outPosition = outNormal = vec4(0.0);")
		return nil
	}
	value := "materialValue"
	if origin := e.DiagnosticOutput.Origin; origin != "" {
		id, _, err := e.Module.Trace(origin)
		if err != nil {
			return err
		}
		v := e.values[id]
		switch e.Instructions[id].Type {
		case Bool:
			value = "vec4(" + v + " ? 1.0 : 0.0)"
		case Float, Int:
			value = "vec4(float(" + v + "))"
		case Vec2, UV:
			value = "vec4(" + v + ",0.0,0.0)"
		case Color, Vec3, WorldDirection, WorldNormal, ObjectNormal, WorldPosition, ObjectPosition, TangentNormal:
			value = "vec4(" + v + ",0.0)"
		case Surface, Vec4:
			value = v
		case Light:
			value = "vec4(" + v + ".intensity,0.0)"
		default:
			return problem(origin, "select a scalar, vector or surface result")
		}
	}
	e.write("    outColor = materialValue;")
	e.write("    outPosition = vec4(fragPos,probeUV.x);")
	e.write("    outNormal = vec4(N,probeUV.y);")
	if e.PBR {
		e.write("    probeMaterial = vec4(roughness,metallic,occlusion,transmission);")
	} else {
		e.write("    probeMaterial = vec4(%s,%s,%s,%s);", e.output("roughness", "0.0"), e.output("metallic", "0.0"), e.output("occlusion", "1.0"), e.output("transmission", "0.0"))
	}
	e.write("    probeTangent = vec4(probeT,sign(dot(cross(N,probeT),probeB)));")
	e.write("    probeValue = %s;", value)
	e.write("    probeLight = vec4(incidentLight(fragPos).direction,1.0);")
	return nil
}
