package automation

import (
	"bytes"
	"encoding/json"
	"image/png"
	"math"
	"os"
	"strings"
	"testing"
)

const uiRenderFixture = `<kui version="1"><prop name="title" type="string"/><style>
	body { margin: 0; background-color: #001155; }
	#card { width: 50vw; height: 60px; background-color: #ff0000;
	        animation: enter 1s linear both; }
	@media (max-width: 199px) { #card { box-shadow: 0 0 9px black; } }
    @media (min-width: 200px) { #card { background-color: #00ff00; } }
	@keyframes enter { from { transform: translateX(0px); } to { transform: translateX(40px); } }
	</style><body key="root"><div id="card" key="card">{title}</div></body></kui>`

func TestUIRenderGuards(t *testing.T) {
	s := uiShot{HTML: "<!doctype html><html><body></body></html>", Width: 320, Height: 240, DPR: 1.25}
	if w, h, err := s.dimensions(); err != nil || w != 400 || h != 300 {
		t.Fatal(w, h, err)
	}
	for _, bad := range []func(*uiShot){
		func(s *uiShot) { s.Width = 0 }, func(s *uiShot) { s.Height = 5000 },
		func(s *uiShot) { s.Width = 4096 }, func(s *uiShot) { s.Width = 321 },
		func(s *uiShot) { s.DPR = math.NaN() }, func(s *uiShot) { s.DPR = 0 },
		func(s *uiShot) { s.Seconds = math.Inf(1) }, func(s *uiShot) { s.Seconds = -1 },
		func(s *uiShot) { s.HTML = "" }, func(s *uiShot) { s.HTML += "<sCript>" },
		func(s *uiShot) { s.HTML += "{{.Title}}" }, func(s *uiShot) { s.HTML += "<link rel=stylesheet>" },
	} {
		c := s
		bad(&c)
		if _, _, err := c.dimensions(); err == nil {
			t.Fatalf("unexpected valid capture %+v", c)
		}
	}
}

func TestUIRenderVulkan(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1")
	}
	_, project := contentProject(t)
	h := Session("headless", project, Permissions{}).Handler()
	run(t, h, `kaiju.ui.create{path="Content/Inventory.kui",source=[[`+uiRenderFixture+`]]}
		kaiju.ui.preview{data={title="Item"}}`)
	// Identical physical widths at different scales must trigger different
	// media rules. Sample a point inside the transformed, painted card.
	for _, tc := range []struct {
		width int
		dpr   float64
		green bool
	}{{320, 1, true}, {160, 2, false}} {
		raw, err := json.Marshal(Args{"target": "ui", "width": tc.width, "height": 128, "time": .5, "dpr": tc.dpr})
		if err != nil {
			t.Fatal(err)
		}
		r, err := h(t.Context(), "capture", raw)
		if err != nil {
			t.Fatal(err)
		}
		meta := r.Data.(Args)
		if meta["renderer"] != "Vulkan" || meta["target"] != "ui" || meta["readinessFrames"].(float64) < 3 || meta["revision"] == nil {
			t.Fatal(meta)
		}
		issues := meta["diagnostics"].([]any)
		if tc.green && len(issues) != 0 || !tc.green && (len(issues) != 1 || !strings.Contains(issues[0].(string), "blur")) {
			t.Fatal("incorrect active style diagnostics", issues)
		}
		metrics := meta["metrics"].(Args)
		rect := metrics["root/card"].(Args)["rect"].(Args)
		if rect["x"] != 20.0 || rect["width"] != float64(tc.width)/2 || rect["height"] != 60.0 {
			t.Fatal(rect)
		}
		img, err := png.Decode(bytes.NewReader(r.PNG))
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Dx() != 320 || img.Bounds().Dy() != int(128*tc.dpr) {
			t.Fatal(img.Bounds())
		}
		red, green, _, _ := img.At(80, int(45*tc.dpr)).RGBA()
		if (tc.green && green < 2*red+0x4000) || (!tc.green && red < 2*green+0x4000) {
			t.Fatalf("DPR %g: wrong card color %x/%x", tc.dpr, red, green)
		}
	}
}
