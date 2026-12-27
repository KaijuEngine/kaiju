//go:build debug && editor

package integration_testing

import (
	"fmt"
	"image"
	"os"
	"path/filepath"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

func init() { tests["viewport-display"] = testViewportDisplay }

// Test the actual composite against the same scene without editor shaders.
// A cleared world with no mesh must work before the first entity is placed.
func testViewportDisplay(host *engine.Host) {
	out := capturePath("viewport")
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	must(os.MkdirAll(out, 0755))
	base, err := host.MaterialCache().Material(assets.MaterialDefinitionBasic)
	must(err)
	host.Drawings.RequireWorldPass(base)
	view, _ := host.RenderViews.Default()
	view.SetTemporalAA(false)
	p := lighting.Default().Default
	p.OverrideSun, p.Elevation, p.Azimuth = true, 30, 35
	p.Atmosphere.FogDensity, p.Post.Exposure = .03, 2
	must(view.SetLighting(p))
	primary := host.PrimaryCamera()
	primary.SetPositionAndLookAt(matrix.Vec3{4, 4, 8}, matrix.Vec3{0, 1, 0})
	editing := rendering.DefaultViewportDisplay()
	modeling, _ := rendering.ViewportPreset("modeling")
	clean, _ := rendering.ViewportPreset("production")
	set := func(d rendering.ViewportDisplay, plane rendering.GridPlane) {
		must(view.SetViewportDisplay(d, plane, 1))
	}
	frames := make(map[string]*image.RGBA)
	type shot struct {
		name    string
		prepare func()
	}
	shots := []shot{
		{"empty", view.ClearViewportDisplay},
		{"sky", func() { set(editing, rendering.GridXZ) }},
		{"neutral", func() { set(modeling, rendering.GridXZ) }},
		{"lighting", func() { set(modeling.Effective(true), rendering.GridXZ) }},
		{"dim", func() {
			d := editing
			d.Environment.Brightness = .1
			set(d, rendering.GridXZ)
		}},
		{"sunset", func() {
			sunset := p
			sunset.Elevation, sunset.Post.Exposure, sunset.Post.Bloom = 3, 6, .8
			must(view.SetLighting(sunset))
			set(editing, rendering.GridXZ)
		}},
		{"night", func() {
			night := p
			night.Atmosphere.Clock, night.Atmosphere.Hour = true, 0
			must(view.SetLighting(night))
			set(editing, rendering.GridXZ)
		}},
		{"night-clean", view.ClearViewportDisplay},
		{"detail", func() {
			must(view.SetLighting(p))
			primary.SetPositionAndLookAt(matrix.Vec3{.13, .16, .28}, matrix.Vec3{})
			set(editing, rendering.GridXZ)
		}},
		{"distant", func() {
			primary.SetPositionAndLookAt(matrix.Vec3{16000, 2500, 9000}, matrix.Vec3{14000, 0, 6000})
		}},
		{"distant-clean", view.ClearViewportDisplay},
	}
	for _, side := range []struct {
		name    string
		plane   rendering.GridPlane
		pos, up matrix.Vec3
	}{
		{"top", rendering.GridXZ, matrix.Vec3{0, 10, 0}, matrix.Vec3{0, 0, -1}},
		{"front", rendering.GridXY, matrix.Vec3{0, 0, 10}, matrix.Vec3Up()},
		{"side", rendering.GridYZ, matrix.Vec3{10, 0, 0}, matrix.Vec3Up()},
	} {
		shots = append(shots, shot{side.name, func() {
			c := cameras.NewStandardCameraOrthographic(16, 9, 1280, 720, side.pos)
			c.SetLookAtWithUp(matrix.Vec3{}, side.up)
			host.Cameras.Primary.ChangeCamera(c)
			view.SetCamera(c)
			set(modeling, side.plane)
		}})
	}
	shots = append(shots,
		shot{"production", func() {
			primary.SetPositionAndLookAt(matrix.Vec3{4, 4, 8}, matrix.Vec3{0, 1, 0})
			host.Cameras.Primary.ChangeCamera(primary)
			view.SetCamera(primary)
			view.ClearViewportDisplay()
			cube := rendering.NewMeshTexturableCube(host.MeshCache())
			add := func(pos, scale matrix.Vec3, color matrix.Color) {
				draw, data := newPBRTestSphereDrawing(host)
				draw.Mesh = cube
				draw.Transform.SetPosition(pos)
				draw.Transform.SetScale(scale)
				data.VertColors, data.MeRoEmAo = color, matrix.Vec4{0, .7, 0, 1}
				host.Drawings.AddDrawing(draw)
			}
			add(matrix.Vec3{0, -.25, 0}, matrix.Vec3{20, .5, 20}, matrix.Color{.32, .32, .32, 1})
			add(matrix.Vec3{0, 1, 0}, matrix.Vec3{2, 2, 2}, matrix.Color{.16, .37, .72, 1})
		}},
		shot{"grid", func() { set(editing, rendering.GridXZ) }},
		shot{"clean", func() { set(clean, rendering.GridXZ) }},
		shot{"restored", view.ClearViewportDisplay},
		shot{"lens-editing", func() {
			lens := p
			lens.Post.Passes[0], _ = lighting.NewCameraPass("lens", "lensDistortion")
			must(view.SetLighting(lens))
			set(editing, rendering.GridXZ)
		}},
		shot{"lens-production", func() { set(clean, rendering.GridXZ) }},
		shot{"lens-authored", view.ClearViewportDisplay},
	)
	var next func(int)
	next = func(index int) {
		if index == len(shots) {
			checkViewportImages(frames)
			fmt.Println("Viewport display passed")
			os.Exit(0)
		}
		s := shots[index]
		s.prepare()
		host.RunAfterFrames(12, func() {
			img, err := captureScreenshotImage(host)
			must(err)
			must(writeScreenshotImage(img, filepath.Join(out, s.name+".png")))
			frames[s.name] = img
			next(index + 1)
		})
	}
	next(0)
}

func checkViewportImages(frames map[string]*image.RGBA) {
	compare := func(a, b string, same bool) {
		diff := cinematicDelta(frames[a], frames[b])
		fmt.Printf("viewport %s vs %s mean RGB delta %.4f\n", a, b, diff)
		if same && diff > .01 || !same && diff < .15 {
			panic("unexpected viewport comparison: " + a + " and " + b)
		}
	}
	compare("empty", "sky", false)
	compare("sky", "neutral", false)
	compare("sky", "lighting", true)
	compare("sky", "dim", false)
	compare("sky", "sunset", false)
	compare("night", "night-clean", false)
	compare("distant", "distant-clean", false)
	compare("detail", "empty", false)
	compare("production", "clean", true)
	compare("production", "restored", true)
	compare("production", "grid", false)
	compare("grid", "lens-editing", true)
	compare("clean", "lens-production", false)
	compare("lens-production", "lens-authored", true)
	for _, name := range []string{"top", "front", "side"} {
		img := frames[name]
		x, y := img.Rect.Dx()/2, img.Rect.Dy()/2
		if img.RGBAAt(x, y) == img.RGBAAt(x+9, y+9) {
			panic("missing orthographic axes: " + name)
		}
	}
	a, b := frames["production"], frames["grid"]
	w, h := a.Rect.Dx(), a.Rect.Dy()
	// The center is fully covered by the raised cube. The bottom band
	// sees a coplanar floor where the grid should remain visible.
	floor := 0
	for y := range h {
		for x := range w {
			if a.RGBAAt(x, y) == b.RGBAAt(x, y) {
				continue
			}
			if x > w*48/100 && x < w*52/100 && y > h*48/100 && y < h*52/100 {
				panic("grid visible through opaque cube")
			}
			if y > h*9/10 {
				floor++
			}
		}
	}
	if floor < w {
		panic("grid missing from coplanar floor")
	}
}
