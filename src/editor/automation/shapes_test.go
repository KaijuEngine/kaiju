package automation

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestShapeAuthoringSession(t *testing.T) {
	guide, err := os.ReadFile("../../../docs/engine/automation_shapes.md")
	if err != nil {
		t.Fatal(err)
	}
	blocks := strings.Split(string(guide), "```lua")
	if len(blocks) != 3 {
		t.Fatal("expected two shape examples")
	}
	for _, mode := range []string{"headless", "editor"} {
		t.Run(mode, func(t *testing.T) {
			o := tileAuthoringFixture(t)
			h := Session(mode, o, Permissions{Save: true}).Handler()
			reject := func(script, want string) {
				t.Helper()
				raw, _ := json.Marshal(Args{"script": script})
				if _, err := h(t.Context(), "execute", raw); err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("expected %q, got %v", want, err)
				}
			}
			first, _, _ := strings.Cut(blocks[1], "```")
			run(t, h, first)
			reject(`kaiju.stage.current():create("body2d",{name="Orphan"})`, "requires shape2d")
			reject(`kaiju.stage.current():create("tileCollider",{name="Orphan"})`, "requires a tile layer")
			reject(`kaiju.stage.current():get("Pin").components={shape2d={Points={{0,0},{1,1},{2}}}}`, "two numbers")
			reject(`kaiju.stage.query2d{pointer=true}`, "game window")
			reject(`kaiju.stage.trace_shape{id="Sign",threshold=0}`, "threshold")
			reject(`kaiju.stage.trace_shape{id="Sign"}`, "sprite")
			run(t, h, `local s=kaiju.stage.current()
 assert(kaiju.stage.query2d{point={3,1}}.count==2)
 s:get("Pin").components={body2d={Kind="dynamic",Layer=4,Mask=2}}
 s:create("body2d",{name="Area",fields={Trigger=true},components={shape2d={Kind="circle",Radius=.75}}})`)
			reject(`kaiju.stage.current():get("Pin").components={shape2d=false}`, "requires shape2d")
			reject(`kaiju.stage.current():get("Pin").components={body2d={OneWay=true}}`, "one-way")
			run(t, h, `local sprite=kaiju.sprite.open{id="Content/Stone.sprite"}
 local tiles=sprite.document.tiles
 tiles[1].collision="ramp"
 kaiju.sprite.save{id=sprite.id,revision=sprite.revision,tiles=tiles,
 tileShapes={ramp={kind="polygon",points={{-.5,-.5},{.5,-.5},{.5,.5}}}}}`)
			reject(`local sprite=kaiju.sprite.open{id="Content/Stone.sprite"}
 kaiju.sprite.save{id=sprite.id,revision=sprite.revision,tileShapes={}}`, "confirmRemoved")
			run(t, h, `local sprite=kaiju.sprite.open{id="Content/Stone.sprite"}
 assert(sprite.document.tileShapes.ramp.points[2][1]==.5)
 local s=kaiju.stage.current()
 local parent=s:create("grid",{name="Grid"})
 s:create("tileCollider",{name="Collision",parent=parent.id,fields={CollisionOnly=true},components={tileLayer={Tileset=sprite.id}}})
 assert(kaiju.stage.paint_tiles{id="Collision",tile="stone",x=-1,y=0}.changed==1)`)
			reject(`kaiju.stage.current():get("Collision").components={body2d={},shape2d={}}`, "cannot share")
		})
	}
}
