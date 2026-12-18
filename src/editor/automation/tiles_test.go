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

func tileAuthoringFixture(t *testing.T) *Offline {
	t.Helper()
	root, o := contentProject(t)
	var tex bytes.Buffer
	if err := png.Encode(&tex, image.NewNRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Stone.png"), tex.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `kaiju.assets.import{source="Stone.png"}`)
	run(t, h, `kaiju.sprite.save{texture="Content/Stone.png",path="Content/Stone.sprite",pixelsPerUnit=8,
 regions={{id="block",name="Block",source={0,0,8,8},size={8,8},pivot={4,4},trim={0,0}}},
 tiles={{id="stone",name="Stone",region="block",pivot={4,4},allowRotate=true,metadata={ground="hard"}}}}`)
	return o
}

func TestTileAutomationGuide(t *testing.T) {
	o := tileAuthoringFixture(t)
	h := Session("headless", o, Permissions{}).Handler()
	guide, err := os.ReadFile("../../../docs/engine/automation_tiles.md")
	if err != nil {
		t.Fatal(err)
	}
	blocks := strings.Split(string(guide), "```lua")
	if len(blocks) != 3 {
		t.Fatal("expected two Lua examples in tile guide")
	}
	for _, block := range blocks[1:] {
		script, _, _ := strings.Cut(block, "```")
		run(t, h, strings.ReplaceAll(script, "Content/Terrain.sprite", "Content/Stone.sprite"))
	}
	run(t, h, `assert(kaiju.stage.tiles{id="Ground"}.count==13)`)
}

func TestTileLayerRejectsResizedSheet(t *testing.T) {
	o := tileAuthoringFixture(t)
	h := Session("headless", o, Permissions{}).Handler()
	var tex bytes.Buffer
	if err := png.Encode(&tex, image.NewNRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	if err := o.Current.Files.WriteFile("Content/Stone.png", tex.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(Args{"script": `local s=kaiju.stage.current()
 local grid=s:create("grid",{name="Board"})
 s:create("tileLayer",{name="Walls",parent=grid.id,fields={Tileset="Content/Stone.sprite"}})`})
	if _, err := h(t.Context(), "execute", raw); err == nil || !strings.Contains(err.Error(), "invalid sprite source") {
		t.Fatalf("expected rejection for source rectangle outside resized texture, got %v", err)
	}
	if len(o.Current.Stage.Entities) > 0 {
		t.Fatal("failed tile assignment left a partial grid")
	}
}

func TestTileAuthoringSession(t *testing.T) {
	o := tileAuthoringFixture(t)
	for _, mode := range []string{"headless", "editor"} {
		t.Run(mode, func(t *testing.T) {
			s := Session(mode, o, Permissions{}).Handler()
			run(t, s, `local s=kaiju.stage.current()
 local parent=s:create("grid",{name="Board",position=vec3(3,4,0),fields={CellSize={2,1},Origin={.5,-1}}})
 local layer=s:create("tileLayer",{name="Walls",parent=parent.id,position=vec3(1,0,0),fields={Tileset="Content/Stone.sprite"}})
 local req={id=layer.id,path={{x=-33,y=0},{x=32,y=0}},tile="stone",rotation=90}
 assert(kaiju.stage.preview_tiles(req).changed==66 and kaiju.stage.tiles{id="Walls"}.count==0)
 assert(kaiju.stage.paint_tiles(req).changed==66)
 local c=kaiju.stage.tile{id="Walls",x=-1,y=0}
 assert(c.occupied and c.chunk.x==-1 and c.cell.rotation==90 and c.tile.metadata.ground=="hard")
 assert(c.center[1]==3.5 and c.center[2]==3.5)
 assert(kaiju.stage.tiles{id=layer.id}.count==66)`)
			run(t, s, `local stamp=kaiju.stage.copy_tiles{id="Walls",from={x=0,y=0},to={x=1,y=0}}
 assert(#stamp==2)
 assert(kaiju.stage.paint_tiles{id="Walls",tool="paste",stamp=stamp,x=-1,y=1}.changed==2)`)
			run(t, s, `kaiju.history.undo()`)
			run(t, s, `assert(kaiju.stage.tiles{id="Walls"}.count==66)`)
			run(t, s, `kaiju.history.redo()`)
			run(t, s, `local k=kaiju.stage
 assert(k.tiles{id="Walls"}.count==68)
 assert(#k.copy_tiles{id="Walls",from={x=50,y=50},to={x=52,y=51}}==0)
 local empty=k.tile{id="Walls",x=-33,y=-33}
 assert(not empty.occupied and empty.cell==nil and empty.tile==nil)
 assert(empty.chunk.x==-2 and empty.chunk.y==-2)
 local bounds={id="Walls",tool="rectangle",from={x=2,y=3},to={x=0,y=2},tile="stone"}
 assert(k.preview_tiles(bounds).count==74 and k.tiles{id="Walls"}.count==68)
 assert(k.paint_tiles(bounds).changed==6)
 assert(k.paint_tiles(bounds).changed==0)
 local fill={id="Walls",tool="fill",x=1,y=3,from={x=0,y=2},to={x=2,y=3},tile="stone",rotation=270}
 assert(k.paint_tiles(fill).changed==6)
 local move={id="Walls",tool="move",x=1,y=2,from=fill.from,to=fill.to}
 assert(k.preview_tiles(move).changed==4 and k.tile{id="Walls",x=0,y=2}.occupied)
 assert(k.paint_tiles(move).changed==4 and not k.tile{id="Walls",x=0,y=2}.occupied)
 assert(k.paint_tiles{id="Walls",tool="duplicate",from={x=1,y=2},to={x=3,y=3},x=7,y=9,rotation=90}.changed==6)
 assert(k.tile{id="Walls",x=8,y=7}.occupied and k.tiles{id="Walls"}.count==80)
 assert(k.paint_tiles{id="Walls",tool="erase",path={{x=7,y=7},{x=8,y=7}}}.changed==2)`)
			// The whole successful script is one history transaction.
			run(t, s, `kaiju.history.undo()`)
			run(t, s, `assert(kaiju.stage.tiles{id="Walls"}.count==68)`)
			reject := func(script, want string) {
				t.Helper()
				raw, _ := json.Marshal(Args{"script": script})
				if _, err := s(t.Context(), "execute", raw); err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("expected %q, got %v", want, err)
				}
			}
			reject(`kaiju.stage.paint_tiles{id="Walls",tool="fill",x=3,y=0,tile="stone"}`, "from")
			reject(`kaiju.stage.paint_tiles{id="Walls",tile="stone",x=1,y=1,flipX=true}`, "unsupported transform")
			reject(`kaiju.stage.paint_tiles{id="Walls",tile="stone",path={{x=1,y=1},{x=4}}}`, "integer")
			reject(`kaiju.stage.paint_tiles{id="Walls",x=4,y=1,stamp={{x=1,tile="stone"}}}`, "stamp cell 1")
			reject(`kaiju.stage.paint_tiles{id="Walls",x=4,y=1,stamp={{x=0,y=1,tile="stone"},{x=0,y=1,tile="stone"}}}`, "duplicate stamp")
			reject(`kaiju.stage.paint_tiles{id="Walls",x=4,y=1,tool="erase",tile="stone"}`, "unexpected field")
			reject(`kaiju.stage.paint_tiles{id="Walls",x=4,y=1,tile="stone",from={x=0,y=1}}`, "unexpected field")
			reject(`kaiju.stage.tile{id="Walls",x=4,y=1,tile="stone"}`, "unexpected field")
			reject(`kaiju.stage.paint_tiles{id="Walls",x=4,y=1,tile="stone",path={{x=0,y=0}}}`, "either path")
			reject(`kaiju.stage.paint_tiles{id="Walls",x=4,y=1,tile="stone",stamp={{x=0,y=0,tile="stone"}}}`, "either tile")
			reject(`kaiju.stage.paint_tiles{id="Walls",x=4,y=1,tile="stone"}
 kaiju.stage.paint_tiles{id="Walls",x=5,y=1,tile="unknown"}`, "unknown tile")
			run(t, s, `assert(not kaiju.stage.tile{id="Walls",x=4,y=1}.occupied)`)
			reject(`kaiju.stage.current():get("Walls"):set{parent=""}`, "Grid parent")
			reject(`kaiju.stage.current():get("Board"):set{fields={CellSize={0,1}}}`, "positive")
			reject(`kaiju.stage.current():get("Walls"):set{fields={Cells="[]"}}`, "paint_tiles")
			run(t, s, `kaiju.stage.current():get("Board"):set{locked=true}
 assert(kaiju.stage.tiles{id="Walls"}.locked)`)
			reject(`kaiju.stage.paint_tiles{id="Walls",tool="erase",x=-1,y=1}`, "unlock")
			run(t, s, `kaiju.stage.current():get("Board"):set{locked=false}
 kaiju.stage.current():get("Walls"):set{fields={Visible=false}}
 assert(not kaiju.stage.tiles{id="Walls"}.visible)`)
			reject(`kaiju.stage.preview_tiles{id="Walls",tool="erase",x=-1,y=1}`, "show the layer")
			run(t, s, `kaiju.stage.current():get("Walls"):set{fields={Visible=true,Locked=true}}`)
			reject(`kaiju.stage.paint_tiles{id="Walls",tool="erase",x=-1,y=1}`, "unlock")
			run(t, s, `assert(kaiju.stage.tiles{id="Walls"}.count==68)
 kaiju.stage.current():get("Board"):delete()`)
			raw, _ := json.Marshal(Args{"query": "stage.paint_tiles"})
			if _, err := s(t.Context(), "inspect", raw); err == nil {
				t.Fatal("allowed a write from inspect")
			}
		})
	}
}
