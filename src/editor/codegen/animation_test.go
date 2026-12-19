package codegen

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// Stable event and field names must survive caching, method renames and the
// presence of independent Stage migration metadata.
func TestDiscoverAnimation(t *testing.T) {
	dir := testModule(t, map[string]string{"game/fixture.go": `package game
import "kaijuengine.com/engine"
type Mode uint8
const (Slow Mode=1; Fast Mode=5)
//kaiju:component lever
//kaiju:version 2
//kaiju:migrate {"from":1,"rename":{"amount":"travel"}}
type Lever struct {
	Position float32 "field:\"travel\" animate:\"true\" clamp:\"-1,1\""
	Mode Mode "animate:\"true\""
	Label string
}
//kaiju:cue pulled
func (l *Lever) Renamed(ctx engine.Context, speed Mode, flag bool) {}
func (l *Lever) Unmarked(engine.Context) {}
`})
	g, err := Discover(dir, []string{"./game"}, nil, nil)
	if err != nil || len(g) != 1 {
		t.Fatal(g, err)
	}
	raw, err := MarshalDiscovery(g)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := UnmarshalDiscovery(raw)
	if err != nil || len(loaded) != 1 || !reflect.DeepEqual(g[0].Cues, loaded[0].Cues) {
		t.Fatal(loaded, err)
	}
	got, err := loaded[0].ComponentSchema()
	if err != nil || got.Version != 2 || len(got.Cues) != 1 || got.Cues[0].Name != "pulled" || g[0].Cues[0].Method != "Renamed" {
		t.Fatalf("%+v, %v", got, err)
	}
	f, err := got.AnimationField("travel", "")
	if err != nil || f.ValidateAnimationValue(-1) != nil || f.ValidateAnimationValue(1.01) == nil || f.Bits != 32 {
		t.Fatal(f, err)
	}
	if _, err := got.AnimationField("Label", ""); err == nil {
		t.Fatal("unmarked field")
	}
	mode, err := got.AnimationField("Mode", "")
	if err != nil || !mode.Stepped() || mode.ValidateAnimationValue(2) == nil || mode.ValidateAnimationValue(5) != nil {
		t.Fatal(mode, err)
	}
	if err := got.ValidateCue("pulled", []json.RawMessage{[]byte("5"), []byte("false")}); err != nil {
		t.Fatal(err)
	}
	if err := got.ValidateCue("pulled", []json.RawMessage{[]byte("3"), []byte("false")}); err == nil {
		t.Fatal("invalid enum")
	}
}

func TestAnimationDiagnostics(t *testing.T) {
	dir := testModule(t, map[string]string{"game/fixture.go": `package game
import "kaijuengine.com/engine"
//kaiju:component
type Wrong struct { A string "animate:\"true\"" }
type Plain struct { Count int "animate:\"true\"" }
//kaiju:component
type Broken struct{}
//kaiju:cue repeat
func (*Broken) Repeated(engine.Context) {}
//kaiju:cue repeat
func (*Broken) Also(engine.Context) {}
//kaiju:cue wrong
func (*Broken) Bad(engine.Context) bool {return false}
//kaiju:cue private
func (*Broken) private(engine.Context){}
//kaiju:cue variadic
func (*Broken) Variadic(engine.Context,...int){}
//kaiju:cue pointer
func (*Broken) Pointer(engine.Context,*int){}
//kaiju:cue
func (*Broken) Missing(engine.Context){}
//kaiju:cue wrong
func (*Plain) Unregistered(engine.Context){}
`})
	_, err := Discover(dir, []string{"./game"}, nil, nil)
	if err == nil {
		t.Fatal("missing diagnostics")
	}
	for _, want := range []string{"cannot animate string", "exported //kaiju:component field", "duplicate cue", "exported method", "unsupported parameter", "stableName", "//kaiju:component receiver"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing %q in %v", want, err)
		}
	}
}
