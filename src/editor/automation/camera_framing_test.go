package automation

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"testing"
)

func TestCameraFramingVulkan(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1")
	}
	studioSDK(t)
	_, project := contentProject(t)
	h := Session("headless", project, Permissions{}).Handler()
	run(t, h, `local s=kaiju.stage.current()
 s:create("cube",{name="Backdrop",scale=vec3(40,40,1)})
 s:create("camera",{name="Main",position=vec3(.021,.019,5),fields={Type=1,ReferenceWidth=160,ReferenceHeight=90,PixelsPerUnit=10,FitMode=5,PixelPerfect=true,IntegerScale=true,SnapCamera=true,SnapSprites=true}})`)
	for _, target := range []string{"production", "geometry"} {
		raw, _ := json.Marshal(Args{"target": target, "camera": "Main", "width": 400, "height": 300, "settle": 0})
		result, err := h(t.Context(), "capture", raw)
		if err != nil {
			t.Fatalf("%s: %v", target, err)
		}
		img, err := png.Decode(bytes.NewReader(result.PNG))
		if err != nil {
			t.Fatal(err)
		}
		for _, xy := range [][2]int{{39, 150}, {40, 150}, {359, 150}, {360, 150}, {200, 59}, {200, 60}, {200, 239}, {200, 240}, {200, 150}} {
			x, y := xy[0], xy[1]
			r, g, b, _ := img.At(x, y).RGBA()
			inside := x >= 40 && y >= 60 && x < 360 && y < 240
			if inside != (r+g+b > 0) {
				t.Errorf("%s: expected inside=%v at (%d,%d), got %d %d %d", target, inside, x, y, r, g, b)
			}
		}
	}
}
