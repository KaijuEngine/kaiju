package stage_workspace

import (
	"strings"
	"testing"

	"kaijuengine.com/editor/codegen"
)

func TestComponentChoicesKeepBindingKeysSeparate(t *testing.T) {
	luaScript := func(id, path string) codegen.GeneratedType {
		return codegen.GeneratedType{
			RegisterKey: id, Name: "KaijuLuaInternalName", PkgPath: "main",
			Lua:      &codegen.LuaSource{Path: path},
			Metadata: `{"name":"Spinner","luaFields":[],"version":1}`,
		}
	}
	all := []codegen.GeneratedType{
		luaScript("spin-left", "src/left.component.lua"),
		{RegisterKey: "spin-go", Name: "Spinner", PkgPath: "game/motion"},
		{RegisterKey: "camera-alias", Name: "CameraEntityData", PkgPath: "kaijuengine.com/engine_entity_data/camera"},
		luaScript("spin-right", "src/right.component.lua"),
	}
	choices := componentChoices(nil, all)
	if len(choices) != 4 || choices[0] != (componentChoice{"camera-alias", "CameraEntityData"}) ||
		choices[1] != (componentChoice{"spin-go", "Spinner (Go)"}) {
		t.Fatalf("unexpected choices: %+v", choices)
	}
	for i, side := range []string{"left", "right"} {
		got := choices[i+2]
		if got.id != "spin-"+side || !strings.HasPrefix(got.label, "Spinner (Lua)") ||
			!strings.Contains(got.label, "src/"+side+".component.lua") {
			t.Fatalf("Lua components must be distinguishable by path: %+v", got)
		}
	}
	all[0].Metadata = `{"name":"Rotor","luaFields":[],"version":1}`
	if got := componentChoices(nil, all[:1])[0]; got != (componentChoice{"spin-left", "Rotor (Lua)"}) {
		t.Fatalf("renamed script should retain its binding key: %+v", got)
	}
}
