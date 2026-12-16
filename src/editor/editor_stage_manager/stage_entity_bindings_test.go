package editor_stage_manager

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"kaijuengine.com/editor/memento"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/stages"
)

func bindingTestStage(t *testing.T) (*StageManager, *project.Project) {
	t.Helper()
	m, p := undiscoveredStage(t)
	p.ReadSourceCode()
	if _, ok := p.EntityDataBinding("gameplay.Spinner"); !ok {
		t.Fatal("failed to discover fixture")
	}
	return m, p
}

func undiscoveredStage(t *testing.T) (*StageManager, *project.Project) {
	t.Helper()
	host := engine.NewHost("binding-test", nil, nil)
	history := &memento.History{}
	history.Initialize(32)
	m := &StageManager{}
	m.Initialize(host, history, nil)
	p := &project.Project{}
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	p.FileSystem().Root = root
	t.Setenv("GOWORK", "off")
	for _, dir := range []string{"engine", "engine_entity_data", "src/gameplay"} {
		if err := root.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	for name, data := range map[string]string{
		"go.mod":                     "module kaijuengine.com\n\ngo 1.26.0\n",
		"engine_entity_data/data.go": "package engine_entity_data\n",
		"engine/engine.go": `package engine
type Entity struct{}
type Host struct{}
type Context struct{}
type EntityData interface { Init(*Entity, *Host) }
func RegisterEntityData(EntityData) error { return nil }
`,
	} {
		if err := root.WriteFile(name, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	const source = `package gameplay
import "kaijuengine.com/engine"
func init() { engine.RegisterEntityData(Spinner{}) }
type Spinner struct {
	internal string
	Speed int
}
func (Spinner) Init(e *engine.Entity, host *engine.Host) {}

//kaiju:component controller
//kaiju:version 2
//kaiju:migrate {"from":1,"rename":{"rpm":"speed"},"convert":{"speed":"int"}}
type Controller struct {
	Rate int "field:\"speed\" formerly:\"Speed\""
}
`
	if err := root.WriteFile("src/gameplay/spinner.go", []byte(source), 0644); err != nil {
		t.Fatal(err)
	}
	return m, p
}

func TestStageMigrationsPreserveUnresolvedVersions(t *testing.T) {
	m, p := bindingTestStage(t)
	old := []stages.EntityDataBinding{
		{RegistraionKey: "controller", Fields: map[string]any{"rpm": "42", "unknown": true}},
		{RegistraionKey: "controller", Version: 2, Fields: map[string]any{"Speed": 9}},
		{RegistraionKey: "controller", Version: 1, Fields: map[string]any{"rpm": "invalid"}},
		{RegistraionKey: "controller", Version: 2, Fields: map[string]any{"speed": 2, "Speed": 3}},
		{RegistraionKey: "controller", Version: 3, Fields: map[string]any{"speed": 5}},
		{RegistraionKey: "missing-script", Version: 8, Fields: map[string]any{"label": "keep"}},
	}
	wanted := append([]stages.EntityDataBinding{
		{RegistraionKey: "controller", Version: 2, Fields: map[string]any{"speed": 42, "unknown": true}},
		{RegistraionKey: "controller", Version: 2, Fields: map[string]any{"speed": 9}},
	}, old[2:]...)
	e := &StageEntity{}
	e.loadDataBindings(p, old)
	if entries := e.DataBindingsByKey("controller"); len(entries) != 2 {
		t.Fatalf("expected two successfully migrated entries, got %d", len(entries))
	}
	got := m.entityToTemplate(e).DataBinding
	if !reflect.DeepEqual(got, wanted) || old[0].Fields["rpm"] != "42" {
		t.Fatalf("migration changed source fields or saved the wrong data: %+v", got)
	}
	e.loadDataBindings(p, got)
	if again := m.entityToTemplate(e).DataBinding; !reflect.DeepEqual(again, wanted) {
		t.Fatalf("reloaded data = %+v", again)
	}
}

func TestPreserveUnresolvedBindingsOnStageAndTemplateSave(t *testing.T) {
	m, p := bindingTestStage(t)
	const raw = `[
		{"RegistraionKey":"missing.Data","Fields":{"Items":[1,null,{"Name":"wood"}]}},
		{"RegistraionKey":"gameplay.Spinner","Fields":{"Speed":3,"Previous":[0,1,2]}},
		{"RegistraionKey":"missing.Data","Fields":{"Name":"second"}},
		{"RegistraionKey":"gameplay.Spinner","Fields":{"Speed":"fast","Previous":true}},
		{"RegistraionKey":"gameplay.Spinner","Fields":{"Speed":7}}
	]`
	var bindings, want []stages.EntityDataBinding
	for _, target := range []*[]stages.EntityDataBinding{&bindings, &want} {
		if err := json.Unmarshal([]byte(raw), target); err != nil {
			t.Fatal(err)
		}
	}
	desc := stages.EntityDescription{Id: "parent", Children: []stages.EntityDescription{{Id: "child", DataBinding: bindings}}}
	root, err := m.importEntityByDescription(m.host, p, nil, &desc)
	if err != nil {
		t.Fatal(err)
	}
	child := EntityToStageEntity(root.Children[0])
	child.SetName("renamed")
	if got := child.DataBindingsByKey("gameplay.Spinner"); len(got) != 2 {
		t.Fatalf("expected two editable spinners, got %d", len(got))
	} else {
		got[0].SetFieldByName("Speed", 12)
	}
	want[1].Fields["Speed"] = float64(12)
	check := func(saved stages.EntityDescription) {
		t.Helper()
		got := saved.Children[0]
		if got.Name != "renamed" || !reflect.DeepEqual(got.DataBinding, want) {
			t.Fatalf("saved child = %#v, want bindings %#v", got, want)
		}
	}
	snapshot := m.Snapshot()
	data, err := json.Marshal(snapshot.ToMinimized())
	if err != nil {
		t.Fatal(err)
	}
	var minimized stages.StageJson
	if err := json.Unmarshal(data, &minimized); err != nil {
		t.Fatal(err)
	}
	var reloaded stages.Stage
	reloaded.FromMinimized(minimized)
	check(reloaded.Entities[0])

	template, err := json.Marshal(m.entityToTemplate(root))
	if err != nil {
		t.Fatal(err)
	}
	var decoded stages.EntityDescription
	if err := json.Unmarshal(template, &decoded); err != nil {
		t.Fatal(err)
	}
	check(decoded)
}

func TestAuthoringPreservesMissingBindingsThroughUndo(t *testing.T) {
	m, p := bindingTestStage(t)
	missing := stages.EntityDataBinding{RegistraionKey: "missing.Data", Fields: map[string]any{"Label": "keep"}}
	entity := stages.EntityDescription{Id: "a", DataBinding: []stages.EntityDataBinding{missing}}
	if err := m.ApplyStage(p, stages.Stage{Entities: []stages.EntityDescription{entity}}); err != nil {
		t.Fatal(err)
	}
	s := m.Snapshot()
	s.Entities[0].DataBinding = append(s.Entities[0].DataBinding, stages.EntityDataBinding{
		RegistraionKey: "gameplay.Spinner", Fields: map[string]any{"Speed": 7},
	})
	if err := m.ApplyStage(p, s); err != nil {
		t.Fatal(err)
	}
	check := func(count int) {
		t.Helper()
		got := m.Snapshot().Entities[0].DataBinding
		if len(got) != count || !reflect.DeepEqual(got[0], missing) {
			t.Fatalf("got bindings %#v, want %d with missing binding first", got, count)
		}
	}
	check(2)
	m.history.Undo()
	check(1)
	m.history.Redo()
	check(2)
	e := m.List()[0]
	entry := e.DataBindings()[0]
	e.DetachDataBinding(entry)
	if got := m.Snapshot().Entities[0].DataBinding; len(got) != 1 || got[0].RegistraionKey != "gameplay.Spinner" {
		t.Fatalf("explicit detach left bindings %#v", got)
	}
	e.InsertDataBinding(0, entry)
	check(2)
}
