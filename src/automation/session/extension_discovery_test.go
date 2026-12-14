package session

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestExtensionDiscovery(t *testing.T) {
	const id = "org.example.steps"
	var b fakeToolBatch
	r := &Toolbox{}
	s := Session{Mode: "editor", Tools: r, Begin: func(context.Context) Batch { return &b }}
	h := s.Handler()
	for _, extension := range []string{"org.other.steps", id} {
		p, err := PrepareExtension(t.Context(), extension, strings.Replace(extensionSource, "parameters={", "parameters={lit={type='bool',default=true},surface={type='material'},size={type='float',min=0},", 1))
		if err != nil {
			t.Fatal(err)
		}
		r.InstallExtension(p)
	}
	inspect := func(raw string) any {
		t.Helper()
		result, err := h(t.Context(), "inspect", json.RawMessage(raw))
		if err != nil {
			t.Fatal(err)
		}
		return result.Data.(Args)["result"]
	}
	if got := inspect(`{"query":"extensions.list"}`).([]ExtensionSummary); len(got) != 2 || got[0].ID != id {
		t.Fatalf("default list %v", got)
	}
	if got := inspect(`{"query":"extensions.list","limit":1,"filter":"OTHER"}`).([]ExtensionSummary); len(got) != 1 || got[0].ID != "org.other.steps" {
		t.Fatalf("filtered list %v", got)
	}
	const get = `{"query":"extensions.describe","params":{"id":"org.example.steps"}}`
	d := inspect(get).(*ExtensionCommand)
	if d.Name != id+".Build Steps" || d.Label != "Build Steps" || d.InputSchema["additionalProperties"] != false {
		t.Fatalf("command %v", d)
	}
	props := d.InputSchema["properties"].(Args)
	for key, want := range map[string]Args{
		"count":   {"type": "integer", "minimum": int64(1), "maximum": int64(5), "default": int64(3)},
		"lit":     {"type": "boolean", "default": true},
		"label":   {"type": "string", "default": "Stone"},
		"surface": {"type": "string", "default": "", "format": "kaiju-material"},
		"size":    {"type": "number", "minimum": int64(0), "default": int64(0)},
	} {
		if !reflect.DeepEqual(props[key], want) {
			t.Errorf("property %s = %+v", key, props[key])
		}
	}
	help := s.Help("tools." + id)
	if len(help) != 1 || !reflect.DeepEqual(help[0].Extension, d) || help[0].Usage != d.Example {
		t.Fatalf("help = %v", help)
	}
	props["count"].(Args)["default"] = 42
	data, _ := json.Marshal(Args{"script": `
local items=kaiju.extensions.list{limit=1}
assert(#items==1 and items[1].id=="org.example.steps")
local cmd=kaiju.extensions.describe{id=items[1].id}
assert(cmd.inputSchema.properties.count.default==3)
assert(kaiju.help.search("tools.org.example")[1].extension.name==cmd.name)
return cmd.name`})
	if v, err := h(t.Context(), "execute", data); err != nil || v.Data.(Args)["value"] != d.Name {
		t.Fatalf("discovery in Lua: %+v %v", v, err)
	}
	r.RemoveExtension(id)
	for _, raw := range []string{get, `{"query":"extensions.describe"}`, `{"query":"extensions.list","limit":-1}`, `{"query":"extensions.list","limit":1.5}`, `{"query":"extensions.list","filter":1}`} {
		if _, err := h(t.Context(), "inspect", json.RawMessage(raw)); err == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
	if len(s.Help("tools."+id)) != 0 || b.created != 0 {
		t.Fatal("discovery retained removed command or executed extension")
	}
	s.Mode = "game"
	s.Tools = nil
	if _, err := s.Handler()(t.Context(), "inspect", json.RawMessage(`{"query":"extensions.list"}`)); err == nil {
		t.Fatal("extension discovery exposed to game")
	}
}
