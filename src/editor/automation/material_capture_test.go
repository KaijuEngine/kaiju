package automation

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"testing"

	pfs "kaijuengine.com/editor/project/project_file_system"
)

// The production renderer starts a fresh copy of the executable for each
// offscreen job. Give the test executable the same worker entry point.
func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == "production-worker" {
		pfs.EngineFS.EngineFileSystemInterface = os.DirFS("../..").(pfs.EngineFileSystemInterface)
		if err := RunProductionWorker(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

func TestStudioCaptureGuards(t *testing.T) {
	_, h := testSession()
	run(t, h, `kaiju.material.create{preset="glass"};kaiju.material.preview{}`)
	for _, a := range []string{`"variation":"unknown"`, `"revision":"stale"`, `"shots":[]`, `"shots":[{"target":"production"}]`, `"shots":[{}],"columns":3`, `"shots":[{}],"height":999999`, `"id":"stray"`} {
		if _, err := h(t.Context(), "capture", json.RawMessage(`{"target":"studio",`+a+`}`)); err == nil {
			t.Fatalf("accepted %s", a)
		}
	}
}

func TestStudioVulkanSheet(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1")
	}
	studioSDK(t)
	root, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	example, err := os.ReadFile("../../../docs/examples/automation/material.lua")
	if err != nil {
		t.Fatal(err)
	}
	run(t, h, string(example))
	run(t, h, `local m=kaiju.material
 m.current()
 m.patch{edits={{op="set",id="tint",value={1,0,0}},{op="set",id="opacity",value=1}}}
 m.variation{name="Red"}`)
	r, err := h(t.Context(), "capture", json.RawMessage(`{"target":"studio","width":576,"height":192,"columns":3,"shots":[{},{"variation":"Red"},{"rig":"night"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	frames := r.Data.(Args)["frames"].([]Args)
	if len(frames) != 3 || frames[0]["revision"] == frames[1]["revision"] || frames[2]["revision"] != frames[0]["revision"] || frames[1]["rmse"].(float64) < .01 || frames[2]["rmse"].(float64) < .01 {
		t.Fatal(frames)
	}
	img, err := png.Decode(bytes.NewReader(r.PNG))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 576 || img.Bounds().Dy() != 192 {
		t.Fatal(img.Bounds())
	}
	var green, red int
	for y := 0; y < 192; y++ {
		for x := 0; x < 192; x++ {
			r, g, _, _ := img.At(x, y).RGBA()
			if g > r*13/10 && g > 0x4000 {
				green++
			}
			r, g, _, _ = img.At(x+192, y).RGBA()
			if r > g*2 && r > 0x5000 {
				red++
			}
		}
	}
	if green < 300 || red < 300 {
		t.Fatalf("expected turquoise and red material pixels, got %d, %d", green, red)
	}
	run(t, h, `assert(kaiju.material.current().revision=="`+frames[0]["revision"].(string)+`")`)
	files, err := os.ReadDir(root + "/Content")
	if err != nil || len(files) > 0 || len(o.Current.Stage.Entities) > 0 {
		t.Fatalf("capture changed project: %v %v", files, err)
	}
}
