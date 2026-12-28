// Copyright (c) 2015-present Brent Farris. MIT License.
package materials

import (
	"fmt"
	"strconv"
)

func isRVTSample(op string) bool {
	return op == "rvt_sample" || op == "rvt_attributes" || op == "rvt_extra"
}

// The last row of the nearest-filtered table stores the volume descriptor.
// Keep sampler handles at the point of use for portable Vulkan GLSL. Results
// are shared by all attributes read with the same table, atlas and position.
func (e *emitter) emitRVT(op string, args []string, slots map[[2]string]int) (string, error) {
	if e.rvtLookups == nil {
		e.rvtLookups = make(map[[5]string]string)
	}
	key := [5]string(args)
	prefix, exists := e.rvtLookups[key]
	if !exists {
		prefix = "rvt" + strconv.Itoa(len(e.values)) + "_"
		e.rvtLookups[key] = prefix
		var size, lookup [2]string
		var pageTable string
		for i := range 2 {
			tex, smp := args[2*i], args[2*i+1]
			if slots != nil {
				slot, ok := slots[[2]string{tex, smp}]
				if !ok {
					return "", fmt.Errorf("RVT Sample requires bound table and atlas samplers")
				}
				n := strconv.Itoa(slot)
				tex, smp = e.syntax("textures["+n+"]", "tex"+n), "smp"+n
			} else if !e.wgsl {
				tex = callExpr("sampler2D", tex, smp)
			}
			if i == 0 {
				pageTable = tex
			}
			size[i] = e.syntax("vec2(textureSize("+tex+", 0))", "vec2f(textureDimensions("+tex+", 0))")
			lookup[i] = e.syntax("textureLod("+tex+", ", "textureSampleLevel("+tex+", "+smp+", ")
		}
		v2, v3, v4 := e.typ(Vec2), e.typ(Vec3), e.typ(Vec4)
		local := func(t Type, n, expr string) string {
			id := prefix + n
			e.write("    %s %s = %s;", e.syntax(e.typ(t), "let"), id, expr)
			return id
		}
		table := local(Vec2, "table", size[0])
		atlas := local(Vec2, "atlas", size[1])
		metaTexel := func(i int) string {
			return lookup[0] + v2 + "(" + strconv.Itoa(i) + ".5, " + table + ".y - 0.5) / " + table + ", 0.0)"
		}
		meta := local(Vec4, "meta", "round("+metaTexel(0)+" * 255.0)")
		choose := func(test, a, b string) string {
			return e.syntax("("+test+" ? "+a+" : "+b+")", callExpr("select", b, a, test))
		}
		// Dense tables retain the original 255 marker. Adaptive tables
		// store log2(virtual side) in the same byte, independent of the
		// dimensions of the packed directory and its fine regions.
		adaptive := local(Bool, "adaptive", meta+".w >= 243.0 && "+meta+".w <= 249.0")
		layoutOK := local(Bool, "layoutOK", table+".x >= 8.0 && ("+adaptive+" || ("+meta+".w == 255.0 && "+table+".y == "+table+".x + 1.0))")
		side := local(Float, "side", choose(adaptive, "round(exp2(clamp("+meta+".w - 240.0, 3.0, 9.0)))", table+".x"))
		leaf := local(Float, "leaf", choose(adaptive, "clamp("+side+" / 32.0, 2.0, 8.0)", "1.0"))
		var corner [6]string
		for i := range 6 {
			corner[i] = e.syntax("uintBitsToFloat(packUnorm4x8(", "bitcast<f32>(pack4x8unorm(") + metaTexel(i+1) + "))"
		}
		lo := local(Vec3, "lo", callExpr(v3, corner[:3]...))
		hi := local(Vec3, "hi", callExpr(v3, corner[3:]...))
		point := local(Vec3, "point", "("+args[4]+" - "+lo+") / max("+hi+" - "+lo+", "+v3+"(0.000001))")
		uv := local(Vec2, "uv", "clamp("+point+".xz, "+v2+"(0.0), "+v2+"(0.99999994)) * "+side)
		directory := local(Vec2, "directory", "floor("+uv+" / "+leaf+")")
		fetch := func(address string) string {
			return "round(" + lookup[0] + "(" + address + " + " + v2 + "(0.5)) / " + table + ", 0.0) * 255.0)"
		}
		page := prefix + "page"
		e.write("    %s %s = %s;", e.syntax(v4, "var"), page, fetch(directory))
		e.write("    if (%s && %s.z == 254.0) {", adaptive, page)
		e.write("        %s = %s;", page, fetch("("+page+".xy - "+directory+") * "+leaf+" + floor("+uv+")"))
		e.write("    }")
		stride := local(Float, "stride", atlas+".x / max("+meta+".y, 1.0)")
		if e.rvtFeedback {
			e.write("    kaijuRequestRVT(%s, %s, %s, %s - 2.0 * %s.x, %s, %s);", pageTable, point, uv, stride, meta, side, layoutOK)
		}
		inner := local(Vec2, "local", "fract("+uv+" / exp2(min(255.0 - "+page+".w, 31.0)))")
		address := local(Vec2, "address", "("+page+".xy * "+stride+" + "+v2+"("+meta+".x) + "+inner+" * ("+stride+" - 2.0 * "+meta+".x)) / "+atlas)
		sample := local(Vec4, "base", lookup[1]+address+", 0.0)")
		boundary := local(Vec3, "edge", "min("+point+", "+v3+"(1.0) - "+point+")")
		valid := local(Bool, "valid", layoutOK+" && "+page+".z == 255.0 && "+sample+".w * 255.0 >= 0.5 && min(min("+boundary+".x, "+boundary+".y), "+boundary+".z) >= 0.0")
		// Extended pages use RG as the high and low bytes of height. A
		// hardware-filtered UNORM sample may round each byte separately.
		// Interpolate in float to retain precision across high-byte changes.
		extended := local(Bool, "extended", meta+".z == 3.0")
		origin := local(Vec2, "origin", "("+address+" + "+v2+"(0.0, 2.0 / 3.0)) * "+atlas+" - "+v2+"(0.5)")
		frac := local(Vec2, "frac", "fract("+origin+")")
		pixel := func(dx, dy string) string {
			return lookup[1] + "(floor(" + origin + ") + " + v2 + "(" + dx + ", " + dy + ")) / " + atlas + ", 0.0)"
		}
		row := func(y string) string { return callExpr("mix", pixel("0.5", y), pixel("1.5", y), frac+".x") }
		packed := local(Vec4, "packed", choose(extended, callExpr("mix", row("0.5"), row("1.5"), frac+".y"), v4+"(0.0, 0.0, 1.0, 0.0)"))
		relative := choose(extended, "dot("+packed+".xy, "+v2+"(256.0, 1.0)) / 257.0", "("+sample+".w * 255.0 - 1.0) / 254.0")
		y := local(Float, "height", "mix("+lo+".y, "+hi+".y, "+relative+")")
		local(Vec4, "contact", choose(valid, v4+"("+sample+".xyz, "+y+")", v4+"(0.0, 0.0, 0.0, -3.0e38)"))
		// Compilers remove this independent sample for color-only graphs.
		extra := lookup[1] + address + " + " + v2 + "(0.0, 1.0 / max(" + meta + ".z, 1.0)), 0.0)"
		local(Vec4, "attributes", choose(valid+" && "+meta+".z >= 2.0", extra, v4+"(0.5)"))
		local(Vec4, "extra", choose(valid, v4+"("+packed+".zw, 0.0, 0.0)", v4+"(0.0)"))
	}
	if op == "rvt_extra" {
		return prefix + "extra", nil
	}
	if op == "rvt_attributes" {
		return prefix + "attributes", nil
	}
	return prefix + "contact", nil
}

func (e *emitter) emitRVTNormal(value string) string {
	id := "oct" + strconv.Itoa(len(e.values))
	v2, v3 := e.typ(Vec2), e.typ(Vec3)
	e.write("    %s %s = %s.xy * 2.0 - %s(1.0);", e.syntax(v2, "let"), id, value, v2)
	e.write("    %s %sY = 1.0 - abs(%s.x) - abs(%s.y);", e.syntax(e.typ(Float), "let"), id, id, id)
	e.write("    %s %sXZ = %s - (step(%s(0.0), %s) * 2.0 - %s(1.0)) * max(-%sY, 0.0);", e.syntax(v2, "let"), id, id, v2, id, v2, id)
	return "normalize(" + v3 + "(" + id + "XZ.x, " + id + "Y, " + id + "XZ.y))"
}
