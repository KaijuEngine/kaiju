// Copyright (c) 2015-present Brent Farris. MIT License.

package materials

import (
	"fmt"
	"strconv"
	"strings"

	"kaijuengine.com/matrix"
)

// MeshWGSL selects the same surface variant as the GLSL material compiler.
// The host retains the original packed model and parameter record. Reading
// it through a storage buffer avoids exhausting browser vertex attributes.
type MeshWGSL struct {
	Skinned, PBR, TwoSided bool
	Blend                  string
	AlphaCutoff            matrix.Float
	UDIM                   []VirtualSample // resident tile grids in sampler order
}

// MeshCode holds the graph-dependent parts of a WebGPU pipeline. The renderer
// supplies mesh transforms, texture bindings, lighting and the two entry points.
type MeshCode struct {
	Helpers, Varyings, Vertex, Fragment string
	Scene                               bool
}

// WebMesh emits optimized graph expressions into the renderer's WGSL template.
// offsets gives the original byte offset of each attribute after the model.
func (p Program) WebMesh(opt MeshWGSL, shadow bool, offsets []uint32) (MeshCode, error) {
	var out MeshCode
	layout, err := p.RendererLayout()
	if err != nil {
		return out, err
	}
	if len(layout.Attributes) != len(offsets) || len(p.Modules) != 2 || p.Modules[0].Stage != Vertex || p.Modules[1].Stage != Fragment {
		return out, fmt.Errorf("web mesh record does not match graph")
	}
	masked := opt.Blend == "masked"
	if shadow {
		p = p.depthVariant(masked)
	}
	slots := make(map[[2]string]int)
	for i, s := range layout.Samplers {
		slots[[2]string{s.Texture.Name, s.Sampler.Name}] = i
	}
	if len(p.Reflection.Varyings) > 9 {
		return out, fmt.Errorf("web mesh exceeds 16 interstage locations")
	}
	var varyings strings.Builder
	for _, m := range p.Modules {
		e := emitter{Module: m, Reflection: p.Reflection, wgsl: true, params: map[string]string{}, lines: map[int][]string{}}
		if m.Stage == Vertex {
			for i, v := range e.Varyings {
				flat := ""
				if v.Type == Int || v.Type == Bool {
					flat = "@interpolate(flat) "
				}
				fmt.Fprintf(&varyings, " @location(%d) %sio%d: %s,\n", 7+i, flat, v.Location, e.storageType(v.Type))
			}
		}
		index := 0
		for _, f := range e.Fields {
			_, width, cols := rendererAttributeShape(f.Type)
			parts := make([]string, cols)
			for i := range cols {
				word := fmt.Sprintf("base + %du", offsets[index]/4)
				index++
				switch f.Type {
				case Int:
					parts[i] = "bitcast<i32>(instanceWord(" + word + "))"
				case Bool:
					parts[i] = "(instanceWord(" + word + ") != 0u)"
				default:
					parts[i] = fmt.Sprintf("read%d(%s)", width, word)
				}
			}
			value := parts[0]
			if cols > 1 {
				value = callExpr(e.typ(f.Type), parts...)
			}
			e.params[f.Name] = value
		}
		for _, r := range e.Resources {
			e.params[r.Name] = r.Name
		}
		for _, ins := range e.Instructions {
			if ins.Op == "noise" && out.Helpers == "" {
				var h emitter
				h.wgsl = true
				h.noiseHelpers()
				out.Helpers = h.code.String()
			}
		}
		if err := e.emitInstructions(func(ins Instruction, args []string) (string, error) {
			if ins.Op == "uv1" {
				return "mesh.morph.xy", nil
			}
			pos := "fin.worldPos"
			if m.Stage == Vertex {
				pos = "(world * vec4f(meshPosition, 1.0)).xyz"
			}
			switch ins.Op {
			case "normal":
				if m.Stage == Vertex {
					return "vertexNormal", nil
				}
			case "world_position":
				return pos, nil
			case "view":
				return "normalize(g[16].xyz - " + pos + ")", nil
			case "time":
				return "g[17].w", nil
			case "light":
				return "incidentLight(" + pos + ")", nil
			case "rvt_sample", "rvt_attributes", "rvt_extra":
				return e.emitRVT(ins.Op, args, slots)
			case "sample", "sample_level":
				k, ok := slots[[2]string{args[0], args[1]}]
				if !ok {
					return "", fmt.Errorf("missing combined sampler")
				}
				id := strconv.Itoa(k)
				lod := ""
				if ins.Op == "sample_level" {
					lod = args[3]
				}
				uv := args[2]
				for i, grid := range opt.UDIM {
					if grid.Slot != k {
						continue
					}
					// The merged image starts at the upper left with 1001
					// in the bottom row. Ordinary overrides use their own UVs.
					uv = fmt.Sprintf("select(%s, (%s + vec2f(0.0, %d.0)) / vec2f(%d.0, %d.0), textureDimensions(tex%d, 0).x > 1u)",
						uv, uv, grid.UDIMRows-1, grid.UDIMCols, grid.UDIMRows, len(layout.Samplers)+2*i)
					break
				}
				sample := e.sample("tex"+id, "smp"+id, uv, lod)
				if ins.Type == Color {
					sample = "linearColor(" + sample + ".rgb)"
				}
				return sample, nil
			case "scene_color", "scene_depth":
				out.Scene = true
				if opt.Blend != "transparent" || shadow || m.Stage != Fragment {
					return "", fmt.Errorf("scene reads require a transparent WebGPU surface")
				}
				if ins.Op == "scene_color" {
					return callExpr("textureSampleLevel", "sceneColor", "sceneSampler", args[0], "0.0") + ".rgb", nil
				}
				return callExpr("sceneDepthAt", args[0]), nil
			}
			return e.expression(ins, args)
		}); err != nil {
			return out, err
		}
		if m.Stage == Vertex {
			e.write("    let vertexPosition = %s;", e.output("position", "meshPosition"))
			e.write("    let vertexUV = %s;", e.output("uv", "meshUV"))
			if err := e.emitVaryings("vout."); err != nil {
				return out, err
			}
			out.Vertex = e.code.String()
			continue
		}
		cutoff := opt.AlphaCutoff
		if cutoff == 0 {
			cutoff = 0.5
		}
		if shadow {
			if masked {
				e.write("    if (%s < %g) { discard; }", e.output("opacity", "1.0"), cutoff)
			}
		} else {
			color, err := e.fragmentValue()
			if err != nil {
				return out, err
			}
			e.write("    let value = %s;", color)
			if opt.PBR {
				e.write("    var n = normalize(%s);", e.output("normal", "fin.worldNormal"))
				if id, ok := e.Outputs["normal_map"]; ok {
					e.write("    n = materialNormal(%s.rgb, n, fin.worldPos, %s);", e.values[id], e.normalMapUV(id, "fin.uv0"))
				}
				if opt.TwoSided || masked {
					e.write("    if (!front) { n = -n; }")
				}
			}
			if masked {
				e.write("    if (value.a < %g) { discard; }", cutoff)
			}
			rgb := "value.rgb"
			if opt.PBR {
				rgb = callExpr("shade", "fin.vertexGI", "fin.worldPos", "n", "value.rgb", e.output("metallic", "0.0"), e.output("roughness", "0.5"),
					e.output("occlusion", "1.0"), e.output("emission", "vec3f(0.0)"), e.output("transmission", "0.0"))
			}
			alpha := "1.0"
			if opt.Blend == "transparent" {
				alpha = "saturate(value.a)"
			}
			e.write("    return vec4f(%s, %s);", rgb, alpha)
		}
		out.Fragment = e.code.String()
	}
	out.Varyings = varyings.String()
	return out, nil
}
