package automation

import "testing"

func TestTileEntityBrush(t *testing.T) {
	for _, mode := range []string{"editor", "headless"} {
		t.Run(mode, func(t *testing.T) {
			o := tileAuthoringFixture(t)
			h := Session(mode, o, Permissions{}).Handler()
			run(t, h, `local s=kaiju.stage.current()
 local grid=s:create("grid",{name="Grid",position=vec3(2,-4,0),rotation=vec3(0,0,90),scale=vec3(2,3,1),fields={Projection="hexagonal"}})
 s:create("tileLayer",{name="Layer",parent=grid.id,position=vec3(-1,2,0),fields={Tileset="Content/Stone.sprite",SortingLayer=5}})
 local m=kaiju.stage
 local q={id="Layer",tool="line",tile="stone",from={x=-1,y=0},to={x=2,y=0},rotation=90}
 assert(m.preview_tiles(q).changed==4)
 assert(m.paint_tiles(q).changed==4)
 assert(m.connected_tiles{id="Layer",x=0,y=0}.count==4)
 local b={id="Layer",tool="convert",x=1,y=0}
 assert(m.preview_tiles(b).placed==1 and m.tiles{id="Layer"}.count==4)
 local c=m.tile{id="Layer",x=1,y=0}
 local r=m.paint_tiles(b)
 assert(r.placed==1 and r.changed==1 and r.count==3)
 local obj=s:get(r.entities[1]):describe()
 assert(obj.fields.Region=="block" and obj.fields.SortingLayer==5 and obj.fields.OverridePivot)
 assert(obj.rotation[3]==-90 and math.abs(c.center[1]-obj.worldPosition[1])<.001 and math.abs(c.center[2]-obj.worldPosition[2])<.001, "converted sprite changed pose")
 assert(not m.tile{id="Layer",x=1,y=0}.occupied)`)
			run(t, h, `local p=kaiju.stage.paint_tiles{id="Layer",tool="entity",tile="stone",path={{x=0,y=0},{x=2,y=0}}}
 assert(p.placed==3 and p.count==3)`)
			run(t, h, `kaiju.history.undo()`)
			run(t, h, `assert(kaiju.stage.tiles{id="Layer"}.count==3)`)
		})
	}
}
