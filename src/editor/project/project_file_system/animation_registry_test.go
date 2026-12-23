package project_file_system

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/internal/gobuild"
)

// Exercise the archived SDK, generated registry and typed callbacks in a
// separate game module. Discovery cannot execute registration or gameplay.
func TestAnimationRegistrySDK(t *testing.T) {
	if testing.Short() {
		t.Skip("exports an SDK and runs a windowless game test")
	}
	p, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if err := EmbedSDK(p.Name(), "../../.."); err != nil {
		t.Fatal(err)
	}
	sdk := filepath.Join(p.Name(), KaijuSrcFolder)
	if err := p.createCodeProject(sdk); err != nil {
		t.Fatal(err)
	}
	work, err := p.Workspace(sdk)
	if err != nil {
		t.Fatal(err)
	}
	if err = p.WriteFile(ProjectWorkFile, work, 0644); err != nil {
		t.Fatal(err)
	}
	if err = p.Mkdir("src/fixture", 0755); err != nil {
		t.Fatal(err)
	}
	const fixture = `package fixture
import (
	k "kaijuengine.com/engine"
	m "kaijuengine.com/matrix"
)
type State uint8
const ( Off State = 0; On State = 2 )
//kaiju:component test-led
//kaiju:version 2
//kaiju:migrate {"from":1,"rename":{"brightness":"value"}}
type LED struct {
	Brightness m.Float "field:\"value\" animate:\"true\" clamp:\"0,1\""
	Tint m.Color "animate:\"true\""
	Offset m.Vec3 "animate:\"true\""
	Enabled bool "animate:\"true\""
	State State "animate:\"true\""
	Untouched int
}
//kaiju:cue flash
func (l *LED) Flash(ctx k.Context, power m.Float, direction m.Vec3, state State, enabled bool, label string) {
	if ctx.Host==nil || ctx.Entity==nil || label!="blue" { panic("bad context or label") }
	l.Brightness, l.Offset, l.State, l.Enabled=power,direction,state,enabled
	l.Untouched++
}
//kaiju:cue off
func (l *LED) TurnOff(k.Context) {l.Enabled=false}
`
	if err = p.WriteFile("src/fixture/component.go", []byte(fixture), 0644); err != nil {
		t.Fatal(err)
	}
	env := append(os.Environ(), "CGO_ENABLED=0", "GOFLAGS=", "GOWORK="+filepath.Join(p.Name(), ProjectWorkFile))
	const motionPackage = "kaijuengine.com/engine_entity_data/engine_entity_data_motion"
	g, err := codegen.Discover(p.Name(), []string{"./src/fixture", motionPackage}, nil, env)
	if err != nil || len(g) != 2 {
		t.Fatalf("discovery: %v, %v", g, err)
	}
	if err = p.WriteDataBindingRegistryInit(g); err != nil {
		t.Fatal(err)
	}
	if src, err := p.ReadFile(EntityDataBindingInit); err != nil || !strings.Contains(string(src), motionPackage) {
		t.Fatalf("Motion package missing from generated Stage registry: %v\n%s", err, src)
	}
	const test = `package main
import (
	"encoding/json"
	"reflect"
	"testing"
	"game/fixture"
	k "kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/component_schema/go_binding"
	player "kaijuengine.com/engine_entity_data/engine_entity_data_animation"
	motion "kaijuengine.com/engine_entity_data/engine_entity_data_motion"
	"kaijuengine.com/matrix"
)
func TestMotion(t *testing.T) {
	const source = ` + "`" + `{"version":1,"width":64,"height":64,"duration":1,"shapes":[]}` + "`" + `
	h:=k.NewHost("test",nil,assets.NewMockDB(map[string][]byte{"banner":[]byte(source)}))
	e:=h.NewEntity()
	var load k.ComponentLoad
	if !load.Bind(h,e,motion.MotionEntityData{Id:"banner",Mode:"inherit",Autoplay:true,Speed:2}) {t.Fatal("cannot bind Motion")}
	load.Finish(h)
	h.AdvanceSimulation(.25)
	if p:=motion.PlayerFor(e);p==nil || p.Time()!=.5 {t.Fatal("Motion playback",p)}
}
func TestPlayer(t *testing.T) {
	const source = ` + "`" + `{"name":"Pulse","duration":1,"tracks":[
		{"component":"test-led","property":"value","keys":[{"time":0,"value":0},{"time":1,"value":1}]}
	],"cues":[{"time":0.5,"component":"test-led","event":"flash","args":[1,[1,2,3],2,true,"blue"]}]}` + "`" + `
	h:=k.NewHost("test",nil,assets.NewMockDB(map[string][]byte{"pulse":[]byte(source)}))
	e:=h.NewEntity()
	var load k.ComponentLoad
	for _,v:=range []any{player.AnimationPlayer{Autoplay:true,Speed:1,Mode:"once"},player.AnimationClip{Name:"Pulse",Clip:"pulse"},fixture.LED{}} {
		if !load.Bind(h,e,v){t.Fatalf("cannot bind %T",v)}
	}
	load.Finish(h)
	l:=k.MustGetComponent[fixture.LED](e)
	h.AdvanceSimulation(0.75)
	if l.Untouched!=1 || l.State!=2 || l.Brightness!=0.75 {t.Fatalf("player: %+v",*l)}
	if err:=player.PlayerFor(e).SetProgress(.25);err!=nil || l.Untouched!=1 || l.Brightness!=.25 {t.Fatal("scrub",*l,err)}
}
func TestBindings(t *testing.T) {
	if err:=k.EntityDataRegistrationErrors();err!=nil{t.Fatal(err)}
	schema,err:=go_binding.RegisteredSchema("test-led",reflect.TypeFor[fixture.LED]())
	if err!=nil || schema.Version!=2 || len(schema.Cues)!=2 || !schema.Fields[0].Animate {t.Fatalf("schema %+v: %v",schema,err)}
	h:=k.NewHost("test",nil,nil)
	e:=h.NewEntity()
	ctx:=k.Context{Host:h,Entity:e}
	l:=k.AddComponent[fixture.LED](e)
	bind:=func(key,axis string) k.AnimationProperty{
		prop,err:=k.BindAnimationProperty(e,"test-led",key,axis)
		if err!=nil{t.Fatal(err)}
		return prop
	}
	if _,err:=k.BindAnimationProperty(e,"test-led","Untouched","");err==nil{t.Fatal("unmarked property")}
	v:=bind("value","")
	if !v.Write(0.25) || v.Write(1.1) || l.Brightness!=0.25 {t.Fatal("bounds or value")}
	bind("Tint","g").Write(0.5)
	bind("Offset","z").Write(7)
	bind("Enabled","").Write(1)
	state:=bind("State","")
	if !state.Write(2) || state.Write(1) || l.State!=2 || !l.Enabled || l.Tint[1]!=0.5 || l.Offset!=(matrix.Vec3{0,0,7}) {t.Fatalf("property values: %+v",*l)}
	fn,err:=k.BindAnimationCue(ctx,"test-led","off",nil)
	if err!=nil || !fn() || l.Enabled {t.Fatal("no-arg cue",err)}
	args:=[]json.RawMessage{[]byte("0.75"),[]byte("[1,2,3]"),[]byte("2"),[]byte("true"),[]byte("\"blue\"")}
	fire,err:=k.BindAnimationCue(ctx,"test-led","flash",args)
	if err!=nil || l.Untouched!=0 || !fire() || l.Untouched!=1 || l.Offset[0]!=1 || l.Brightness!=0.75 || !l.Enabled {t.Fatal("cue",err,*l)}
	args[2]=[]byte("1")
	if _,err:=k.BindAnimationCue(ctx,"test-led","flash",args);err==nil{t.Fatal("invalid enum")}
	if a:=testing.AllocsPerRun(100,func(){v.Write(0.25);v.Read();fire()});a!=0{t.Fatalf("allocations per tick: %g",a)}
	k.AddComponent[fixture.LED](e)
	if _,err:=k.BindAnimationProperty(e,"test-led","value","");err==nil{t.Fatal("ambiguous component")}
	k.RemoveComponent(e,l)
	h.AdvanceSimulation(1.0/60)
	k.AddComponent[fixture.LED](e)
	if _,ok:=v.Read();ok || v.Write(0.5) || fire(){t.Fatal("binding followed a reused slot")}
}
`
	if err = p.WriteFile("src/animation_test.go", []byte(test), 0644); err != nil {
		t.Fatal(err)
	}
	tags := strings.Join(gobuild.WithPrecision(nil), ",")
	cmd := exec.CommandContext(t.Context(), "go", "test", "-tags="+tags, ".")
	cmd.Dir = filepath.Join(p.Name(), ProjectCodeFolder)
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err != nil {
		src, _ := p.ReadFile(EntityDataBindingInit)
		t.Fatalf("generated registry: %v\n%s\n%s", err, out, src)
	}
}
