// Copyright (c) 2015-present Brent Farris. MIT License.

package automation

import (
	"testing"

	"kaijuengine.com/engine/stages"
	skin "kaijuengine.com/engine_entity_data/engine_entity_data_skin_animation"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func TestPreviewMorphsArePerEntity(t *testing.T) {
	mesh := meshData{Verts: []rendering.Vertex{{}}, MorphTargets: []rendering.MorphTarget{{Name: "Size", DefaultWeight: .25, Positions: []matrix.Vec3{{4, 0, 0}}}}}
	e := stages.EntityDescription{DataBinding: []stages.EntityDataBinding{{RegistraionKey: skin.BindingKey(), Fields: map[string]any{"MorphWeights": []any{map[string]any{"Name": "Size", "Weight": .75}}}}}}
	v, err := previewVertices(mesh, &e)
	if err != nil || v[0].Position[0] != 3 {
		t.Fatalf("override %v %v", v, err)
	}
	v, err = previewVertices(mesh, &stages.EntityDescription{})
	if err != nil || v[0].Position[0] != 1 || mesh.Verts[0].Position[0] != 0 {
		t.Fatalf("default %v %v", v, err)
	}
}
