package project_file_system

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/internal/gobuild"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/stages"
)

// Encode the editor's reflected layouts and decode them in a separate
// executable using the actual generated Lua wrapper and named Go types.
func TestNestedRegistrySDK(t *testing.T) {
	if testing.Short() {
		t.Skip("exports SDK and plays a packed Stage")
	}
	p, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(EmbedSDK(p.Name(), "../../.."))
	sdk := filepath.Join(p.Name(), KaijuSrcFolder)
	must(p.createCodeProject(sdk))
	work, err := p.Workspace(sdk)
	must(err)
	must(p.WriteFile(ProjectWorkFile, work, 0644))
	must(p.WriteFile("src/settings.component.lua", []byte(`
 return {
  id="settings",
  fields={
   groups={type="list",element={type="struct",fields={
    amount={type="float",default=3},
    steps={type="array",length=2,element={type="list",element={type="int"}}},
    icon={type="content",contentType="Texture"},
    link={type="entity"}
   }}}
  },
  start=function(self)
   local g=self.groups[1]
   assert(g.icon=="art" and g.link=="next" and #g.steps[1]==0)
   self.entity:setPosition(g.amount,g.steps[2][1],#self.groups)
  end
 }
 `), 0644))
	must(p.WriteFile("src/nested.go", []byte(`package main
 import "kaijuengine.com/engine"
 type Mode int
 const ( Off Mode=iota; On )
 type Step struct{ Mode Mode; Values []int }
 //kaiju:component track
 type Track struct { Steps []Step }
 func (v *Track) Start(ctx engine.Context){
 if v.Steps[0].Mode!=On || v.Steps[0].Values[0]!=42{panic("wrong nested data")}
 ctx.Entity.SetName("played")
 }
 `), 0644))
	env := append(os.Environ(), "CGO_ENABLED=0", "GOFLAGS=", "GOWORK="+filepath.Join(p.Name(), ProjectWorkFile))
	gs, err := codegen.Discover(p.Name(), []string{"./src/..."}, nil, env)
	must(err)
	raw, err := codegen.MarshalDiscovery(gs)
	must(err)
	gs, err = codegen.UnmarshalDiscovery(raw)
	must(err)
	must(p.WriteDataBindingRegistryInit(gs))
	d := stages.EntityDescription{Id: "owner"}
	for _, g := range gs {
		var fields string
		switch g.RegisterKey {
		case "settings":
			fields = `{"groups":[{"steps":[[],[7]],"icon":"art","link":"next"}]}`
		case "track":
			fields = `{"Steps":[{"Mode":1,"Values":[42]}]}`
			c, err := g.ComponentSchema()
			must(err)
			if string(c.Fields[0].Element.Fields[0].Enum["On"]) != "1" {
				t.Fatal("nested enum missing")
			}
		default:
			continue
		}
		var saved map[string]any
		must(json.Unmarshal([]byte(fields), &saved))
		var entry entity_data_binding.EntityDataEntry
		must(entry.LoadSaved(g, 0, saved, false))
		defer pod.UnregisterGenerated(g.Pkg, g.Name)
		d.RawDataBinding = append(d.RawDataBinding, entry.BoundData)
	}
	if len(d.RawDataBinding) != 2 {
		t.Fatal("missing nested components")
	}
	var buf bytes.Buffer
	must(pod.NewEncoder(&buf).Encode(stages.Stage{Entities: []stages.EntityDescription{d}}))
	must(p.WriteFile("src/nested.bin", buf.Bytes(), 0644))
	must(p.WriteFile("src/play_check.go", []byte(`package main
 import (
 "os"
 "fmt"
 "kaijuengine.com/engine"
 "kaijuengine.com/engine/stages"
 "kaijuengine.com/matrix"
 )
 func main(){
 raw,err:=os.ReadFile("nested.bin")
 if err!=nil{panic(err)}
 s,err:=stages.ArchiveDeserializer(raw)
 if err!=nil{panic(err)}
 h:=engine.NewHost("play",nil,nil)
 result:=s.Load(h)
 h.AdvanceSimulation(.01)
 e:=result.Entities[0]
 if e.Name()!="played" || e.Transform.Position()!=(matrix.Vec3{3,7,1}){panic(fmt.Sprint(e.Name(),e.Transform.Position()))}
 }
 `), 0644))
	cmd := exec.CommandContext(t.Context(), "go", "run", "-tags="+strings.Join(gobuild.WithPrecision(nil), ","), "play_check.go", "nested.go", filepath.Base(EntityDataBindingInit))
	cmd.Dir = filepath.Join(p.Name(), ProjectCodeFolder)
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
