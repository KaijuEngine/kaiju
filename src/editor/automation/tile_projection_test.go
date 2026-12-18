package automation

import (
	"fmt"
	"testing"

	"kaijuengine.com/engine_entity_data/engine_entity_data_tilemap/testdata"
)

func TestProjectedCellAutomation(t *testing.T) {
	for _, mode := range []string{"headless", "editor"} {
		t.Run(mode, func(t *testing.T) {
			o := tileAuthoringFixture(t)
			h := Session(mode, o, Permissions{}).Handler()
			for i, tc := range testdata.Projections {
				script := fmt.Sprintf(`local k=kaiju.stage
local s=k.current()
local parent=s:create("grid",{name="Board%d",position=vec3(10,5,1),fields={CellSize={4,2},Origin={-2,-1},Spacing={2,2},Projection=%q,Orientation=%q}})
local l=s:create("tileLayer",{name="Ground%d",parent=parent.id,position=vec3(0,2,0),fields={Tileset="Content/Stone.sprite"}})
local req={id=l.id,x=-1,y=3,tile="stone"}
assert(k.preview_tiles(req).changed==1 and not k.tile{id=l.id,x=-1,y=3}.occupied)
assert(k.paint_tiles(req).changed==1)
local c=k.tile{id=l.id,x=-1,y=3}
assert(c.occupied and c.center[1]==%g and c.center[2]==%g and c.center[3]==1)
assert(#c.neighbors==%d and #c.corners==%d and c.navigation.cost==1)
local a=k.tiles{id=l.id}
assert(a.projection==%q and a.orientation==%q and a.spacing[1]==2 and a.count==1)
assert(a.localMin[1]==%g and a.localMax[2]==%g)`,
					i, tc.Projection, tc.Orientation, i, tc.Center[0]+10, tc.Center[1]+7, tc.Edges, tc.Edges, tc.Projection, tc.Orientation, tc.Center[0]-.5, tc.Center[1]+.5)
				run(t, h, script)
			}
		})
	}
}
