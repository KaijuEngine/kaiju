package automation

import (
	"encoding/json"
	"strings"
	"testing"

	"kaijuengine.com/editor/authoring"
)

func TestCollisionAuthoring(t *testing.T) {
	root, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `
 local s=kaiju.stage.current()
 local box=s:create("entity",{name="Counter",position=vec3(100,0,0),scale=vec3(2,1,1)})
 local pivot=s:create("entity",{parent=box,position=vec3(3,1,0),rotation=vec3(0,90,0)})
 s:create("cube",{position=vec3(2,0,0),scale=vec3(2,1,4),parent=pivot})
 local p=kaiju.stage.plan_collision{id=box.id}
 assert(box:describe().components.rigidbody==nil)
 assert(math.abs(p.components.rigidbody.Extent[1]-2)<.001)
 assert(math.abs(p.components.rigidbody.BoxOffset[1]-3)<.001)
 assert(math.abs(math.abs(p.components.rigidbody.BoxOffset[3])-2)<.001)
 kaiju.stage.generate_collision{id=box.id}
 box.components={rigidbody={IsSensor=true}}
 `)
	for script, reason := range map[string]string{
		`kaiju.stage.generate_collision{id="Counter"}`:                                                               "already has",
		`kaiju.stage.plan_collision{id="Counter",descendants=false}`:                                                 "no indexed mesh",
		`kaiju.stage.generate_collision{id="Counter",padding=-1}`:                                                    "padding",
		`kaiju.stage.generate_collision{id="Counter",type="cover"}`:                                                  "type",
		`kaiju.stage.current():get("Counter").locked=true;kaiju.stage.generate_collision{id="Counter",replace=true}`: "locked",
	} {
		raw, _ := json.Marshal(Args{"script": script})
		if _, err := h(t.Context(), "execute", raw); err == nil || !strings.Contains(err.Error(), reason) {
			t.Errorf("%s: %v", script, err)
		}
	}
	run(t, h, `
 kaiju.stage.generate_collision{id="Counter",type="box",padding=.5,replace=true}
 kaiju.stage.current():save("Bank")`)
	d, err := authoring.Open(root, "Bank")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	run(t, Session("headless", &Offline{Current: d}, Permissions{}).Handler(), `
 local c=kaiju.stage.current():get("Counter"):describe().components
 assert(math.abs(c.rigidbody.Extent[3]-1.5)<.001)
 assert(c.rigidbody.IsSensor and c.rigidbody.BoxOffset[2]==1)
 assert(math.abs(c.rigidbody.Extent[1]-2.5)<.001 and c.rigidbody.Extent[2]==1)
 `)
}
