package editor_stage_manager

import (
	"encoding/json"
	"reflect"
	"testing"

	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/matrix"
)

func TestOverwriteKeepsLocalComponentEdits(t *testing.T) {
	m, p := bindingTestStage(t)
	*p.CacheDatabase() = db.New()
	tpl := stages.EntityDescription{Id: "rotor", Name: "Rotor", Scale: matrix.Vec3One(),
		DataBinding: []stages.EntityDataBinding{{RegistraionKey: "gameplay.Spinner", Fields: map[string]any{"Speed": 2}}}}
	raw, err := json.Marshal(tpl)
	if err != nil {
		t.Fatal(err)
	}
	cc, err := db.SaveDocument("Rotor", "", raw, db.Template{}, p.FileSystem(), p.CacheDatabase())
	if err != nil {
		t.Fatal(err)
	}
	var selected *StageEntity
	for i, speed := range []int{7, 2, 5} {
		e, err := m.SpawnTemplate(m.host, p, &cc, matrix.Vec3{float32(i), 0, 0})
		if err != nil {
			t.Fatal(err)
		}
		if err = e.DataBindingsByKey("gameplay.Spinner")[0].TrySetFieldByName("Speed", speed); err != nil {
			t.Fatal(err)
		}
		selected = e
	}
	for _, speed := range []int{5, 9} {
		if err = selected.DataBindingsByKey("gameplay.Spinner")[0].TrySetFieldByName("Speed", speed); err != nil {
			t.Fatal(err)
		}
		if err = m.overwriteTemplate(selected, p); err != nil {
			t.Fatal(err)
		}
		seen := map[int]string{}
		for _, d := range m.Snapshot().Entities {
			raw, err = json.Marshal(d.DataBinding[0].Fields["Speed"])
			if err != nil {
				t.Fatal(err)
			}
			seen[int(d.Position[0])] = string(raw)
		}
		expected, _ := json.Marshal(speed)
		if !reflect.DeepEqual(seen, map[int]string{0: "7", 1: string(expected), 2: string(expected)}) {
			t.Fatal("wrong local or inherited values", seen)
		}
	}
}

func TestMergeNestedTemplateEdit(t *testing.T) {
	type row = map[string]any
	old := []any{row{"n": 1, "other": 2}, row{"n": 3}}
	local := []any{row{"n": 4, "other": 2}, row{"n": 3}}
	next := []any{row{"n": 5, "other": 6}, row{"n": 7}}
	want := []any{row{"n": 4, "other": 6}, row{"n": 7}}
	if got := mergeTemplateField(old, local, next); !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
	shorter := old[:1]
	if got := mergeTemplateField(old, old, shorter); !reflect.DeepEqual(got, shorter) {
		t.Fatal(got)
	}
	if got := mergeTemplateField(old, shorter, next); !reflect.DeepEqual(got, shorter) {
		t.Fatal(got)
	}
}
