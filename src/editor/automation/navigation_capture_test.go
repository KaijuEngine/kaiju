package automation

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"testing"
)

func TestNavigationCourse(t *testing.T) {
	_, h := testSession()
	src, err := os.ReadFile("../../../docs/examples/automation/navigation_course.lua")
	if err != nil {
		t.Fatal(err)
	}
	run(t, h, string(src))
}

func TestNavigationOverlayMCP(t *testing.T) {
	_, h := testSession()
	src, err := os.ReadFile("../../../docs/examples/automation/navigation_stage.lua")
	if err != nil {
		t.Fatal(err)
	}
	run(t, h, string(src))
	run(t, h, `local n=kaiju.navigation
 assert(not n.overlay_status().options.visible)
 assert(kaiju.capture.targets{target="navigation"}.ready)
 n.overlay{tiles=true,edges=false,start={12,0,2},goal={20,0,2}}`)
	run(t, h, `local v=kaiju.navigation.overlay_status()
 assert(v.pathStatus=="blocked" and v.options.tiles and not v.options.edges)`)
	capture := func() []byte {
		r, err := h(t.Context(), "capture", json.RawMessage(`{"target":"navigation","width":450,"height":224}`))
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(r.PNG))
		if err != nil || img.Bounds().Dx() != 450 || img.Bounds().Dy() != 224 {
			t.Fatal("navigation capture dimensions", err)
		}
		return r.PNG
	}
	blocked := capture()
	for _, s := range []string{"{profile='absent'}", "{goal={1,2,3}}", "{unknown=true}", "{minY=2,maxY=1}", "{tiles=false};error('cancel')"} {
		raw, _ := json.Marshal(Args{"script": "kaiju.navigation.overlay" + s})
		if _, err := h(t.Context(), "execute", raw); err == nil {
			t.Fatal("accepted invalid overlay", s)
		}
	}
	run(t, h, `assert(kaiju.navigation.overlay_status().options.tiles)
 local s=kaiju.stage.current()
 s:get("Gate").components={NavigationSilhouette={Disabled=true,Owner=s:get("Door").id}}`)
	run(t, h, `local v=kaiju.navigation.overlay_status() assert(v.pathStatus=="ready" and v.primitives>0)`)
	run(t, h, `kaiju.navigation.overlay{nodes=true,action="rebuild"}`)
	run(t, h, `local v=kaiju.navigation.overlay_status()
 assert(v.pathStatus=="ready" and v.distance>7 and v.options.tiles)`)
	if bytes.Equal(blocked, capture()) {
		t.Fatal("silhouette and probe did not change")
	}
	run(t, h, `kaiju.navigation.overlay{action="clear"}`)
	run(t, h, `local v=kaiju.navigation.overlay_status()
 assert(v.start==nil and not v.options.visible)`)
}
