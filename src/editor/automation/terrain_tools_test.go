package automation

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	mt "kaijuengine.com/editor/mesh_terrain"
)

func TestTerrainToolCatalog(t *testing.T) {
	value, err := terrainToolDiscovery("")
	if err != nil {
		t.Fatal(err)
	}
	catalog := value.([]Args)
	_, o := contentProject(t)
	handler := Session("headless", o, Permissions{}).Handler()
	if len(catalog) != len(mt.Tools())+2 {
		t.Fatalf("incomplete catalog %v", catalog)
	}
	for _, item := range catalog {
		id := item["id"].(string)
		t.Run(id, func(t *testing.T) {
			v, err := terrainToolDiscovery(id)
			if err != nil {
				t.Fatal(err)
			}
			spec := v.(Args)
			if item["method"] != spec["method"] || spec["usage"] == nil || spec["fields"] == nil {
				t.Fatal(spec)
			}
			if item["op"] != "tool" {
				return
			}
			fields := spec["fields"].(Args)
			if fields["label"] == nil || fields["hidden"] == nil {
				t.Fatalf("missing artist controls for %q", id)
			}
			for _, name := range spec["required"].([]string) {
				if name != "op" && name != "tool" && fields[name] == nil {
					t.Errorf("missing required field %q", name)
				}
			}
			for name, def := range fields {
				if def.(Args)["type"] == "" {
					t.Errorf("missing type for %q", name)
				}
			}
			// Simulate a remote consumer taking the suggested edit over JSON.
			raw, err := json.Marshal(spec["template"])
			if err != nil {
				t.Fatal(err)
			}
			var edit Args
			if err = json.Unmarshal(raw, &edit); err != nil {
				t.Fatal(err)
			}
			if edit["op"] != "tool" || edit["tool"] != id {
				t.Fatal(edit)
			}
			delete(edit, "op")
			op, err := terrainTool(nil, edit)
			if err != nil {
				t.Fatal(err)
			}
			checkTerrainTemplate(t, id, fields, op)
			// Run every advertised example against a fresh draft, including
			// templates with inline raster, mesh and stroke inputs.
			run(t, handler, `
local base=kaiju.terrain.create{name="Discovery",columns=16,rows=16,width=32,depth=32}
kaiju.terrain.patch{revision=base.revision,edits={{op="tool",tool="attribute",channel="Grass",value=0}}}
`+spec["example"].(string)+`
local result=kaiju.terrain.inspect()
assert(result.layers[result.active].operations[2].tool=="`+id+`")
`)
		})
	}
	if _, err := terrainToolDiscovery("notATerrainTool"); err == nil {
		t.Fatal("unknown tool accepted")
	}
}

// Exercise every advertised field, including nested brush controls and
// properties that only appear after switching mode or loading an asset.
func checkTerrainTemplate(t *testing.T, id string, fields Args, op mt.Operation) {
	t.Helper()
	initial := mt.DefaultOperation(id)
	defs := map[string]mt.ToolField{}
	for _, field := range mt.ToolFields() {
		defs[field.ID] = field
	}
	checkVisibility := func(control string, field Args) {
		t.Helper()
		visible, condition := mt.ToolControlVisibility(initial, control)
		if condition != "" && (field["visibleWhen"] != condition || field["visibleByDefault"] != visible) {
			t.Errorf("%s conditional control metadata missing or inconsistent: %v", control, field)
		}
	}
	for _, control := range append(mt.ToolControls(id), "opHidden") {
		switch control {
		case "source", "raster", "points", "outputs":
			spec, ok := fields[control].(Args)
			if !ok {
				t.Errorf("missing field %s", control)
			}
			checkVisibility(control, spec)
			continue
		}
		values, decoded, specs := reflect.ValueOf(initial), reflect.ValueOf(op), fields
		if strings.HasPrefix(control, "brush") {
			values, decoded = values.FieldByName("Brush"), decoded.FieldByName("Brush")
			specs = fields["brush"].(Args)["fields"].(Args)
		}
		key := strings.TrimLeft(control, "abcdefghijklmnopqrstuvwxyz")
		f, ok := values.Type().FieldByName(key)
		if !ok {
			t.Fatalf("missing model property %s", control)
		}
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		spec, ok := specs[name].(Args)
		if !ok || spec["type"] == "" || spec["help"] == "" {
			t.Fatalf("missing field metadata for %s: %v", control, spec)
		}
		checkVisibility(control, spec)
		want, got := values.FieldByIndex(f.Index), decoded.FieldByIndex(f.Index)
		if defs[control].Kind == "select" {
			choices := mt.ToolChoices(id, control)
			if len(choices) == 0 || !reflect.DeepEqual(choices, spec["choices"]) {
				t.Fatalf("%s options disagree with workspace: %v", control, spec["choices"])
			}
			if want.IsZero() {
				want = reflect.ValueOf(choices[0])
			}
		}
		if !reflect.DeepEqual(want.Interface(), got.Interface()) {
			t.Errorf("%s default mismatch: got %v, want %v", control, got, want)
		}
		if want.Kind() == reflect.Pointer && want.IsNil() {
			if _, present := spec["default"]; present {
				t.Errorf("%s should leave optional input unset", control)
			}
		} else if !reflect.DeepEqual(want.Interface(), spec["default"]) {
			t.Errorf("%s metadata default mismatch: got %v, want %v", control, spec["default"], want)
		}
	}
}

func TestTerrainToolDiscoveryMCP(t *testing.T) {
	for _, mode := range []string{"headless", "editor"} {
		t.Run(mode, func(t *testing.T) {
			_, o := contentProject(t)
			h := Session(mode, o, Permissions{}).Handler()
			if _, err := h(t.Context(), "inspect", json.RawMessage(`{"query":"terrain.tools","params":{"tool":"slopeErode"}}`)); err != nil {
				t.Fatal(err)
			}
			run(t, h, `
local t=kaiju.terrain
local s=t.tools{tool="heightSculpt"}
assert(s.method=="terrain.patch" and s.op=="tool")
assert(s.fields.brush.fields.profile.choices[1]=="smooth")
assert(t.tools{tool="paint"}.modes[7]=="lasso")
assert(t.tools{tool="heightmap"}.requireOneOf[3]=="raster")
assert(t.tools{tool="foliage"}.op=="foliage")
assert(t.tools{tool="inspect"}.method=="terrain.inspect")
local a=t.create{name="Discovery",width=8,depth=8,columns=4,rows=4}
local topology=t.inspect(t.tools{tool="inspect"}.template)
assert(topology.revision==a.revision and topology.detail.sections==1)
assert(topology.detail.edges==56 and topology.detail.boundaryEdges==16 and topology.detail.nonManifoldEdges==0)
assert(topology.detail.size[1]==8 and topology.detail.min[3]==-4 and topology.detail.max[1]==4)
assert(not pcall(t.inspect,{detail="topology",limit=2}))
local stroke=s.template
stroke.label="Lookout"
stroke.strength=3
stroke.radius=1
local b=t.patch{revision=a.revision,edits={{op="add",name="Cliffs"},stroke}}
local info=t.inspect()
local layer=info.layers[info.active]
assert(layer.name=="Cliffs" and layer.operations[1].label=="Lookout")
assert(t.sample{vertex=13}.position[2]==3)
assert(t.inspect{detail="topology"}.detail.size[2]==3)
local pack=t.tools{tool="attribute"}.template
pack.channel="rock"
pack.brush.action="height"
pack.value=1
pack.strength=2
t.patch{revision=b.revision,edits={pack}}
assert(t.sample{vertex=13}.weights.rock==1)
`)
		})
	}
}

func TestTerrainToolModes(t *testing.T) {
	for _, tool := range mt.Tools() {
		id := tool.ID
		v, err := terrainToolDiscovery(id)
		if err != nil {
			t.Fatal(err)
		}
		modes, _ := v.(Args)["modes"].([]string)
		if !slices.Equal(modes, mt.ToolChoices(id, "opMode")) {
			t.Errorf("mismatched modes for %q", id)
		}
	}
}
