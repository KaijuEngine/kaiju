package automation

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"kaijuengine.com/editor/authoring"
)

func TestTerrainListInspect(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	inspect := func(request string) []string {
		t.Helper()
		r, err := h(t.Context(), "inspect", json.RawMessage(request))
		if err != nil {
			t.Fatal(err)
		}
		return r.Data.(Args)["result"].([]string)
	}
	const query = `{"query":"terrain.list"}`
	if files := inspect(query); len(files) != 0 {
		t.Fatalf("empty project listed %v", files)
	}
	root := o.Current.Files.Root
	if err := root.MkdirAll("database/terrain", 0755); err != nil {
		t.Fatal(err)
	}
	var expected []string
	for i := range 101 {
		name := fmt.Sprintf("database/terrain/Ridge%03d.terrain.json", i)
		if err := root.WriteFile(name, []byte("{}"), 0644); err != nil {
			t.Fatal(err)
		}
		expected = append(expected, name)
	}
	if files := inspect(query); !slices.Equal(files, expected[:100]) {
		t.Fatalf("default inspect page: %v", files)
	}
	if files := inspect(`{"query":"terrain.list","filter":"RIDGE09","params":{"offset":2,"limit":3}}`); !slices.Equal(files, expected[92:95]) {
		t.Fatalf("filtered page: %v", files)
	}
	run(t, h, `
		local t=kaiju.terrain
		assert(#t.list()==101 and #t.list{query="ridge",offset=100}==1)
		assert(t.list{offset=1,limit=1}[1]=="database/terrain/Ridge001.terrain.json")
		assert(not pcall(t.list,{offset=-1}))
		assert(not pcall(t.list,{limit=0}))
	`)
}

// A saved revision should remain usable by a new MCP request, even if
// another layer follows the selected one in the stack.
func TestTerrainSavedRevision(t *testing.T) {
	root, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	saved := run(t, h, `
		local t = kaiju.terrain
		local d = t.create{name="Ridge", columns=4, rows=4}
		d = t.patch{revision=d.revision, edits={{op="add",name="Trees"}, {op="select",index=2}}}
		t.save{revision=d.revision}
	`).Data.(Args)["action"].(Args)
	d, err := authoring.Open(root, "")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	h = Session("headless", &Offline{Current: d}, Permissions{}).Handler()
	request, err := json.Marshal(Args{"params": saved, "script": `
		local t = kaiju.terrain
		local saved = kaiju.params()
		local d = t.open{path=saved.path}
		assert(d.active==2 and d.revision==saved.revision)
		t.patch{revision=saved.revision, edits={{op="tool",tool="heightSculpt",radius=3,strength=1}}}
		local layers=t.inspect().layers
		assert(layers[2].operations[1].tool=="heightSculpt" and #layers[3].operations==0)
	`})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h(t.Context(), "execute", request); err != nil {
		t.Fatal(err)
	}
}
