// Copyright (c) 2015-present Brent Farris. MIT License.

package materialstudio

import (
	"errors"
	"slices"
	"strings"

	"kaijuengine.com/materials"
)

// AddRamp declares an ordinary reusable function that maps a scalar to a
// three-stop color gradient or response curve. The middle stop can travel,
// and the artist can blend between linear and eased segments. Controls are
// document parameters so all calls share the same interactive response.
func AddRamp(d *materials.Document, color bool) (string, error) {
	if d.Version != materials.Version {
		return "", errors.New("unsupported material document")
	}
	name, typ := "Curve", materials.Float
	stops := []materials.Parameter{
		libraryScalar("start", "Start", 0, 0, 1),
		libraryScalar("middle", "Middle", .68, 0, 1),
		libraryScalar("end", "End", 1, 0, 1),
	}
	if color {
		name, typ = "Gradient", materials.Color
		stops = []materials.Parameter{
			libraryTint("start", "Start", .025, .01, .12),
			libraryTint("middle", "Middle", .93, .15, .08),
			libraryTint("end", "End", 1, .85, .27),
		}
	}
	id := nextGraphID(name, func(candidate string) bool {
		return slices.ContainsFunc(d.Functions, func(fn materials.Function) bool { return fn.ID == candidate }) ||
			slices.ContainsFunc(d.Parameters, func(p materials.Parameter) bool { return strings.HasPrefix(p.ID, candidate+".") })
	})
	fn := materials.Function{
		ID: id, Label: id, Inputs: []materials.Port{{ID: "position", Type: materials.Float}},
		Nodes:  []materials.Node{{ID: "position", Op: "input", Ref: "position"}},
		Output: typ, Result: "result",
	}
	controls := append(stops, libraryScalar("pivot", "Middle position", .5, .01, .99), libraryScalar("easing", "Smoothness", .65, 0, 1))
	for _, p := range controls {
		fn.Nodes = append(fn.Nodes, materials.Node{ID: p.ID, Op: "param", Ref: id + "." + p.ID})
		p.ID, p.Group = id+"."+p.ID, id
		d.Parameters = append(d.Parameters, p)
	}
	// Clamp in the graph too. Gameplay can supply values outside UI ranges.
	fn.Nodes = append(fn.Nodes,
		materials.Constant("min", materials.Float, .01),
		materials.Constant("max", materials.Float, .99),
		materials.Constant("zero", materials.Float, 0),
		materials.Constant("one", materials.Float, 1),
		materials.Apply("split", "clamp", "pivot", "min", "max"),
		materials.Apply("softness", "saturate", "easing"),
		materials.Apply("left", "div", "position", "split"),
		materials.Apply("offset", "sub", "position", "split"),
		materials.Apply("span", "one_minus", "split"),
		materials.Apply("right", "div", "offset", "span"))
	for _, side := range []string{"left", "right"} {
		fn.Nodes = append(fn.Nodes,
			materials.Apply(side+"Linear", "saturate", side),
			materials.Apply(side+"Smooth", "smoothstep", "zero", "one", side),
			materials.Apply(side+"Weight", "mix", side+"Linear", side+"Smooth", "softness"))
	}
	fn.Nodes = append(fn.Nodes,
		materials.Apply("first", "mix", "start", "middle", "leftWeight"),
		materials.Apply("result", "mix", "first", "end", "rightWeight"))
	arrangeNodes(fn.Nodes)
	d.Functions = append(d.Functions, fn)
	return id, nil
}
