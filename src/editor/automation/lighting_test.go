package automation

import (
	"encoding/json"
	"testing"

	"kaijuengine.com/editor/authoring"
)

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
