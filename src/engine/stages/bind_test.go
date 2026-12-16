package stages

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"kaijuengine.com/build"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	gameplay "kaijuengine.com/engine_entity_data/engine_entity_data_gameplay"
	"kaijuengine.com/matrix"
)

func TestStageReferencesBindAfterRoundTrip(t *testing.T) {
	if err := registerStageComponents(); err != nil {
		t.Fatal(err)
	}
	s := Stage{}
	role := func(id, name, target string, many bool) {
		r := gameplay.StageReference{Role: name, Target: engine.EntityId(target), Many: many}
		s.Entities = append(s.Entities, EntityDescription{Id: id, Scale: matrix.Vec3One(), DataBinding: []EntityDataBinding{{
			RegistraionKey: pod.QualifiedNameForLayout(r), Fields: map[string]any{"Role": name, "Target": target, "Many": many},
		}}, RawDataBinding: []any{r}})
	}
	role("player-link", "hero", "pip", false)
	role("second", "Guards", "guard2", true)
	role("first", "Guards", "guard1", true)
	s.Entities = append(s.Entities, EntityDescription{Id: "pip", Name: "Renamed", Scale: matrix.Vec3One()})
	for _, id := range []string{"guard1", "guard2"} {
		p := stageComponentData{Value: 3}
		s.Entities = append(s.Entities, EntityDescription{Id: id, Name: "Guard", Scale: matrix.Vec3One(), DataBinding: []EntityDataBinding{{
			RegistraionKey: pod.QualifiedNameForLayout(p), Fields: map[string]any{"Value": 3},
		}}, RawDataBinding: []any{p}})
	}
	var buf bytes.Buffer
	if build.Debug {
		if err := json.NewEncoder(&buf).Encode(s.ToMinimized()); err != nil {
			t.Fatal(err)
		}
	} else {
		// Release packaging replaces JSON field maps with concrete bindings.
		for i := range s.Entities {
			s.Entities[i].DataBinding = nil
		}
		if err := pod.NewEncoder(&buf).Encode(s); err != nil {
			t.Fatal(err)
		}
	}
	decoded, err := Deserialize(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	h := engine.NewHost("stage references", nil, nil)
	loaded := decoded.Load(h)
	type scene struct {
		Player *engine.Entity `stage:"hero"`
		Guards []Component[stageComponentData]
		Local  bool `stage:"-"`
	}
	refs, err := Bind[scene](loaded)
	if err != nil {
		t.Fatal(err)
	}
	if refs.Player != loaded.EntitiesById["pip"] || refs.Player.Name() != "Renamed" || len(refs.Guards) != 2 || refs.Guards[0].Entity.Id() != "guard2" {
		t.Fatal(refs)
	}
	guard := refs.Guards[0]
	if p, ok := guard.Get(); !ok || p.Value != 3 {
		t.Fatal("test component was not bound")
	}
	if _, err := Bind[struct{ Guards *engine.Entity }](loaded); err == nil {
		t.Fatal("list accepted as single")
	}
	if _, err := Bind[struct{ Prize *engine.Entity }](loaded); err == nil {
		t.Fatal("missing role accepted")
	}
	if _, err := Bind[struct {
		Guards []Component[stageComponentBehavior]
	}](loaded); err == nil {
		t.Fatal("bound incompatible component")
	}
	if _, err := Bind[int](loaded); err == nil {
		t.Fatal("nonstruct accepted")
	}
	if !engine.RemoveComponent[stageComponentData](guard.Entity) {
		t.Fatal("missing attachment")
	}
	if _, ok := guard.Get(); ok {
		t.Fatal("stale component after removal")
	}
	delete(loaded.EntitiesById, "pip")
	missing, err := Bind[scene](loaded)
	if err == nil || !strings.Contains(err.Error(), "pip") || missing.Player != nil || missing.Guards != nil {
		t.Fatal(missing, err)
	}
}
