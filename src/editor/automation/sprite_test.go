package automation

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSpriteAuthoringSession(t *testing.T) {
	root, o := contentProject(t)
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 8, 4))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Lights.png"), buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `kaiju.assets.import{source="Lights.png"}`)
	const create = `kaiju.sprite.save{texture="Content/Lights.png",path="Content/Lights.sprite",slice={mode="grid",cell={4,4}}}`
	reject := func(script, want string) {
		t.Helper()
		raw, _ := json.Marshal(Args{"script": script})
		if _, err := h(t.Context(), "execute", raw); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("expected %s, got %v", want, err)
		}
	}
	raw, _ := json.Marshal(Args{"script": create})
	if _, err := Session("headless", o, Permissions{}).Handler()(t.Context(), "execute", raw); err == nil {
		t.Fatal("saved without permission")
	}
	run(t, h, create)
	const open = `local sp=kaiju.sprite
 local asset=sp.open{id="Content/Lights.sprite"}
 local d=asset.document
 `
	reject(open+`sp.save{id=asset.id,revision="stale",pixelsPerUnit=16}`, "revision")
	reject(open+`sp.save{id=asset.id,revision=asset.revision,slice={mode="single"}}`, "confirmRemoved")
	reject(open+`sp.save{id=asset.id,revision=asset.revision,pixelsPerUnit=16}
 error("abort")`, "abort")
	run(t, h, open+`assert(d.pixelsPerUnit==100 and #d.regions==2)
 local p=sp.preview{id=asset.id,slice={mode="single"}}
 assert(#p.preview.removed==2)
 d.regions[2].pivot={1,2}
 sp.save{id=asset.id,revision=asset.revision,regions=d.regions,pixelsPerUnit=16,prefix="Lantern",start=1}`)
	run(t, h, open+`assert(d.pixelsPerUnit==16 and d.regions[2].pivot[1]==1 and d.regions[2].name=="Lantern2")`)
	run(t, h, open+`sp.save{id=asset.id,revision=asset.revision,clips={{id="glow",name="Glow",fps=8,loop=true,
 frames={{region=d.regions[1].id,hold=2},{region=d.regions[2].id,duration=80,event="bright",attachments={{name="center",position={2,2}}}}}}}}`)
	run(t, h, open+`local pose=sp.sample{id=asset.id,clip=d.clips[1].id,time=.25}
 assert(pose.frame==2 and pose.region==d.regions[2].id and pose.event=="bright" and pose.attachments[1].name=="center")
 assert(sp.sample{id=asset.id,clip="glow",time=.33}.frame==1)`)
	reject(open+`sp.sample{id=asset.id,clip="unknown"}`, "unknown sprite clip")
	reject(open+`sp.save{id=asset.id,revision=asset.revision,clips={}}`, "confirmRemoved")
	run(t, h, open+`sp.save{id=asset.id,revision=asset.revision,tiles={{id="lamp",name="Lamp",region=d.regions[1].id,clip="glow",terrain="lights",neighbors={N="same",SW="water"},weight=3}}}`)
	run(t, h, open+`assert(d.tiles[1].clip=="glow" and d.tiles[1].neighbors.N=="same" and d.tiles[1].weight==3)
 local q={id=asset.id,terrain="lights",neighbors={N="same",SW="water"},seed=11,x=-4,y=2}
 local m=sp.terrain(q)
 assert(m.matched and m.tile=="lamp" and m.candidates[1]=="lamp")
 q.neighbors.N="empty"
 m=sp.terrain(q)
 assert(not m.matched and string.find(m.message,"lights"))`)
	reject(open+`sp.terrain{id=asset.id,terrain="lights",neighbors={bad="water"}}`, "direction")
	reject(open+`sp.save{id=asset.id,revision=asset.revision,clips={},confirmRemoved=true}`, "missing clip")
	run(t, h, open+`sp.save{id=asset.id,revision=asset.revision,tiles={},confirmRemoved=true}`)
	run(t, h, open+`sp.save{id=asset.id,revision=asset.revision,clips={},confirmRemoved=true}`)
	run(t, h, open+`assert(d.clips==nil or #d.clips==0)`)
	const saveTile = `local tile={id="stone",region=d.regions[1].id,name="Stone",pivot={2,2},offset={1,-1},
 allowRotate=true,allowFlipX=true,collision="solid",metadata={sound="tap"}}
 `
	reject(open+saveTile+`sp.save{id=asset.id,revision=asset.revision,tiles={tile,tile}}`, "duplicate tile ID")
	reject(open+saveTile+`tile.region="gone" sp.save{id=asset.id,revision=asset.revision,tiles={tile}}`, "missing region")
	run(t, h, open+saveTile+`sp.save{id=asset.id,revision=asset.revision,tiles={tile}}`)
	run(t, h, open+`local tile=d.tiles[1]
 assert(tile.id=="stone" and tile.allowRotate and tile.metadata.sound=="tap" and tile.collision=="solid")
 local changes=sp.preview{id=asset.id,slice={mode="single"}}.preview.tileChanges
 assert(#changes==1 and changes[1].id==tile.id and changes[1].removed)`)
	reject(open+`sp.save{id=asset.id,revision=asset.revision,slice={mode="single"},confirmRemoved=true}`, "missing region")
	reject(open+`sp.save{id=asset.id,revision=asset.revision,tiles={}}`, "confirmRemoved")
	run(t, h, open+`sp.save{id=asset.id,revision=asset.revision,tiles={},confirmRemoved=true}`)
	run(t, h, open+`assert(d.tiles==nil or #d.tiles==0)`)
}
