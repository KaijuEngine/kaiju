// Copyright (c) 2015-present Brent Farris. MIT License.
package material_workspace

import (
	"testing"

	m "kaijuengine.com/materials"
)

func TestGIBakeOutputPalette(t *testing.T) {
	for _, domain := range []m.Domain{m.DomainSurface, m.DomainUnlit} {
		t.Run(string(domain), func(t *testing.T) { testGIBakePalette(t, domain) })
	}
}

func testGIBakePalette(t *testing.T, domain m.Domain) {
	w := &Workspace{ed: channelTestEditor{terrain: &channelTestTerrain{}}, tab: "graph", catalog: "Nodes"}
	w.state.Doc = m.New("Wall", domain)
	w.state.Doc.Nodes = []m.Node{m.Constant("paint", m.Color, .1, .6, .2)}
	w.state.Doc.Outputs["color"] = "paint"
	w.graph.Bind(w)
	t.Cleanup(w.graph.Close)
	for _, row := range w.items() {
		if row.name == "Connect Bake Output" {
			row.pick()
			break
		}
	}
	if w.state.Doc.Outputs["bake_albedo"] != "paint" {
		t.Fatal("missing albedo", w.message)
	}
	w.Undo()
	if w.state.Doc.Outputs["bake_albedo"] != "" || w.state.Doc.Outputs["color"] != "paint" {
		t.Fatal("partial undo")
	}
	w.Redo()
	if w.state.Doc.Outputs["bake_albedo"] != "paint" {
		t.Fatal("partial redo")
	}
}
