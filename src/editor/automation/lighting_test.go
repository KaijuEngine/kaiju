package automation

import (
	"encoding/json"
	"testing"

	"kaijuengine.com/editor/authoring"
)

func TestSkylightBake(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `kaiju.render.configure{stage=true,skylight={resolution=16,color={1,.9,.8},interval=2}}
 kaiju.render.bake{center={-2,1,3}}
 local x=kaiju.render.settings()
 assert(x.bake.matches and x.bake.bytes==32768 and x.effective.skylight.mode=="baked")
 kaiju.render.save{}`)
	h = Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `assert(kaiju.render.settings().bake.matches)`)
	for _, s := range []string{`kaiju.render.configure{skylight={resolution=15}}`, `kaiju.render.configure{skylight={unknown=1}}`, `kaiju.render.configure{skylight={transmission=1.1}}`, `kaiju.render.bake{remove=true} error("rollback")`} {
		raw, _ := json.Marshal(Args{"script": s})
		if _, err := h(t.Context(), "execute", raw); err == nil {
			t.Fatal(s)
		}
	}
	run(t, h, `assert(kaiju.render.settings().bake.matches)
 kaiju.render.bake{remove=true}
 assert(not kaiju.render.settings().bake.available)
 kaiju.render.save{}`)
}

func TestLightingAuthoring(t *testing.T) {
	root, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	ro := Session("headless", o, Permissions{}).Handler()
	run(t, h, `kaiju.render.configure{preset="ultra",shadows={distance=777}}
 kaiju.render.configure{platform="android",preset="performance"}
 assert(kaiju.render.settings().effective.distance==777)`)
	run(t, ro, `assert(kaiju.render.settings().effective.distance~=777)`)
	for _, s := range []string{`kaiju.render.save{}`, `kaiju.render.configure{shadows={distance=-1}}`, `kaiju.render.configure{shadows={unknown=1}}`, `kaiju.render.configure{preset="off"} error("rollback")`} {
		raw, _ := json.Marshal(Args{"script": s})
		if _, err := ro(t.Context(), "execute", raw); err == nil {
			t.Fatal(s)
		}
	}
	run(t, ro, `assert(kaiju.render.settings().effective.enabled)`)
	stale := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, stale, `kaiju.render.configure{preset="performance"}`)
	run(t, h, `kaiju.render.configure{stage=true,preset="off"}
 assert(not kaiju.render.settings().effective.enabled)
 kaiju.render.configure{stage=true,remove=true}
 assert(kaiju.render.settings().effective.distance==777)
 kaiju.render.save{}`)
	raw, _ := json.Marshal(Args{"script": "kaiju.render.save{}"})
	if _, err := stale(t.Context(), "execute", raw); err == nil {
		t.Fatal("saved over a newer profile")
	}
	d, err := authoring.Open(root, "")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	run(t, Session("headless", &Offline{Current: d}, Permissions{}).Handler(), `
 local c=kaiju.render.settings().config
 assert(c.default.distance==777 and c.overrides["@android"].memoryMiB==64)`)
}
