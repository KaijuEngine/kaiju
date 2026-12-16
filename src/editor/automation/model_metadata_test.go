package automation

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/editor/authoring"
)

// Linked geometry, tagged and untagged empties and a box fit.
func metadataModel(t *testing.T, glb bool, offset int) []byte {
	t.Helper()
	var data []byte
	var err error
	for _, v := range []any{[]float32{0, 0, 0, 2, 0, 0, 0, 1, 4}, []float32{0, 1, 0, 0, 1, 0, 0, 1, 0}, []uint16{0, 1, 2, 0}} {
		data, err = binary.Append(data, binary.LittleEndian, v)
		if err != nil {
			t.Fatal(err)
		}
	}
	uri := ""
	if !glb {
		uri = fmt.Sprintf(`,"uri":"data:application/octet-stream;base64,%s"`, base64.StdEncoding.EncodeToString(data))
	}
	doc := fmt.Sprintf(`{"asset":{"version":"2.0"},"scene":0,"scenes":[{"nodes":[0,3,4]}],
 "nodes":[{"name":"Chair A","mesh":0,"translation":[2,0,0],"children":[1,2],
 "extras":{"kaiju.role":"Seats","kaiju.many":true,"author":"ignored"}},
 {"name":"Marker","translation":[%d,0,0],"extras":{"kaiju.role":"Anchor"}},
 {"name":"Unused","extras":{"custom":"ignored"}},
 {"name":"Chair B","mesh":0,"extras":{"kaiju.role":"Seats","kaiju.many":true}},
 {"name":"Table","mesh":0,"extras":{"kaiju.collision.autoBounds":true}}],
 "meshes":[{"name":"Part","primitives":[{"attributes":{"POSITION":0,"NORMAL":1},"indices":2}]}],
 "accessors":[{"bufferView":0,"componentType":5126,"type":"VEC3","count":3,"min":[0,0,0],"max":[2,1,4]},
 {"bufferView":1,"componentType":5126,"type":"VEC3","count":3},
 {"bufferView":2,"componentType":5123,"type":"SCALAR","count":3}],
 "bufferViews":[{"buffer":0,"byteOffset":0,"byteLength":36},{"buffer":0,"byteOffset":36,"byteLength":36},{"buffer":0,"byteOffset":72,"byteLength":6}],
 "buffers":[{"byteLength":80%s}]}`, offset, uri)
	if !glb {
		return []byte(doc)
	}
	for len(doc)%4 != 0 {
		doc += " "
	}
	raw, _ := binary.Append(nil, binary.LittleEndian, []uint32{0x46546c67, 2, uint32(len(doc) + len(data) + 28), uint32(len(doc)), 0x4e4f534a})
	raw = append(raw, doc...)
	raw, _ = binary.Append(raw, binary.LittleEndian, []uint32{uint32(len(data)), 0x004e4942})
	return append(raw, data...)
}

func TestBlenderMetadataPlacement(t *testing.T) {
	for mode, ext := range map[string]string{"headless": "gltf", "editor": "glb"} {
		t.Run(mode, func(t *testing.T) {
			root, o := contentProject(t)
			if err := os.Mkdir(filepath.Join(root, "Imports"), 0755); err != nil {
				t.Fatal(err)
			}
			write := func(offset int) {
				if err := os.WriteFile(filepath.Join(root, "Imports", "Bank."+ext), metadataModel(t, ext == "glb", offset), 0600); err != nil {
					t.Fatal(err)
				}
			}
			write(3)
			h := Session(mode, o, Permissions{Save: true}).Handler()
			importArgs := fmt.Sprintf(`{source="Imports/Bank.%s",metadata=true}`, ext)
			run(t, h, `local p=kaiju.assets.plan_import(`+importArgs+`)
    local g=p.metadata
    assert(g.components.rigidbody==1)
    assert(g.roles.Seats==2 and g.roles.Anchor==1 and g.references==3)
    assert(kaiju.stage.current():summary().count==0)
    local a=`+importArgs+` a.revision=p.revision kaiju.assets.import(a)`)
			model := fmt.Sprintf("%q", "Content/Bank."+ext)
			// Original placement remains a mesh-only hierarchy with no tagged empties.
			run(t, h, `local m=kaiju.assets.place_model{id=`+model+`}
    local s=kaiju.stage.current()
    assert(s:summary().count==4 and not s:get("Table"):describe().components.rigidbody)
    s:get(m.id):delete()`)
			const check = `
    local s=kaiju.stage.current()
    assert(s:summary().count==8)
    local first=s:get("Chair A"):describe()
    local second=s:get("Chair B"):describe()
    local marker=s:get("Marker"):describe()
    assert(first.mesh==second.mesh and not first.components.rigidbody)
    assert(marker.parent==first.id and marker.worldPosition[1]==6)
    local body=s:get("Table"):describe().components.rigidbody
    assert(body.Extent[2]==.5 and body.BoxOffset[1]==1)
    local refs=kaiju.stage.references{}
    assert(refs.valid and refs.roles.Seats[1]==first.id and refs.roles.Seats[2]==second.id and refs.roles.Anchor[1]==marker.id)
   `
			run(t, h, `local m=kaiju.assets.place_model{id=`+model+`,linked=true,metadata=true,position=vec3(1,0,0)}
    assert(#m.instances==3 and m.metadata.references==3)
    `+check+`
    s:get("Table").components={rigidbody={Extent={1,0.5,7}}}
    s:save("Bank")`)
			raw, _ := json.Marshal(Args{"script": `kaiju.assets.place_model{id=` + model + `,metadata=true}`})
			if _, err := h(t.Context(), "execute", raw); err == nil || !strings.Contains(err.Error(), "duplicate role") {
				t.Fatalf("duplicate role: %v", err)
			}
			write(5)
			run(t, h, `local a=`+importArgs+` a.id=`+model+`
    local p=kaiju.assets.plan_reimport(a)
    assert(p.sourceChanged and p.metadata.references==3)
    a.revision=p.revision kaiju.assets.reimport(a)`)
			d, err := authoring.Open(root, "Bank")
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			run(t, Session(mode, &Offline{Current: d}, Permissions{}).Handler(), check+`assert(body.Extent[3]==7)`)
		})
	}
}
