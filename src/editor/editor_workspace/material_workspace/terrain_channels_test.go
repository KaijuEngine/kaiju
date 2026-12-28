package material_workspace

import (
	"strings"
	"testing"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/editor/editor_workspace"
	m "kaijuengine.com/materials"
)

type channelTestTerrain struct {
	editor_workspace.Workspace
	names []string
}

func (t *channelTestTerrain) TerrainMaterialChannels() []string { return t.names }

type channelTestEditor struct {
	editor_workspace.WorkspaceEditorInterface
	terrain *channelTestTerrain
}

func (e channelTestEditor) Workspace(id string) (editor_workspace.Workspace, bool) {
	return e.terrain, id == "mesh-terrain"
}

func TestTerrainChannelPalette(t *testing.T) {
	terrain := &channelTestTerrain{names: []string{"Snow", "Soil", "Wet bank"}}
	w := &Workspace{ed: channelTestEditor{terrain: terrain}, tab: "graph", catalog: "Nodes"}
	w.state.Doc = m.New("Valley", m.DomainSurface)
	w.graph.Bind(w)
	t.Cleanup(w.graph.Close)
	for _, item := range w.items() {
		if item.name != "Wet bank  ·  atlas0.z" {
			continue
		}
		item.pick()
		n := ms.FindNode(&w.state.Doc, "", w.selected)
		if n == nil || n.Op != "z" || n.Label != "Wet bank" || w.graph.model.Types[w.selected] != m.Float {
			t.Fatal("weight insertion failed", w.message)
		}
		w.Undo()
		if len(w.state.Doc.Nodes) != 0 || len(w.state.Doc.Parameters) != 0 {
			t.Fatal("partial undo")
		}
		w.Redo()
		if len(w.state.Doc.Parameters) != 2 {
			t.Fatal("partial redo")
		}
		terrain.names = []string{"Wet bank", "Soil", "Snow"}
		item.pick()
		if !strings.Contains(w.message, "order has changed") {
			t.Fatal("obsolete palette changed graph")
		}
		return
	}
	t.Fatal("current terrain slot missing from Nodes")
}
