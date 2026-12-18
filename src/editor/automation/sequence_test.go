package automation

import (
	"encoding/json"
	"testing"
)

func TestSequenceOperations(t *testing.T) {
	for _, mode := range []string{"headless", "editor"} {
		t.Run(mode, func(t *testing.T) {
			o, _ := testSession()
			h := Session(mode, o, Permissions{}).Handler()
			run(t, h, `
local s=kaiju.stage.current()
local owner=s:create("entity",{name="Scene"})
local e=s:create("entity",{name="Actor"})
local a=kaiju.animation
a.create{id=owner.id,name="Existing",keyframes={{time=1,position={0,2,0}}}}
a.save_sequence{id=owner.id,document={root="move",clips={{id="move",name="Move",duration=1,speed=1,mode="once",
 tracks={{target=e.id,property="transform.position",keys={{time=0,value={0,0,0}},{time=1,value={4,0,0}}}}}}}}}
assert(a.get{id=owner.id}.name=="Existing")
assert(a.sample_sequence{id=owner.id,time=.5}[1].value[1]==2)`)
			for _, op := range []string{"animation.save_sequence", "animation.remove_sequence"} {
				raw, _ := json.Marshal(Args{"query": op})
				if _, err := h(t.Context(), "inspect", raw); err == nil {
					t.Fatalf("%s allowed as a read", op)
				}
			}
			run(t, h, `kaiju.animation.remove_sequence{id="Scene"}`)
			run(t, h, `kaiju.history.undo()`)
			run(t, h, `assert(kaiju.animation.sequence{id="Scene"}.root=="move")`)
		})
	}
}
