package integration_testing

import (
	"fmt"
	"image"
	"os"
	"slices"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/textures"
)

func init() { tests["temporal-rigid"] = testTemporalRigid }

// Each row shares one mesh and material. Opposite velocities require distinct
// instance histories. Green marks the whole surface, red only half of it.
// A nearest-filtered interior edge tests whether AA follows the object even
// when there is no depth boundary or camera motion to explain the change.
func testTemporalRigid(host *engine.Host) {
	view, _ := host.RenderViews.Default()
	cam := host.PrimaryCamera()
	cam.SetPositionAndLookAt(matrix.Vec3{0, 0, 4}, matrix.Vec3Zero())
	view.SetSkyEnvironment(rendering.SkyEnvironment{Exposure: .25})
	view.SetTemporalAA(true)
	w, h := host.Window.Width(), host.Window.Height()
	unit := 8 / (matrix.Float(w) * cam.Projection()[0])
	// A fixed second camera shares the motion attachment while the main
	// camera pans. Each must sample its own instance and camera history.
	fixed := cameras.NewStandardCamera(float32(w), float32(h), float32(w), float32(h), matrix.Vec3{0, 0, 4})
	fixed.SetLookAt(matrix.Vec3Zero())
	target, err := host.RenderTargets.Create(rendering.RenderTargetOptions{
		Name: "motion-pane", Width: w, Height: h, Depth: true, ColorFormat: gpu_types.FormatR8g8b8a8Unorm,
	})
	if err != nil {
		panic(err)
	}
	if _, err := host.RenderViews.Create(rendering.RenderViewOptions{
		Name: target.Name(), Target: target, Camera: fixed, LayerMask: rendering.RenderLayerWorld,
		Clear: true, Sky: view.Options().Sky, TemporalAA: true,
	}); err != nil {
		panic(err)
	}
	quad := rendering.NewMeshQuad(host.MeshCache())
	// Inside the ordinary camera reprojection depth tolerance.
	wall := engine.NewEntity(host.WorkGroup())
	wall.Transform.SetPosition(matrix.Vec3{0, 0, -.005})
	wall.Transform.SetScale(matrix.Vec3{32, 32, 1})
	black := shader_data_registry.Create("basic").(*shader_data_registry.ShaderDataStandard)
	black.Color = matrix.ColorBlack()
	addBasicDrawing(host, quad, black, wall)

	// Reveal a stripe as motion starts and another after several steps.
	// Each stripe enters the 3x3 neighborhood of a newly
	// exposed black pixel. Depth tolerance and RGB clamping alone would
	// both accept the old green value. Align the stripes to pixel boundaries.
	angle := matrix.Deg2Rad(matrix.Float(23))
	halfWidth := matrix.Float(h) * min(.14/matrix.Cos(angle), .05/matrix.Sin(angle))
	left := -w/4 - int(halfWidth)
	edges := [...]int{left + 4, left + 21}
	stripeUnit := unit * (4.0025 / 4)
	for _, edge := range edges {
		stripe := engine.NewEntity(host.WorkGroup())
		stripe.Transform.SetPosition(matrix.Vec3{matrix.Float(edge+2) * stripeUnit, matrix.Float(h/4) * stripeUnit, -.0025})
		stripe.Transform.SetScale(matrix.Vec3{4 * stripeUnit, 10 * stripeUnit, 1})
		addBasicDrawing(host, quad, shader_data_registry.Create("basic"), stripe)
	}
	split, err := host.TextureCache().InsertRawLinearTextureWithPriority("motion-split.raw",
		[]byte{255, 255, 0, 255, 0, 255, 0, 255}, 2, 1, textures.TextureFilterNearest, rendering.TextureUploadPriorityHigh)
	if err != nil {
		panic(err)
	}
	basic, err := host.MaterialCache().Material(assets.MaterialDefinitionBasic)
	if err != nil {
		panic(err)
	}
	var cards [4]*matrix.Transform
	for i := range cards {
		d, data := newPBRTestSphereDrawing(host)
		d.Mesh = quad
		if i < 2 {
			d.Material = basic.CreateInstance([]*rendering.Texture{split})
			d.ShaderData = shader_data_registry.Create("basic")
		} else {
			// Emission on a black sky gives the same binary input as Basic.
			slots := slices.Clone(d.Material.Textures)
			slots[3] = split
			d.Material = d.Material.CreateInstance(slots)
			data.MeRoEmAo = matrix.Vec4{0, 1, 1, 1}
		}
		d.Transform.SetScale(matrix.Vec3{matrix.Float(h) * unit * .28, matrix.Float(h) * unit * .1, 1})
		cards[i] = d.Transform
		host.Drawings.AddDrawing(d)
	}

	const (
		translate = 16
		rotate    = translate + 1
		settled   = rotate + 1
	)
	pose := func(n int) {
		frame := min(n, translate)
		pan := matrix.Float(2*max(0, frame-8)) * unit
		cam.SetPositionAndLookAt(matrix.Vec3{pan, 0, 4}, matrix.Vec3{pan, 0, 0})
		for i, t := range cards {
			x := (1 - 2*(i%2)) * (6*frame - w/4)
			y := (1 - 2*(i/2)) * (h / 4)
			t.SetPosition(matrix.Vec3{matrix.Float(x) * unit, matrix.Float(y) * unit, 0})
			angle := matrix.Float(23)
			if n >= rotate {
				angle += 90
			}
			t.SetRotation(matrix.Vec3{0, 0, angle})
		}
	}
	var previous, previousPane *image.RGBA
	measure := func(img, prior *image.RGBA, x, y, dx, r int) (contrast, partial, delta int) {
		lo, hi := 255, 0
		green := int(img.RGBAAt(x, y).G)
		for py := y - r; py < y+r; py++ {
			for px := x - r; px < x+r; px++ {
				v := int(img.RGBAAt(px, py).R)
				lo, hi = min(lo, v), max(hi, v)
				if v > 10 && v < green-15 {
					partial++
				}
				delta += matrix.Abs(v - int(prior.RGBAAt(px-dx, py).R))
			}
		}
		return hi - lo, partial, delta
	}
	editor := false
	var revealed [len(edges)]bool
	var sample func(int)
	sample = func(n int) {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		for i, edge := range edges {
			x, y := w/2+edge, h/2-h/4
			if n == 0 {
				revealed[i] = false
				if c := img.RGBAAt(x-1, y); c.G < 100 || c.B > 10 {
					panic(fmt.Sprintf("expected occluded stripe against green card: %v", c))
				}
			}
			if n <= 7 && !revealed[i] && img.RGBAAt(x+1, y).B > 100 {
				revealed[i] = true
				if g := img.RGBAAt(x-1, y).G; g > 25 {
					panic(fmt.Sprintf("editor=%t frame=%d stripe=%d retained green at revealed wall: %d", editor, n, i, g))
				}
			}
			if n == 7 && !revealed[i] {
				panic("moving card did not reveal stripe")
			}
		}
		for i, t := range cards {
			center, ok := projectWorldToImage(host, img, t.WorldPosition())
			if !ok {
				panic("failed to project moving card")
			}
			x, y := int(center.X()), int(center.Y())
			if n == rotate {
				// The horizontal ends of the old pose reveal the dark wall.
				// Sample before the editor's eight-frame window expires.
				for _, dx := range []int{-h / 12, h / 12} {
					if c := img.RGBAAt(x+dx, y).G; c > 8 {
						panic(fmt.Sprintf("card %d editor=%t left a trail after rotation: %d", i, editor, c))
					}
				}
			}
			if n >= 4 && n <= translate || n == settled {
				r := h / 40
				dx := (1 - 2*(i%2)) * 6
				if n > 8 {
					dx -= 2
				}
				contrast, partial, delta := measure(img, previous, x, y, dx, r)
				if contrast < 90 || partial < r/3 || partial > 12*r {
					panic(fmt.Sprintf("card %d editor=%t frame=%d contrast=%d partial=%d", i, editor, n, contrast, partial))
				}
				if n != settled && n != 9 && delta > 2*r*contrast {
					panic(fmt.Sprintf("card %d editor=%t frame=%d aligned residual %.2f", i, editor, n, float64(delta)/float64(contrast)))
				}
			}
		}
		if n >= 9 && n <= translate {
			pane := captureTemporalPane(host, target)
			if n > 9 {
				x, y, r := w/4+6*n, h/4, h/40
				contrast, _, delta := measure(pane, previousPane, x, y, 6, r)
				if contrast < 90 || delta > 2*r*contrast {
					panic(fmt.Sprintf("fixed pane followed main camera: frame=%d contrast=%d delta=%d", n, contrast, delta))
				}
			}
			previousPane = pane
		}
		previous = img
		if n == settled {
			fmt.Printf("Rigid temporal AA editor=%t: Basic and PBR translation, camera pan, rotation and recovery passed\n", editor)
			if editor {
				os.Exit(0)
			}
			editor = true
			display, _ := rendering.ViewportPreset("production")
			if err := view.SetViewportDisplay(display, rendering.GridXZ, 1); err != nil {
				panic(err)
			}
			view.ResetTemporalHistory()
			pose(0)
			host.RunAfterFrames(32, func() { sample(0) })
			return
		}
		wait := 1
		if n == rotate {
			wait = 32
		}
		pose(n + 1)
		host.RunAfterFrames(wait, func() { sample(n + 1) })
	}
	pose(0)
	host.RunAfterFrames(32, func() { sample(0) })
}
