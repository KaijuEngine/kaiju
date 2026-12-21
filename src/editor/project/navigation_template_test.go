package project

import (
	"encoding/json"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/stages"
	data "kaijuengine.com/engine_entity_data/engine_entity_data_navigation"
	"kaijuengine.com/matrix"
)

func TestNavigationTemplateArchiveOwner(t *testing.T) {
	var p Project
	p.ensureBuiltInEntityDataBindings()
	bindings := bindingsByID(p.entityData)
	source := stages.EntityDescription{
		Id: "owner", Scale: matrix.Vec3One(),
		Children: []stages.EntityDescription{{
			Id: "gate", Scale: matrix.Vec3One(), DataBinding: []stages.EntityDataBinding{{
				RegistraionKey: pod.QualifiedNameForLayout(data.NavigationSilhouette{}),
				Fields:         map[string]any{"Owner": "owner", "Disabled": true},
			}},
		}},
	}
	raw, err := json.Marshal(source)
	if err != nil {
		t.Fatal(err)
	}
	archive, err := bindings.serializeHierarchy(nil, raw, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	desc, err := stages.EntityDescriptionArchiveDeserializer(archive)
	if err != nil {
		t.Fatal(err)
	}
	stages.RegenerateEntityIdsAndRewriteReferences(&desc)
	child := desc.Children[0]
	if len(child.DataBinding) != 0 || len(child.RawDataBinding) != 1 {
		t.Fatalf("missing packed silhouette: %+v", child)
	}
	got, ok := child.RawDataBinding[0].(data.NavigationSilhouette)
	if !ok || !got.Disabled || got.Owner == "owner" || got.Owner != engine.EntityId(desc.Id) {
		t.Fatalf("failed packed owner remap to %q: %+v", desc.Id, child.RawDataBinding[0])
	}
}
