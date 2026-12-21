// Copyright (c) 2015-present Brent Farris. MIT License.

package integration_testing

import (
	"fmt"
	"image"
	"os"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

func init() { tests["textured-scene"] = texturedScene }

// Asymmetric artwork exposes flipped UVs. The odd width also exercises
// row alignment on upload. Each instance tints the same texture differently.
func cratePixels(size int) []byte {
	pixels := make([]byte, size*size*4)
	for y := range size {
		for x := range size {
			u, v := x*128/size, y*128/size
			dx, dy := min(u, 127-u), min(v, 127-v)
			shade := byte(190 + ((u*13 + v*7) % 11))
			diagonal := u - max(64-v, v-64)
			switch {
			case min(dx, dy) < 2:
				shade = 18
			case dx < 12 && dy < 12 && (dx-7)*(dx-7)+(dy-7)*(dy-7) < 7:
				shade = 35
			case min(dx, dy) < 12:
				shade = 245
			case min(dx, dy) < 16:
				shade = 40
			case v >= 99 && v <= 106 && (u+v)%16 < 8:
				shade = 40
			case v >= 23 && v < 29 && u >= 24 && u < 49:
				shade = 245
			case v >= 23 && v < 29 && u >= 52 && u < 64:
				shade = 48
			case v >= 39 && v < 89 && ((u >= 42 && u < 54) || (u >= 54 && u < 91 && diagonal >= 52 && diagonal < 67)):
				shade = 28
			}
			off := (y*size + x) * 4
			copy(pixels[off:], []byte{shade, shade, shade, 255})
		}
	}
	return pixels
}

func texturedScene(host *engine.Host) {
	cam := host.PrimaryCamera()
	cam.SetPosition(matrix.Vec3{3, 2.4, 6})
	cam.SetLookAt(matrix.Vec3Zero())
	cam.SetFOV(35)
	host.SetSwapChainClearColor(matrix.Color{.045, .07, .105, 1})
	const size = 193
	texture, err := host.TextureCache().InsertRawTexture("crate.raw", cratePixels(size), size, size, textures.TextureFilterLinear)
	if err != nil {
		panic(err)
	}
	material, err := host.MaterialCache().Material(assets.MaterialDefinitionUnlit)
	if err != nil {
		panic(err)
	}
	instance := material.CreateInstance([]*rendering.Texture{texture})
	verts, indices, _ := rendering.GeneratedMeshData(rendering.NewMeshTexturableCube)
	for i := range verts {
		v := &verts[i]
		shade := matrix.Float(.8) + v.Normal[1]*.2 - v.Normal[0]*.25
		v.Color = matrix.Color{shade, shade, shade, 1}
	}
	mesh := host.MeshCache().Mesh("crate", verts, indices)
	add := func(pos matrix.Vec3, tint matrix.Color) {
		e := engine.NewEntity(host.WorkGroup())
		e.Transform.SetPosition(pos)
		e.Transform.SetScale(matrix.Vec3{1.45, 1.45, 1.45})
		sd := shader_data_registry.Create("unlit").(*shader_data_registry.ShaderDataUnlit)
		sd.Color = tint
		sd.UVs = matrix.Vec4{0, 0, 1, 1}
		host.Drawings.AddDrawing(rendering.Drawing{Material: instance, Mesh: mesh, ShaderData: sd, Transform: &e.Transform, ViewCuller: &host.Cameras.Primary})
		e.OnDestroy.Add(sd.Destroy)
	}
	add(matrix.Vec3{-.75, -.73, .05}, matrix.Color{.19, .91, .87, 1})
	add(matrix.Vec3{.75, -.73, 0}, matrix.Color{1, .52, .18, 1})
	add(matrix.Vec3{-.45, .73, 0}, matrix.Color{.93, .96, 1, 1})

	timer := time.AfterFunc(30*time.Second, func() { fmt.Println("textured-scene: timed out waiting for presentation"); os.Exit(1) })
	var resized bool
	var check func(*rendering.GPUDevice, engine.RenderFrame)
	check = func(device *rendering.GPUDevice, frame engine.RenderFrame) {
		if resized && (frame.Width != 973 || frame.Height != 613) {
			host.RunAfterRender(check)
			return
		}
		pixels, w, h, err := captureScreenshotPixels(device)
		if err != nil {
			panic(err)
		}
		// Require both light and dark texels on the warm crate. A constant
		// white sample multiplied by tint and face shade must not pass.
		var warm, cool, ink int
		for i := 0; i < len(pixels); i += 4 {
			r, g, b := pixels[i], pixels[i+1], pixels[i+2]
			if r > 90 && r > g && g > b {
				warm++
			}
			if r >= 12 && r <= 30 && g < r && b < g {
				ink++
			}
			if g > 90 && g > r && b > r {
				cool++
			}
		}
		if warm < w*h/100 || cool < w*h/100 || ink < w*h/1000 {
			panic(fmt.Sprintf("missing textured draws: %d warm, %d cool, %d ink", warm, cool, ink))
		}
		if !resized {
			resized = true
			host.RunOnMainThread(func() {
				host.Window.SetSize(973, 613)
				host.RunAfterRender(check)
			})
			return
		}
		img := &image.RGBA{Pix: pixels, Stride: 4 * w, Rect: image.Rect(0, 0, w, h)}
		path := "textured-" + device.Backend() + ".png"
		if err := writeScreenshotImage(img, path); err != nil {
			panic(err)
		}
		fmt.Println("Verified textured scene and resize", device.Backend(), w, h, path)
		timer.Stop()
		host.RunOnMainThread(host.Close)
	}
	host.RunAfterRender(check)
}
