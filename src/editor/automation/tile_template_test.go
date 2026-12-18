package automation

import "testing"

func TestTileTemplateBrush(t *testing.T) {
	for _, mode := range []string{"headless", "editor"} {
		t.Run(mode, func(t *testing.T) {
			o := tileAuthoringFixture(t)
			d := o.Current
			const template = `{"ContentID":"lantern","Id":"fixture","Name":"Lantern","Scale":[1,1,1],"Children":[{"Id":"bulb","Name":"Bulb","Scale":[1,1,1]}]}`
			if err := d.Files.WriteFile("Content/Lantern.template", []byte(template), 0600); err != nil {
				t.Fatal(err)
			}
			if err := d.Cache.Build(d.Files); err != nil {
				t.Fatal(err)
			}
			h := Session(mode, o, Permissions{}).Handler()
			run(t, h, `local k=kaiju.stage
 local s=k.current()
 local g=s:create("grid",{name="Map",position=vec3(3,5,0),rotation=vec3(0,0,90),scale=vec3(2,3,1),fields={Projection="diamond"}})
 s:create("tileLayer",{name="Props",parent=g.id,fields={Tileset="Content/Stone.sprite"}})`)
			run(t, h, `local k=kaiju.stage
 local s=k.current()
 local layer=s:get("Props"):describe()
 local spec={id=layer.id,tool="entity",template="Content/Lantern.template",path={{x=-1,y=2},{x=1,y=2}}}
 assert(k.preview_tiles(spec).placed==3 and s:get(layer.id):describe().children==0)
 local r=k.paint_tiles(spec)
 assert(r.placed==3 and r.count==0 and s:get(layer.id):describe().children==3)
 for i,id in ipairs(r.entities) do
  local obj=s:get(id):describe()
  local expected=k.tile{id=layer.id,x=i-2,y=2}.center
  assert(obj.template~="" and obj.children==1 and id~="fixture")
  assert(math.abs(obj.worldPosition[1]-expected[1])<.001 and math.abs(obj.worldPosition[2]-expected[2])<.001)
 end`)
			run(t, h, `kaiju.history.undo()`)
			run(t, h, `assert(kaiju.stage.current():get("Props"):describe().children==0)`)
			run(t, h, `kaiju.history.redo()`)
			run(t, h, `assert(kaiju.stage.current():get("Props"):describe().children==3)`)
		})
	}
}
