// Copyright (c) 2015-present Brent Farris. MIT License.
package material_workspace

import (
	"testing"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	m "kaijuengine.com/materials"
)

func TestRVTPalette(t *testing.T) {
	w := &Workspace{ed: channelTestEditor{terrain: &channelTestTerrain{}}, tab: "graph", catalog: "Nodes"}
	w.state.Doc = m.New("Valley", m.DomainSurface)
	w.state.Doc.Nodes = []m.Node{m.Constant("moss", m.Color, .1, .6, .2)}
	w.state.Doc.Outputs["color"] = "moss"
	w.graph.Bind(w)
	t.Cleanup(w.graph.Close)
	for _, name := range []string{"Connect RVT Output", "RVT Sample group"} {
		found := false
		for _, row := range w.items() {
			if row.name == name {
				row.pick()
				found = true
				break
			}
		}
		if !found {
			t.Fatal("missing graph action", name)
		}
	}
	if n := ms.FindNode(&w.state.Doc, "", w.selected); n == nil || n.Op != "rvt_sample" || w.graph.model.Types["rvtNormal"] != m.WorldNormal || w.graph.model.Types["rvtValid"] != m.Float || w.state.Doc.Outputs["rvt_color"] != "moss" {
		t.Fatal("incorrect sample or output", w.message)
	}
	w.Undo()
	if len(w.state.Doc.Nodes) != 1 || len(w.state.Doc.Parameters) != 0 || w.state.Doc.Outputs["rvt_color"] != "moss" {
		t.Fatal("partial undo")
	}
	w.Redo()
	if len(w.state.Doc.Parameters) != 4 {
		t.Fatal("partial redo")
	}
}
