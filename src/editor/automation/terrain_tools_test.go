package automation

import (
	"encoding/json"
	"slices"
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
			initial := mt.DefaultOperation(id)
			if fields["strength"] != nil && op.Strength != initial.Strength || fields["size"] != nil && op.Size != initial.Size {
				t.Fatalf("template disagrees with workspace %v", edit)
			}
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
	for _, id := range []string{"paint", "merge", "boolean", "remesh", "expand", "stitch", "texture", "splineRemesh", "pattern"} {
		v, err := terrainToolDiscovery(id)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(v.(Args)["modes"].([]string), mt.ToolChoices(id, "opMode")) {
			t.Errorf("mismatched modes for %q", id)
		}
	}
}
