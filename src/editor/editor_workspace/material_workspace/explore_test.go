package material_workspace

import (
	"image"
	"image/color"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/matrix"
	"testing"
)

func TestStrokeVisibility(t *testing.T) {
	sample := func(u matrix.Float) ms.ProbeResult {
		return ms.ProbeResult{Hit: true, Normal: matrix.Vec3Up(), UV: matrix.Vec2{u, .4}}
	}
	samples := []ms.ProbeResult{sample(.1), sample(.12), {}, sample(.13), sample(.9), sample(1.3)}
	v := projectStrokes(samples, ms.Stroke{Radius: .03, Strength: 1, Spacing: .25})
	if len(v) != 3 || len(v[0].Points) != 2 || len(v[1].Points) != 1 || len(v[2].Points) != 1 {
		t.Fatal(v)
	}
	img, err := (ms.PaintMask{Strokes: v}).Rasterize()
	if err != nil || img.GrayAt(128, 102).Y != 0 {
		t.Fatal("paint crossed UV gap", err)
	}
}
func TestDifferenceBoundsAndGalleryOrder(t *testing.T) {
	a := image.NewRGBA(image.Rect(0, 0, 2, 2))
	b := image.NewRGBA(a.Rect)
	for y := range 2 {
		for x := range 2 {
			b.SetRGBA(x, y, color.RGBA{255, 255, 255, 255})
		}
	}
	d, rms := differenceImage(a, b)
	if rms != 1 || d.RGBAAt(1, 1).R != 255 {
		t.Fatal("incorrect RMS", rms)
	}
	if _, rms = differenceImage(a, a); rms != 0 {
		t.Fatal("identical frames diverged")
	}
	rows := branchRows([]ms.Branch{{Name: "A"}, {Name: "B"}, {Name: "C", Parent: "A"}})
	if len(rows) != 3 || rows[1].name != "C" || rows[2].name != "B" {
		t.Fatal(rows)
	}
}
func TestStudyCancellation(t *testing.T) {
	w := new(Workspace)
	called := 0
	w.exploration.gallery.job = &sheetJob{cancel: func() { called++ }}
	w.exploration.sampling, w.exploration.playing = true, true
	w.clearAudition()
	w.clearAudition()
	if called != 1 || w.exploration.sampling || w.exploration.playing || w.exploration.gallery.job != nil {
		t.Fatal("orphaned audition")
	}
}

func TestStudyCurvePlot(t *testing.T) {
	c := ms.DefaultLighting("layer.highlight", "highlight")
	c.Stops[1].Position = .75
	c.Stops[1].Width = .25
	track := lightingTrack(c)
	if track.Sample(.5)[0] != 0 || track.Sample(.625)[0] != .5 || track.Sample(.75)[0] != 1 {
		t.Fatal("plot differs from smoothstop response")
	}
	if img := curvePlot(track, true, .75); img.RGBAAt(10, 120).R != 0 || img.RGBAAt(230, 120).R != 255 {
		t.Fatal("incorrect ramp")
	}
	c.Stops[1].Width = 0
	if lightingTrack(c).Sample(.749)[0] != 0 {
		t.Fatal("hard edge softened")
	}
}

func TestResponseScrubSnapshot(t *testing.T) {
	w := new(Workspace)
	s, err := ms.FromPreset("toon-glass")
	if err != nil {
		t.Fatal(err)
	}
	r, err := ms.ResponsePreset(s, "charge")
	if err != nil {
		t.Fatal(err)
	}
	if err = ms.SetResponse(&s, r); err != nil {
		t.Fatal(err)
	}
	base := ms.Revision(s)
	w.state = s
	w.exploration = explorationState{response: "charge", value: .8, sampling: true}
	want, err := ms.SampleResponse(s, "charge", .8)
	if err != nil || ms.Revision(w.previewSource()) != ms.Revision(want) {
		t.Fatal("snapshot did not sample the playhead", err)
	}
	w.clearAudition()
	if ms.Revision(w.previewSource()) != base {
		t.Fatal("scrubbing changed authored defaults")
	}
}
