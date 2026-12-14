package authoring

import (
	"reflect"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine_entity_data/content_id"
	"kaijuengine.com/matrix"
)

type schemaDefaults struct {
	private int
	Speed   matrix.Float `default:"10" clamp:"-90,90"`
	Count   int          `clamp:"3,0,10"`
	Axis    matrix.Vec3  `default:"0,1,0"`
	Target  engine.EntityId
	Asset   content_id.Mesh `visible:"false"`
}

func (schemaDefaults) Init(*engine.Entity, *engine.Host) {}

func TestInitialBindingUsesSchemaDefaultsAndConcreteTypes(t *testing.T) {
	binding, err := initialBinding(schemaDefaults{})
	if err != nil {
		t.Fatal(err)
	}
	if binding.RegistraionKey != pod.QualifiedNameForLayout(schemaDefaults{}) {
		t.Fatalf("unexpected registration key %q", binding.RegistraionKey)
	}
	want := args{
		"Speed": matrix.Float(10), "Count": 3, "Axis": matrix.Vec3Up(),
		"Target": engine.EntityId(""), "Asset": content_id.Mesh(""),
	}
	if !reflect.DeepEqual(binding.Fields, want) {
		t.Fatalf("fields = %#v, want %#v", binding.Fields, want)
	}
}

type invalidSchemaDefaults struct {
	Count int `default:"bad"`
}

func (invalidSchemaDefaults) Init(*engine.Entity, *engine.Host) {}

func TestInitialBindingRejectsInvalidDefaults(t *testing.T) {
	if _, err := initialBinding(invalidSchemaDefaults{}); err == nil {
		t.Fatal("expected an error for an invalid numeric default")
	}
}
