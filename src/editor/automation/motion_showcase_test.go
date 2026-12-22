package automation

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"testing"

	pfs "kaijuengine.com/editor/project/project_file_system"
)

// The published contact sheet doubles as a reviewed visual baseline. Check
// each chapter separately so a small change can't hide behind five good shots.
func TestMotionShowcase(t *testing.T) {
	old := pfs.EngineFS
	t.Cleanup(func() { pfs.EngineFS = old })
	pfs.EngineFS.EngineFileSystemInterface = os.DirFS("../..").(pfs.EngineFileSystemInterface)
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	src, err := os.ReadFile("../../../docs/examples/automation/motion-showcase.lua")
	if err != nil {
		t.Fatal(err)
	}
	run(t, h, string(src))
	const sheet = `{"target":"motion","times":[2.5,6.5,10.5,14.5,18.5,22.5],"columns":3,"width":1152,"height":432}`
	result, err := h(t.Context(), "capture", json.RawMessage(sheet))
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("../../../docs/engine/motion-showcase.png")
	if err != nil {
		t.Fatal(err)
	}
	decode := func(data []byte) *image.RGBA {
		t.Helper()
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		rgba, ok := img.(*image.RGBA)
		if !ok || img.Bounds() != image.Rect(0, 0, 1152, 432) {
			t.Fatalf("expected opaque 1152x432 sheet, got %T %v", img, img.Bounds())
		}
		return rgba
	}
	a, b := decode(want), decode(result.PNG)
	for i := range 6 {
		r := image.Rect(0, 0, 384, 216).Add(image.Pt(i%3*384, i/3*216))
		if delta := imageError(a.SubImage(r).(*image.RGBA), b.SubImage(r).(*image.RGBA)); delta > .004 {
			t.Errorf("chapter %d changed (normalized RGBA RMSE %.5f)", i+1, delta)
		}
	}
	for _, bad := range []string{
		`{"target":"motion","times":[]}`, `{"target":"motion","time":1,"times":[1]}`,
		`{"target":"motion","times":[0,-1]}`, `{"target":"motion","times":[0,1],"columns":3}`,
		`{"target":"motion","times":[1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17]}`,
	} {
		if _, err := h(t.Context(), "capture", json.RawMessage(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	run(t, h, "assert(kaiju.motion.inspect().time == 2.5)")
}
