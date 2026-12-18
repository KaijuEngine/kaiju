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
	reject(open+`sp.rig{id=asset.id}`, "no rig")
	const grid = `local r={bones={{id="a",pivot={0,0},["end"]={1,0}},{id="b",pivot={3,0},["end"]={4,0}}}}
 local edit={id="grid",columns=2,rows=1,region=d.regions[1].id,autoWeight=true,normalize=true,paint={{vertex=0,bone="b",weight=.25}}}
 local result=sp.rig{id=asset.id,rig=r,mesh=edit}
 assert(#result.meshes.grid==6 and result.rig.meshes[1].weights[1][2].weight==.25)
 `
	run(t, h, open+grid+`sp.save{id=asset.id,revision=asset.revision,rig=result.rig}`)
	reject(open+grid+`sp.rig{id=asset.id,mesh=edit}`, "already exists")
	run(t, h, open+`assert(d.rig.meshes[1].weights[1][2].bone=="b")
 sp.save{id=asset.id,revision=asset.revision,clearRig=true,confirmRemoved=true}`)
	run(t, h, open+grid+`edit.autoWeight=false
 edit.paint={{vertex=2,bone="a",weight=1}}
 local sparse=sp.rig{id=asset.id,rig=r,mesh=edit}
 sp.save{id=asset.id,revision=asset.revision,rig=sparse.rig}`)
	run(t, h, open+`assert(d.rig.meshes[1].weights[3][1].bone=="a")
 sp.save{id=asset.id,revision=asset.revision,rig=d.rig}`)
	run(t, h, open+`sp.save{id=asset.id,revision=asset.revision,clearRig=true,confirmRemoved=true}`)
	const rig = `local r={meshes={{id="face",region=d.regions[1].id,vertices={{0,0},{4,0},{0,4}},triangles={0,1,2}}},
 poses={{id="smile",vertices={{mesh="face",vertex=1,offset={0,1}}}}},
 parameters={{id="joy",pose="smile"}}}
 `
	run(t, h, open+rig+`local result=sp.rig{id=asset.id,rig=r,options={parameters={joy=.5}}}
 assert(result.meshes.face[2][2]==.5 and not sp.open{id=asset.id}.document.rig)`)
	run(t, h, open+rig+`sp.save{id=asset.id,revision=asset.revision,rig=r}`)
	run(t, h, open+`assert(sp.rig{id=asset.id,options={pose="smile"}}.meshes.face[2][2]==1)`)
	reject(open+`sp.save{id=asset.id,revision=asset.revision,clearRig=true}`, "confirmRemoved")
	reject(open+`sp.save{id=asset.id,revision=asset.revision,rig={meshes=d.rig.meshes}}`, "confirmRemoved")
	run(t, h, open+`sp.save{id=asset.id,revision=asset.revision,clearRig=true,confirmRemoved=true}`)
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
