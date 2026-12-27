package automation

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"kaijuengine.com/automation/scripting"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/rendering/lighting"
)

func TestExtensionAPI(t *testing.T) {
	files, err := ExtensionAPI()
	if err != nil {
		t.Fatal(err)
	}
	other, err := ExtensionAPI()
	if err != nil || !reflect.DeepEqual(files, other) {
		t.Fatalf("unstable API output: %v", err)
	}
	var api extensionSchema
	if err := json.Unmarshal(files["kaiju-api.json"], &api); err != nil || api.APIVersion != 1 {
		t.Fatalf("generated schema: %v", err)
	}
	lua := string(files["kaiju.d.lua"])
	md := string(files["kaiju-api.md"])
	if _, _, err := scripting.Run(t.Context(), lua, "", nil); err != nil {
		t.Fatalf("invalid LuaLS declaration file: %v", err)
	}
	found := map[string]luaFunction{}
	names := map[string]bool{}
	for _, f := range api.Functions {
		if !strings.Contains(lua, "function "+f.Name+"(") || !strings.Contains(md, "`"+f.Name+"(") || names[f.Name] {
			t.Errorf("missing or duplicate reference: %s", f.Name)
		}
		names[f.Name] = true
		if f.Operation != "" {
			found[f.Operation] = f
		}
	}
	for _, op := range Session("editor", nil, Permissions{}).ExtensionOperations() {
		v, ok := found[op.Name]
		if !ok || v.Effect != op.Effect {
			t.Errorf("missing signature for %s", op.Name)
		}
	}
	if !names["kaiju.editor.tool"] || !names["KaijuStage:create"] || !found["selection"].EditorOnly || found["stage.create"].EditorOnly || found["stage.create"].Effect != session.Edit {
		t.Fatal("missing method or incorrect availability")
	}
	for _, name := range []string{"kaiju.editor.run_tool", "kaiju.stage.save", "KaijuStage:save", "kaiju.ui.save", "kaiju.ui.preview", "kaiju.assets.import", "actions.run", "kaiju.params", "kaiju.history.accept", "kaiju.history.undo"} {
		if names[name] {
			t.Errorf("restricted method %s offered in extension API", name)
		}
	}
	if !strings.Contains(lua, "---@field parameters? table<string, KaijuParameter>") {
		t.Fatal("tool field declarations missing")
	}
	for _, field := range []string{"resolutions? KaijuUIResolution[]", "baseline table<string, number>", "states KaijuResponseState[]"} {
		if !strings.Contains(lua, "---@field "+field) {
			t.Errorf("missing visual test declaration %s", field)
		}
	}
	if !strings.Contains(lua, "---@field rayTracing? KaijuRayTracing") {
		t.Fatal("missing ray tracing configuration")
	}
	if !strings.Contains(lua, "---@field quality? 'off'|'low'|'medium'|'high'|'advanced'") {
		t.Fatal("missing ray tracing quality options")
	}
	if !strings.Contains(lua, "---@field giQuality? 'low'|'medium'|'high'|'ultra'|'custom'") {
		t.Fatal("missing global illumination quality options")
	}
	for _, field := range []string{"maxAnisotropy? 0|1|2|4|8|16", "giTargetFPS? integer"} {
		if strings.Count(lua, "---@field "+field) != 2 {
			t.Errorf("missing lighting or comparison field %s", field)
		}
	}
	for _, field := range []string{"backend? 'auto'|'query'|'pipeline'", "debug? 'off'|'shadows'|'ao'|'reflections'|'gi'|'raw'|'filtered'|'coverage'", "poses? KaijuRenderPose[]", "budgets? table<string, number>", "maxRMSE? number"} {
		if !strings.Contains(lua, "---@field "+field) {
			t.Errorf("missing render declaration %s", field)
		}
	}
	rays := reflect.TypeFor[lighting.RayTracing]()
	declared := map[string]bool{}
	for _, field := range api.Classes["KaijuRayTracing"] {
		declared[field.Name] = field.Optional
	}
	for i := range rays.NumField() {
		if key, _, _ := strings.Cut(rays.Field(i).Tag.Get("json"), ","); !declared[key] {
			t.Errorf("missing optional ray tracing setting %q", key)
		}
	}
}
