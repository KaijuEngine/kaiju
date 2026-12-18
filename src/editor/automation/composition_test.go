package automation

import (
	"encoding/json"
	"testing"
)

func TestCompositionSession(t *testing.T) {
	for _, mode := range []string{"headless", "editor"} {
		t.Run(mode, func(t *testing.T) {
			o, _ := testSession()
			h := Session(mode, o, Permissions{}).Handler()
			run(t, h, `
 local s=kaiju.stage.current()
 local parent=s:create("entity",{name="Group",position=vec3(2,3,0),rotation=vec3(0,0,90)})
 s:create("cube",{name="Left",position=vec3(-4,2,1),scale=vec3(2,1,1)})
 s:create("cube",{name="Middle",parent=parent,position=vec3(-2,-3,3)})
 s:create("cube",{name="Right",position=vec3(6,1,2),scale=vec3(2,1,1)})
 s:create("camera",{name="Frame",position=vec3(0,0,10),fields={Type=1,Width=16,Height=9}})
 s:create("camera",{name="Perspective"})
 `)
			run(t, h, `
 local ids={"Left","Middle","Right"}
 kaiju.stage.arrange{ids=ids,operation="distributeX"}
 kaiju.stage.arrange{ids=ids,operation="top"}
 local b=kaiju.stage.bounds{id="Middle"}
 assert(math.abs(b.center[1]-1)<0.001 and math.abs(b.max[2]-2.5)<0.001)
 assert(b.center[3]==3)
 `)
			run(t, h, `kaiju.history.undo()`)
			run(t, h, `local b=kaiju.stage.bounds{id="Middle"}
 assert(math.abs(b.center[1])<0.001 and math.abs(b.center[2])<0.001)`)
			run(t, h, `kaiju.history.redo()`)
			run(t, h, `
 local s=kaiju.stage.current()
 local r=s:get("Right")
 r.position=vec3(6.94,1.66,2)
 local f=kaiju.stage.framing{camera="Frame",width=640,height=360}
 assert(f.max[1]==8 and f.min[2]==-4.5)
 local moved=kaiju.stage.snap{id=r.id,camera="Frame",width=640,height=360,tolerance=.1,guidesY={1.7}}
 assert(moved.active[1] and moved.active[2] and math.abs(moved.position[1]-7)<0.001 and math.abs(moved.position[2]-1.7)<0.001)
 local m=s:get("Middle")
 m.rotation=vec3(0,0,14)
 assert(kaiju.stage.snap{id=m.id,degrees=15}.rotation[3]==15)
 local snap=kaiju.stage.snap{id="Left",targets={"Right"},centers=true,tolerance=.4}
 assert(math.abs(snap.position[2]-1.7)<.001)
 local grid=kaiju.stage.snap{id="Left",grid={.25,.25}}
 assert(math.abs(grid.position[2]-1.75)<.001)
 r.locked=true
 `)
			before := o.Current
			for _, script := range []string{
				`kaiju.stage.snap{id="Right",grid={1,1}}`,
				`kaiju.stage.arrange{ids={"Left","Right"},operation="bottom"}`,
				`kaiju.stage.arrange{ids={"Middle","Group"},operation="left"}`,
				`kaiju.stage.arrange{ids={"Group","Group"},operation="top"}`,
				`kaiju.stage.snap{id="Left",grid={0,2}}`,
				`kaiju.stage.snap{id="Left",typo=1}`,
				`kaiju.stage.framing{camera="Perspective",width=800,height=600}`,
				`kaiju.stage.framing{camera="Frame",width=0,height=600}`,
				`kaiju.stage.snap{id="Left",grid={4,4}} error("abort")`,
			} {
				data, _ := json.Marshal(Args{"script": script})
				if _, err := h(t.Context(), "execute", data); err == nil || o.Current != before {
					t.Errorf("expected rollback for %s: %v", script, err)
				}
			}
			if _, err := h(t.Context(), "inspect", json.RawMessage(`{"query":"stage.snap","params":{"id":"Left","grid":[1,1]}}`)); err == nil {
				t.Fatal("inspect allowed mutation")
			}
		})
	}
}
