package vfx_workspace

import (
	"testing"

	"kaijuengine.com/editor/authoring/vfxdoc"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

func framingWorkspace(t *testing.T, layers ...vfx.Layer) *Workspace {
	t.Helper()
	data, err := vfx.NewEffect("Frame test", layers...).Encode()
	if err != nil {
		t.Fatal(err)
	}
	model, err := vfxdoc.New(data)
	if err != nil {
		t.Fatal(err)
	}
	w := &Workspace{model: model}
	w.player.setDuration(previewDuration(model.Effect()))
	return w
}

func TestFitEffectUsesVisibleSpritesAndViewport(t *testing.T) {
	l := vfx.Shockwave("Delayed burst")
	l.Offset = matrix.Vec3{6, 3, -2}
	l.Emission.Delay = .5
	l.Appearance = vfx.Appearance{Shape: "glow", Size: []matrix.Float{2}, Color: []string{"#ffffff"}}
	light := vfx.Light("Light")
	light.Offset = matrix.Vec3{100, 0, 0}
	w := framingWorkspace(t, l, light)
	w.origin = matrix.Vec3{2, -1, 10}
	cam := cameras.ToTurntable(cameras.NewStandardCamera(800, 400, 800, 400, matrix.Vec3Zero()))
	w.fitEffect(cam)
	want := w.origin.Add(l.Offset)
	if cam.LookAt().Subtract(want).Length() > .001 {
		t.Fatalf("target %v, want %v", cam.LookAt(), want)
	}
	wide := cam.Zoom()
	cam.ViewportChanged(400, 800)
	w.fitEffect(cam)
	if cam.Zoom() < 1.9*wide {
		t.Fatalf("portrait fit cropped the burst: wide %g, narrow %g", wide, cam.Zoom())
	}
	edge, ok := matrix.Mat4ToScreenSpace(want.Add(matrix.Vec3Right()), cam.View(), cam.Projection(), cam.Viewport())
	if !ok || edge.X() < 340 || edge.X() > 395 {
		t.Fatalf("portrait burst edge %v should be inside the viewport with padding", edge)
	}
}

func TestFitEffectPreservesPlaybackAndMeasuresMotion(t *testing.T) {
	l := vfx.Shockwave("Travel")
	l.Velocity = matrix.Vec3{10, 0, 0}
	l.Lifetime = matrix.Vec2One()
	l.Appearance = vfx.Appearance{Shape: "orb", Size: []matrix.Float{.2}, Color: []string{"#ffffff"}}
	w := framingWorkspace(t, l)
	live := bindPreview(t, &w.player, *w.model.Effect(), true)
	defer w.player.close()
	w.player.seek(.2)
	settle(t, &w.player)
	before := live.Sprites(0)[0]
	tick := w.player.frame
	cam := cameras.ToTurntable(cameras.NewStandardCamera(800, 600, 800, 600, matrix.Vec3Zero()))
	w.fitEffect(cam)
	if cam.LookAt().X() < 4 || cam.LookAt().X() > 5 || cam.Zoom() <= 5 {
		t.Fatalf("travel not framed: target %v zoom %g", cam.LookAt(), cam.Zoom())
	}
	if !w.player.paused || w.player.frame != tick || w.player.target != tick || live.Sprites(0)[0] != before {
		t.Fatal("framing changed the playing effect")
	}
}

func TestFitEffectUsesTransformedBeamAndSolo(t *testing.T) {
	beam := vfx.Beam("Beam")
	beam.Space = "local"
	beam.Offset = matrix.Vec3{2, 0, 0}
	beam.Appearance.Target = matrix.Vec3{6, 0, 0}
	other := vfx.Shockwave("Hidden")
	other.Offset = matrix.Vec3{-100, 0, 0}
	w := framingWorkspace(t, beam, other)
	w.player.filters = []layerFilter{{solo: true}, {}}
	pose := matrix.Mat4Identity()
	pose.Scale(matrix.Vec3{2, 1, 1})
	w.origin = matrix.Vec3{5, 1, -3}
	pose.SetTranslation(w.origin)
	w.player.sourcePose = &pose
	cam := cameras.ToTurntable(cameras.NewStandardCamera(800, 600, 800, 600, matrix.Vec3Zero()))
	w.fitEffect(cam)
	want := pose.TransformPoint(beam.Offset.Add(beam.Appearance.Target.Scale(.5)))
	if cam.LookAt().Subtract(want).Length() > .001 || cam.Zoom() < 7 {
		t.Fatalf("transformed beam not framed: target %v want %v zoom %g", cam.LookAt(), want, cam.Zoom())
	}
}

func TestFitEffectLargePlanUsesAuthoredBounds(t *testing.T) {
	l := vfx.Shockwave("Large burst")
	l.Capacity = 1000000
	l.Offset = matrix.Vec3{-8, 4, 0}
	l.Radius = 15
	w := framingWorkspace(t, l)
	cam := cameras.ToTurntable(cameras.NewStandardCamera(800, 600, 800, 600, matrix.Vec3Zero()))
	w.fitEffect(cam)
	for i := range 64 {
		angle := matrix.Deg2Rad(matrix.Float(i) * 360 / 64)
		p := l.Offset.Add(matrix.Vec3{matrix.Cos(angle), 0, matrix.Sin(angle)}.Scale(l.Radius))
		screen, ok := matrix.Mat4ToScreenSpace(p, cam.View(), cam.Projection(), cam.Viewport())
		if !ok || !cam.Viewport().BoxContains(screen.X(), screen.Y()) {
			t.Fatalf("large emitter point %v projects outside viewport: %v", p, screen)
		}
	}
}

func BenchmarkFitEffect(b *testing.B) {
	for _, preset := range vfx.Library() {
		b.Run(preset.ID, func(b *testing.B) {
			data, err := vfx.PresetSource(preset.ID)
			if err != nil {
				b.Fatal(err)
			}
			model, err := vfxdoc.New(data)
			if err != nil {
				b.Fatal(err)
			}
			w := &Workspace{model: model}
			w.player.setDuration(previewDuration(model.Effect()))
			cam := cameras.ToTurntable(cameras.NewStandardCamera(740, 421, 740, 421, matrix.Vec3Zero()))
			for b.Loop() {
				w.fitEffect(cam)
			}
			b.ReportMetric(float64(cam.Zoom()), "zoom")
			b.ReportMetric(float64(model.Plan().RenderCapacity()), "slots")
		})
	}
}
