package automation

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine/component_schema"
)

func TestComponentSchemaInspection(t *testing.T) {
	type Other struct{}
	type Spinner struct {
		Speed   int  `clamp:"0,-20,30" tip:"Degrees per second"`
		Enabled bool `default:"false" visible:"false"`
		Mode    int
		Mask    uint64 `default:"18446744073709551615"`
	}
	g := codegen.GeneratedTypeFromValue("motion.Spinner", Spinner{})
	g.FieldGens[2].EnumValues = map[string]any{"Stopped": 0, "Playing": 1}
	o, _ := testSession()
	before := o.Current
	before.Bindings = project.ComponentBindings{g, codegen.GeneratedTypeFromValue("alpha.Other", Other{})}
	s := Session("editor", o, Permissions{})
	if ops := s.Help("kaiju.components."); len(ops) != 2 || ops[0].Effect != "read" || ops[1].Effect != "read" {
		t.Fatalf("component help: %+v", ops)
	}
	server := httptest.NewServer(mcp.HTTPHandler("test", s.Handler()))
	defer server.Close()
	h := mcp.Client(server.URL+"/mcp", "test")
	inspect := func(req string) string {
		t.Helper()
		r, err := h(t.Context(), "inspect", json.RawMessage(req))
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(r.Data.(Args)["result"])
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if got := inspect(`{"query":"components.list","limit":1}`); got != `[{"id":"alpha.Other","language":"go","name":"Other","version":1}]` {
		t.Fatal(got)
	}
	if got := inspect(`{"query":"components.list","filter":"MOTION.*"}`); !strings.Contains(got, "motion.Spinner") {
		t.Fatal(got)
	}
	if got := inspect(`{"query":"components.list","params":{"query":"unknown"}}`); got != "[]" {
		t.Fatal(got)
	}
	if got := inspect(`{"query":"stage.components","filter":"MOTION.*","limit":1}`); !strings.Contains(got, `"name":"motion.Spinner"`) || !strings.Contains(got, `"Mask":18446744073709551615`) {
		t.Fatal(got)
	}
	var c component_schema.Component
	raw := inspect(`{"query":"components.describe","params":{"id":"motion.Spinner"}}`)
	if err := json.Unmarshal([]byte(raw), &c); err != nil || c.ID != g.RegisterKey || len(c.Fields) != 4 ||
		string(c.Fields[2].Enum["Playing"]) != "1" || string(c.Fields[3].Default) != "18446744073709551615" {
		t.Fatalf("schema = %s, err = %v", raw, err)
	}
	run(t, h, `
		assert(kaiju.supports("components"))
		local c = kaiju.components
		local rows = c.list{query="pinn",limit=1}
		assert(#rows == 1 and rows[1].id == "motion.Spinner")
		local fields = c.describe{id=rows[1].id}.fields
		assert(fields[1].default == 0 and fields[1].min == -20 and fields[1].max == 30)
		assert(fields[1].tip == "Degrees per second")
		assert(fields[2].default == false and fields[2].hidden)
		assert(fields[4].default == "18446744073709551615")
		fields[3].enum.Playing = 8
		assert(c.describe{id=rows[1].id}.fields[3].enum.Playing == 1)
		local stage = kaiju.stage.components()
		assert(stage[#stage-1].name == "alpha.Other")
		local spec = stage[#stage]
		assert(spec.name == "motion.Spinner" and spec.schema.id == spec.name)
		assert(spec.fields.Mask == fields[4].default and spec.fields.Enabled == false)
		assert(spec.schema.fields[3].enum.Playing == 1)
	`)
	if before != o.Current {
		t.Fatal("inspection committed a stage edit")
	}
	run(t, h, `kaiju.history.preview("A"); assert(kaiju.supports("components") and #kaiju.components.list() == 2)`)
	for _, req := range []string{
		`{"query":"components.describe"}`, `{"query":"components.describe","id":"Spinner"}`,
		`{"query":"components.list","limit":0}`, `{"query":"components.list","params":{"limit":1.5}}`,
		`{"query":"components.list","params":{"query":true}}`, `{"query":"components.list","filter":"["}`,
		`{"query":"stage.components","params":{"query":true}}`, `{"query":"stage.components","filter":"["}`,
	} {
		if _, err := h(t.Context(), "inspect", json.RawMessage(req)); err == nil {
			t.Errorf("accepted %s", req)
		}
	}
}

func TestHeadlessGameSchema(t *testing.T) {
	root, offline := contentProject(t)
	engine, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "src", "motion"), 0755); err != nil {
		t.Fatal(err)
	}
	write := func(name, contents string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.work", fmt.Sprintf("go 1.27.0\nuse ./src\nuse %q\n", filepath.ToSlash(engine)))
	write("src/go.mod", "module game\ngo 1.27.0\n")
	const file = "src/motion/spinner.go"
	const src = `package motion
import "kaijuengine.com/engine"
type Spinner struct { Target engine.EntityId }
func (*Spinner) Init(*engine.Entity,*engine.Host){}
func init(){ panic("headless inspection ran project code") }`
	write(file, src)
	write("src/motion/actor.component.lua", `return {
		id = "turntable", name = "Rotating Display", version = 2,
		migrations = {{from=1,rename={rpm="speed"}}},
		fields = {speed={type="float",default=90}, enabled={type="bool",default=true}},
		update = function(self,dt) error("editor executed gameplay") end
	}`)
	h := Session("headless", offline, Permissions{}).Handler()
	run(t, h, `
		local specs = kaiju.stage.components{query="DISPLAY"}
		assert(#specs == 1 and specs[1].name == "turntable")
		assert(specs[1].schema.language == "lua" and specs[1].schema.version == 2)
		assert(specs[1].fields.speed == 90 and specs[1].fields.enabled == true)
		local spinner = kaiju.stage.components{query="MOTION.*"}[1]
		assert(spinner.name == "motion.Spinner" and spinner.fields.Target == "")
		local cameras = kaiju.stage.components{query="CameraEntityData"}
		assert(#cameras == 1 and cameras[1].name == "camera")
		assert(kaiju.stage.components{query=cameras[1].schema.id}[1].name == "camera")
		local api = kaiju.components
		local match = api.list{query="motion."}
		assert(#match == 2)
		local ids = {[match[1].id]=true,[match[2].id]=true}
		assert(ids["engine_entity_data_motion.MotionEntityData"] and ids["motion.Spinner"])
		match = api.list{query="motion.*"}
		assert(#match == 1 and match[1].id == "motion.Spinner")
		assert(api.describe{id=match[1].id}.fields[1].type == "entity")
		assert(#api.list{query="CameraEntityData"} == 1)
		local s = kaiju.stage.current()
		local target = s:create("entity", {name="Target"})
		local actor = s:create("cube", {components={
			["motion.Spinner"]={Target=target.id}, turntable={enabled=false}
		}})
		local data = actor:describe().components
		assert(data["motion.Spinner"].Target==target.id)
		assert(data.turntable.speed==90 and data.turntable.enabled==false)
		actor.components={turntable={speed=45},["motion.Spinner"]=false}
		data=actor:describe().components
		assert(data.turntable.speed==45 and data.turntable.enabled==false)
		assert(data["motion.Spinner"]==nil)
		actor:delete()
		target:delete()
	`)
	write(file, strings.ReplaceAll(src, "Spinner", "Mover"))
	run(t, h, `
		local movers = kaiju.stage.components{query="MOVER"}
		assert(#movers == 2 and movers[1].name == "Box3DMoverJoint" and movers[2].name == "motion.Mover")
		assert(#kaiju.stage.components{query="MOVER",limit=1} == 1)
		assert(#kaiju.stage.components{query="Spinner"} == 0)
		assert(kaiju.components.describe{id="motion.Mover"}.name == "Mover")
	`)
	write(file, "package motion\ntype Bad struct {")
	if _, err := h(t.Context(), "inspect", json.RawMessage(`{"query":"components.list"}`)); err == nil || !strings.Contains(err.Error(), "spinner.go") {
		t.Fatalf("expected source diagnostic, got %v", err)
	}
	if _, err := h(t.Context(), "inspect", json.RawMessage(`{"query":"stage.components","filter":"motion.Mover"}`)); err == nil || !strings.Contains(err.Error(), "spinner.go") {
		t.Fatalf("expected source diagnostic, got %v", err)
	}
	run(t, h, `
		assert(#kaiju.stage.components() > 0)
		assert(kaiju.stage.components{query="sound"}[1].fields.Volume == 1)
		assert(kaiju.stage.current():summary().count == 0)
	`)
}

func TestLiveScriptComponentEditing(t *testing.T) {
	type Controller struct {
		Speed int `field:"speed" default:"20"`
	}
	g := codegen.GeneratedTypeFromValue("player-controller", Controller{})
	g.Metadata = `{"version":2,"migrations":[{"from":1,"rename":{"rpm":"speed"}}]}`
	o, _ := testSession()
	o.Current.Bindings = project.ComponentBindings{g}
	h := Session("editor", o, Permissions{}).Handler()
	run(t, h, `
		local byID=kaiju.stage.components{query="PLAYER-*"}
		assert(#byID==1 and byID[1].name=="player-controller")
		local row=kaiju.stage.components{query="Controller"}[1]
		assert(row.name==byID[1].name and row.schema.name=="Controller")
		assert(row.fields.speed==20 and row.fields.Speed==nil)
		local e=kaiju.stage.current():create("cube",{name="Player"})
		e.components={[row.name]=row.fields}
		assert(e:describe().components["player-controller"].speed==20)
	`)
	b := &o.Current.Stage.Entities[0].DataBinding[0]
	if b.Version != 2 || b.RegistraionKey != "player-controller" {
		t.Fatal(b)
	}
	b.Version = 0
	b.Fields = Args{"rpm": 30, "unknown": "keep"}
	run(t, h, `kaiju.stage.current():get("Player").components={["player-controller"]={}}`)
	current := o.Current.Stage.Entities[0].DataBinding[0]
	if current.Version != 2 || current.Fields["speed"] != 30 || current.Fields["unknown"] != "keep" || len(current.Fields) != 2 {
		t.Fatal(current)
	}
	for _, bad := range []string{"Speed=3", "speed=2.5", "unknown=true"} {
		before := o.Current
		raw, _ := json.Marshal(Args{"script": `kaiju.stage.current():get("Player").components={["player-controller"]={` + bad + `}}`})
		if _, err := h(t.Context(), "execute", raw); err == nil || o.Current != before {
			t.Fatalf("invalid script edit %s: %v", bad, err)
		}
	}
	run(t, h, `kaiju.stage.current():get("Player").components={["player-controller"]=false}`)
	if got := o.Current.Stage.Entities[0].DataBinding; len(got) != 0 {
		t.Fatal(got)
	}
}
