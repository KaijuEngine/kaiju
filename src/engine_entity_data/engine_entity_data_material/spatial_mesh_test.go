package engine_entity_data_material

import (
	"reflect"
	"testing"

	"kaijuengine.com/matrix"
)

func TestSpatialMeshHLODLevels(t *testing.T) {
	s := SpatialMesh{Distance: 200, HLODSource: HLODSourceKey("detail", []string{"coverage", "rock"})}
	for i := 1; i <= 4; i++ {
		s.SetHLODLevel(i, "proxy", matrix.Float(i*30), 1<<(i-1), []string{"base", "scree"})
	}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 4; i++ {
		id, d, count, pages := s.SpatialMeshLODLevel(i, "detail", []string{"coverage", "rock", "weather"})
		if id != "proxy" || d != matrix.Float(i*30) || count != 1<<(i-1) || !reflect.DeepEqual(pages, []string{"base", "scree"}) {
			t.Fatal(i, id, d, count, pages)
		}
		if id, _, _, _ := s.SpatialMeshLODLevel(i, "detail", []string{"changed", "rock"}); id != "" {
			t.Fatal("stale atlas accepted")
		}
	}
	for _, bad := range []func(*SpatialMesh){
		func(b *SpatialMesh) { b.HLOD2Distance = b.HLODDistance },
		func(b *SpatialMesh) { b.HLOD3Distance = b.Distance + 1 },
		func(b *SpatialMesh) { b.HLOD4Members = 2 },
		func(b *SpatialMesh) { b.HLOD4Weight1 = "" },
		func(b *SpatialMesh) { b.HLOD2Weight3 = "extra" },
		func(b *SpatialMesh) { b.HLOD2Mesh = "" },
	} {
		value := s
		bad(&value)
		if value.Validate() == nil {
			t.Fatal("invalid HLOD chain accepted", value)
		}
	}
	s.SetHLODLevel(2, "", 0, 0, nil)
	if err := s.Validate(); err != nil {
		t.Fatal("sparse levels invalid", err)
	}
	fields := s.HLODFields()
	if fields["HLOD2Weight2"] != "" || fields["HLOD2Mesh"] != "" || fields["HLOD2Members"] != 0 || fields["HLOD4Weight2"] != "scree" {
		t.Fatal("stale or lost higher-level data", fields)
	}
}
