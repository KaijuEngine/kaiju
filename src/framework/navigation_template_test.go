package framework

import (
	"bytes"
	"encoding/json"
	"kaijuengine.com/build"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/stages"
	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/engine/systems/navigation/navasset"
	data "kaijuengine.com/engine_entity_data/engine_entity_data_navigation"
	"kaijuengine.com/matrix"
	"testing"
)

func TestNavigationTemplateBindings(t *testing.T) {
	source := nav.Source{Faces: []nav.Face{{Area: nav.Walk, Points: [3]nav.Position{{0, 0, 0}, {4, 0, 12}, {12, 0, 0}}}}}
	m, err := (nav.TerrainBaker{}).Bake(t.Context(), source, []nav.Profile{data.DefaultProfile().Profile()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	files, err := navasset.Encode("room", m, 0)
	if err != nil {
		t.Fatal(err)
	}
	gate := stages.EntityDescription{Id: "gate", Scale: matrix.Vec3One(), Children: []stages.EntityDescription{{Id: "cut", Scale: matrix.Vec3One()}}}
	cut := data.NavigationSilhouette{Owner: "gate"}
	if build.Debug {
		gate.Children[0].DataBinding = []stages.EntityDataBinding{{RegistraionKey: pod.QualifiedNameForLayout(cut), Fields: map[string]any{"Owner": "gate"}}}
		files["template"], err = json.Marshal(gate)
	} else {
		gate.Children[0].RawDataBinding = []any{cut}
		var buf bytes.Buffer
		err = pod.NewEncoder(&buf).Encode(gate)
		files["template"] = buf.Bytes()
	}
	if err != nil {
		t.Fatal(err)
	}
	h := engine.NewHost("template", nil, assets.NewMockDB(files))
	h.BeginNavigationStage("room")
	root := h.NewEntity()
	root.Transform.SetPosition(matrix.Vec3{1, 0, 2})
	h.StartNavigation(root, "walker", 1, 128)
	n := h.Navigation()
	if err := n.Error(); err != nil {
		t.Fatal(err)
	}
	var gates []*engine.Entity
	for _, x := range []matrix.Float{2, 5} {
		owner, err := SpawnTemplateWithTransform("template", h, root, matrix.Vec3{x, 0, 0}, matrix.Vec3{}, matrix.Vec3One())
		if err != nil {
			t.Fatal(err)
		}
		gates = append(gates, owner)
		c, ok := n.World().Silhouette(string(owner.Children[0].Id()))
		if !ok || c.Owner != string(owner.Id()) || !c.Blocking || c.Box.Center != (nav.Position{float32(1 + x), 0, 2}) {
			t.Fatalf("wrong template pose or owner %+v", c)
		}
	}
	if !n.SetSilhouette(gates[0].Id(), false) {
		t.Fatal("owner not registered")
	}
	a, _ := n.World().Silhouette(string(gates[0].Children[0].Id()))
	b, _ := n.World().Silhouette(string(gates[1].Children[0].Id()))
	if a.Blocking || !b.Blocking {
		t.Fatal("spawned cuts share state")
	}
}
