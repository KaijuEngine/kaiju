package automation

import (
	"image"
	"os"
	"testing"

	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

func TestStudioPlaybackSnapshot(t *testing.T) {
	f := StudioFrame{Playing: true, Palette: &authoring.StudioPalette{Pose: authoring.StudioPose{Clip: "Walk", Time: .1}}}
	next := f
	next.Time += 1
	next.Palette = &authoring.StudioPalette{Pose: authoring.StudioPose{Clip: "Walk", Time: .2}}
	if !f.sameStudy(next) {
		t.Fatal("playback invalidated a frozen measurement")
	}
	next.Palette.Pose.Clip = "Run"
	if f.sameStudy(next) {
		t.Fatal("accepted a clip switch")
	}
	next.Palette.Pose.Clip = "Walk"
	f.Playing, next.Playing = false, false
	if f.sameStudy(next) {
		t.Fatal("accepted a paused scrub")
	}
	next.Palette = f.Palette
	f.Frozen, next.Frozen = true, true
	if f.sameStudy(next) {
		t.Fatal("accepted a clock edit")
	}
}

func TestStudioShadowReplay(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1")
	}
	studioSDK(t)
	root, _ := contentProject(t)
	s := ms.State{Doc: materials.StockUnlit(), Blend: "masked", Cutoff: .5}
	f, err := studioFrame(Args{"width": 384, "height": 256, "eye": matrix.Vec3{0, 2, 4}}, ms.Revision(s))
	if err != nil {
		t.Fatal(err)
	}
	f.Fit = true
	f.Lighting = authoring.StudioRigLighting(true)
	f.Board = true
	run := func() StudioResult {
		f.Revision = ms.Revision(s)
		result, err := RunStudioJob(t.Context(), root, s, StudioJob{Frame: f, Points: []image.Point{{X: 192, Y: 128}}})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	solid := run()
	ms.Parameter(&s.Doc, "opacity").Default[0] = 0
	clear := run()
	if !solid.Probes[0].Hit || clear.Probes[0].Hit {
		t.Fatal("cutout and probe disagree")
	}
	// A white sphere only brightens the board where the camera sees it.
	// Look for darkening off its silhouette, on the illuminated checker.
	darker := 0
	for y := 128; y < 256; y++ {
		for x := 0; x < 384; x++ {
			if int(clear.Image.RGBAAt(x, y).R)-int(solid.Image.RGBAAt(x, y).R) > 12 {
				darker++
			}
		}
	}
	if darker < 150 {
		t.Fatalf("expected masked shadow on checker, got %d darker pixels", darker)
	}
}

func TestStudioPoseOptions(t *testing.T) {
	for _, a := range []Args{{"pose": Args{"clip": "Walk", "time": -1}}, {"pose": Args{"stage": true, "clip": "Walk"}}, {"ground": "true"}, {"pose": Args{"typo": 1}}, {"shadows": 1}} {
		if _, err := studioSettingsFor(a, studioSettings{}); err == nil {
			t.Errorf("accepted %v", a)
		}
	}
	f := StudioFrame{Mesh: "sphere"}
	if err := configureStudioFrame(nil, &f, Args{"ground": false, "shadows": true}, materialSession{}); err != nil || f.Board || f.Lighting.Cascades() != 1 || f.Lighting.Validate() != nil {
		t.Fatalf("wrong lighting override %v", err)
	}
}
