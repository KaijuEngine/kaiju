package automation

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/editor/authoring"
)

func TestSVGTextureStage(t *testing.T) {
	root, o := contentProject(t)
	session := Session("headless", o, Permissions{Save: true}).Handler()
	const source = `<svg viewBox="0 0 64 64"><defs><linearGradient id="paint"><stop stop-color="#29ff40"/><stop offset="1" stop-color="#00dd56"/></linearGradient></defs><circle cx="32" cy="32" r="28" fill="url(#paint)"/></svg>`
	if err := os.WriteFile(filepath.Join(root, "Dot.svg"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	run(t, session, `kaiju.assets.import{source="Dot.svg"}`)
	run(t, session, `local a=kaiju.assets.get("Dot.svg")
 assert(a.kind=="SVG" and a.filterMode=="Inherit")
 local plan=kaiju.texture.plan_detect{id=a.id,mode="alpha"}
 assert(plan.width==64 and plan.height==64 and plan.count==1)
 kaiju.assets.set_texture_filter{id=a.id,mode="Nearest"}`)
	run(t, session, `local s=kaiju.stage.current()
 local a=kaiju.assets.get("Dot.svg")
 assert(a.filter=="Nearest")
 s:create("cube",{name="Badge",material="unlit_transparent.material",textures={a.id},shader={UVs={0,0,1,1},Color={1,1,1,1}}})
 s:create("plane",{name="Ground",position={6,0,0},material="basic_transparent.material",textures={a.id},shader={Color={1,1,1,1}}})
 s:save("Logo")`)
	saved, err := authoring.Open(root, "Logo")
	if err != nil {
		t.Fatal(err)
	}
	defer saved.Close()
	cc, err := saved.Cache.Resolve("Dot.svg")
	if err != nil || len(saved.Stage.Entities) != 2 {
		t.Fatal("SVG binding lost", err)
	}
	for _, entity := range saved.Stage.Entities {
		if len(entity.Textures) != 1 || entity.Textures[0] != cc.Id() {
			t.Fatal("SVG binding lost", entity.Textures)
		}
	}
	report, err := saved.ValidateProject(t.Context())
	if err != nil || !report.Valid {
		t.Fatalf("authoring validation: %+v, %v", report, err)
	}
	t.Run("Vulkan", func(t *testing.T) {
		if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
			t.Skip("set KAIJU_TEST_VULKAN=1")
		}
		studioSDK(t)
		h := Session("headless", &Offline{Current: saved}, Permissions{}).Handler()
		for _, view := range []struct {
			target  string
			eye, at []int
		}{
			{"material", []int{0, 0, 3}, []int{0, 0, 0}},
			{"production", []int{0, 0, 3}, []int{0, 0, 0}},
			{"production", []int{6, 3, 1}, []int{6, 0, 0}},
		} {
			target := view.target
			raw, _ := json.Marshal(Args{"target": target, "width": 320, "height": 240, "eye": view.eye, "lookAt": view.at})
			result, err := h(t.Context(), "capture", raw)
			if err != nil {
				t.Fatalf("%s: %v", target, err)
			}
			img, err := png.Decode(bytes.NewReader(result.PNG))
			if err != nil {
				t.Fatal(err)
			}
			r, g, b, _ := img.At(160, 120).RGBA()
			if g <= r || g <= b || g < 4096 {
				t.Fatalf("%s at %v: expected green SVG at center, got %d %d %d", target, view.at, r, g, b)
			}
		}
	})
}
