package automation

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestLighting2DSession(t *testing.T) {
	for _, mode := range []string{"headless", "editor"} {
		t.Run(mode, func(t *testing.T) {
			o := tileAuthoringFixture(t)
			h := Session(mode, o, Permissions{Save: true}).Handler()
			run(t, h, `local s=kaiju.stage.current()
 local q=kaiju.stage.lighting2d
 assert(q{point={1,0}}.count==0)
 s:create("light2d",{name="Beam",position={0,0,0},fields={Kind="cone",Radius=8,Height=2,Angle=50,Shadows=true,Layers="-1, 7"}})
 local function inspect() return q{point={2,0},layer=7} end
 assert(inspect().count==1 and inspect().color[1]>.25)
 assert(q{point={2,0},layer=1}.lights[1].filtered)
 assert(q{point={2,0},layer=-1,normal={1,0,0}}.color[1]==0)
 assert(q{point={-2,0},layer=7}.color[1]==0)
 s:create("occluder2d",{name="Screen",position={1,0,0},fields={Opacity=.5},components={shape2d={Kind="edge",Points={{0,-1},{0,1}}}}})
 assert(inspect().lights[1].shadow==.5)
 s:get("Screen").components={occluder2d={Layers="3"}}
 assert(inspect().lights[1].shadow==0)
 s:create("light2d",{name="Panel",fields={Kind="polygon"},components={shape2d={Kind="polygon",Points={{0,0},{2,0},{2,2},{0,2}}}}})
 assert(q{point={1,1},layer=4}.color[1]>.5 and q{point={-1,0},layer=4}.color[1]==0)
 s:save()`)
			for _, tc := range []struct{ script, want string }{
				{`kaiju.stage.current():create("light2d",{fields={Kind="unknown"}})`, "invalid light2d"},
				{`kaiju.stage.current():create("light2d",{fields={Kind="polygon"}})`, "requires shape2d"},
				{`kaiju.stage.current():create("light2d",{fields={Radius=-1}})`, "radius"},
				{`kaiju.stage.current():create("light2d",{fields={Layers="test"}})`, "sorting layer"},
				{`kaiju.stage.current():create("occluder2d",{})`, "requires shape2d"},
				{`kaiju.stage.lighting2d{point={0}}`, "world XY"},
			} {
				raw, _ := json.Marshal(Args{"script": tc.script})
				if _, err := h(t.Context(), "execute", raw); err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("expected %s got %v", tc.want, err)
				}
			}
		})
	}
}
