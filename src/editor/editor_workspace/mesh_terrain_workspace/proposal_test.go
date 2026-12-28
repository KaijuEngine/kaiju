package mesh_terrain_workspace

import (
	"strings"
	"testing"

	terrain "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/matrix"
)

func TestTerrainProposalSummary(t *testing.T) {
	current := &terrain.Session{Doc: terrain.Document{Layers: []terrain.Layer{{
		Name: "River", Opacity: 1, Operations: []terrain.Operation{{
			Tool: "spline", Label: "River bed", Value: .32, Points: []matrix.Vec3{{1, 2, 3}},
		}},
	}}}}
	draft := current.Clone()
	draft.Layer(0).Operations[0].Value = .48
	if got := proposalSummary(current, draft); got != "River bed · Target 0.32 to 0.48. Controls show current values." {
		t.Fatal(got)
	}
	draft.Layer(0).Operations[0].Value = .32
	draft.Layer(0).Operations[0].Points[0][0] = 4
	if got := proposalSummary(current, draft); !strings.Contains(got, "faces") || strings.Contains(got, "Target") {
		t.Fatal(got)
	}
	draft.Doc.Layers = append(draft.Doc.Layers, terrain.Layer{Name: "Plants"})
	if got := proposalSummary(current, draft); !strings.Contains(got, "Layers 1 to 2") {
		t.Fatal(got)
	}
}
