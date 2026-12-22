package integration_testing

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

func init() { tests["motion-showcase"] = integrationTestMotionShowcase }

// Sweep a circular section along the same (2,3) torus knot drawn in Lua.
// The torus normal is perpendicular to the tangent and continuous at the seam.
func showcaseKnot(h *engine.Host) *engine.Entity {
	const steps, sides = 256, 32
	verts := make([]rendering.Vertex, 0, steps*sides)
	ids := make([]uint32, 0, steps*sides*6)
	for i := range steps {
		a := matrix.Deg2Rad(matrix.Float(i) * 360 / steps)
		radial := matrix.Vec3{matrix.Cos(2 * a), matrix.Sin(2 * a), 0}
		z := matrix.Vec3{0, 0, 1}
		r := 2 + matrix.Cos(3*a)
		center := radial.Scale(r).Add(z.Scale(matrix.Sin(3 * a)))
		normal := center.Subtract(radial.Scale(2))
		tangent := z.Cross(radial).Scale(2 * r).Add(radial.Scale(-3 * matrix.Sin(3*a))).Add(z.Scale(3 * matrix.Cos(3*a)))
		across := tangent.Cross(normal).Normal()
		for j := range sides {
			b := matrix.Deg2Rad(matrix.Float(j) * 360 / sides)
			n := normal.Scale(matrix.Cos(b)).Add(across.Scale(matrix.Sin(b)))
			color := matrix.Color{1, float32(.21 + .15*center[2]), .045, 1}
			if j%8 == 0 {
				color = matrix.Color{1, .8, .36, 1}
			}
			verts = append(verts, rendering.Vertex{Position: center.Add(n.Scale(.42)), Normal: n, Color: color})
			k := uint32(i*sides + j)
			l := uint32(i*sides + (j+1)%sides)
			m, o := (k+sides)%(steps*sides), (l+sides)%(steps*sides)
			ids = append(ids, k, l, m, l, o, m)
		}
	}
	e := engine.NewEntity(h.WorkGroup())
	sd := shader_data_registry.Create("basic").(*shader_data_registry.ShaderDataStandard)
	sd.Color = matrix.ColorWhite()
	e.OnDestroy.Add(sd.Destroy)
	mat, err := h.MaterialCache().Material(assets.MaterialDefinitionBasic)
	if err != nil {
		panic(err)
	}
	tex, err := h.TextureCache().Texture(assets.TextureSquare, textures.TextureFilterLinear)
	if err != nil {
		panic(err)
	}
	h.Drawings.AddDrawing(rendering.Drawing{
		Mesh:     h.MeshCache().Mesh("showcase-knot", verts, ids),
		Material: mat.CreateInstance([]*rendering.Texture{tex}), ShaderData: sd,
		Transform: &e.Transform, ViewCuller: &h.Cameras.Primary,
	})
	return e
}

// Render fixed timestamps over a live 3D pass. In the transparent chapter
// compare only opaque UI pixels and check the mesh independently.
func integrationTestMotionShowcase(h *engine.Host) {
	time.AfterFunc(3*time.Minute, func() { panic("motion showcase timeout") })
	const w, ht = 1280, 720
	h.Window.SetSize(w, ht)
	h.SetSwapChainClearColor(matrix.Color{16. / 255, 17. / 255, 22. / 255, 1})
	h.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 0, 9}, matrix.Vec3Zero())
	knot := showcaseKnot(h)
	doc := motionSource("showcase")
	doc["parameters"].(map[string]any)["live"] = 1.0
	c, err := doc.Build()
	if err != nil {
		panic(err)
	}
	c.SetAssets(h.AssetDatabase())
	draw := func(t float64) {
		knot.Transform.SetRotation(matrix.Vec3{28, matrix.Float((t - 16) * 39), 0})
		if err := c.DrawAt(h, t); err != nil {
			panic(err)
		}
	}
	var check func(int)
	check = func(i int) {
		if i == 6 {
			c.Close()
			h.DestroyEntity(knot)
			os.Exit(0)
		}
		t := float64(i*4) + 2.5
		draw(t)
		h.RunAfterFrames(5, func() {
			gpu, err := captureScreenshotImage(h)
			if err != nil {
				panic(err)
			}
			if gpu.Bounds().Dx() != w || gpu.Bounds().Dy() != ht {
				check(i)
				return
			}
			name := fmt.Sprintf("showcase-%d.png", i+1)
			if err := writeScreenshotImage(gpu, filepath.Join(os.Getenv("KAIJU_MOTION_OUTPUT"), name)); err != nil {
				panic(err)
			}
			cpu, err := c.PreviewAt(context.Background(), w, ht, t)
			if err != nil {
				panic(err)
			}
			pixels, bad, mesh := 0, 0, 0
			for j := 0; j < len(cpu.Pix); j += 4 {
				if cpu.Pix[j+3] != 255 {
					if int(gpu.Pix[j])-int(gpu.Pix[j+2]) > 40 {
						mesh++
					}
					continue
				}
				pixels++
				for k := range 3 {
					d := int(cpu.Pix[j+k]) - int(gpu.Pix[j+k])
					if d > 12 || d < -12 {
						bad++
						break
					}
				}
			}
			fmt.Printf("%s: %d of %d opaque pixels differ, %d mesh pixels\n", name, bad, pixels, mesh)
			if bad > w*ht/500 || pixels < 1000 || (i == 4 && mesh < 10000) {
				panic("motion showcase mismatch")
			}
			check(i + 1)
		})
	}
	h.RunAfterFrames(10, func() {
		path := os.Getenv("KAIJU_MOTION_VIDEO")
		if path == "" {
			check(0)
			return
		}
		const fps = 30
		rec, err := startVideoRecording(h, videoRecordingOptions{OutputPath: path, FPS: fps, FrameStride: 1})
		if err != nil {
			panic(err)
		}
		frame := 0
		h.AddAnimationUpdate(func(float64) {
			if frame == int(c.Duration()*fps) {
				if err := h.WaitForRenderThread(); err != nil {
					panic(err)
				}
				if err := rec.Stop(); err != nil {
					panic(err)
				}
				c.Close()
				os.Exit(0)
			}
			draw(float64(frame) / fps)
			frame++
		})
	})
}
