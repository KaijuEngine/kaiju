//go:build editor

package integration_testing

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"

	"kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/systems/visual2d/sprite"
	light "kaijuengine.com/engine_entity_data/engine_entity_data_light2d"
	shape "kaijuengine.com/engine_entity_data/engine_entity_data_shape2d"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/materialbuild"
	"kaijuengine.com/rendering/textures"
)

func init() { tests["sprite-lighting"] = testSpriteLighting }

// Sample the same pixel through emitter and caster changes, preserving
// the receiver's material and descriptor cache between captures.
func testSpriteLighting(h *engine.Host) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	h.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 0, 4}, matrix.Vec3{})
	receiver := h.NewEntity()
	create := func(id string) rendering.Drawing {
		p, err := materialstudio.FromPreset(id)
		must(err)
		data, err := materialbuild.Build(context.Background(), p.Doc, materialbuild.Options{ID: id, IncludeDir: "src/editor/editor_embedded_content/editor_content/renderer/src", Blend: p.Blend})
		must(err)
		mat, err := h.MaterialCache().InstallProgram(data)
		must(err)
		tex, err := h.TextureCache().Texture(assets.TextureSquare, textures.TextureFilterLinear)
		must(err)
		d, err := sprite.NewDrawing(h, &receiver.Transform, tex, visual2d.Quad{Size: matrix.Vec2{4, 4}, UVs: matrix.Vec4{0, 0, 1, 1}}, matrix.ColorWhite(), mat.Id, 7, 0, id)
		must(err)
		if id == "sprite-normal" {
			// A constant tangent-space normal along +X rejects light from -X.
			var buf bytes.Buffer
			pixel := image.NewRGBA(image.Rect(0, 0, 1, 1))
			pixel.SetRGBA(0, 0, color.RGBA{255, 128, 128, 255})
			must(png.Encode(&buf, pixel))
			normal, err := h.TextureCache().Texture(textures.EmbedBaked(buf.Bytes()), textures.TextureFilterLinear)
			must(err)
			d.Material = mat.CreateInstance([]*rendering.Texture{tex, normal})
		}
		h.Drawings.AddDrawing(d)
		return d
	}
	lit, normal := create("sprite-lit"), create("sprite-normal")
	normal.ShaderData.Deactivate()
	settings := light.Light2DEntityData{Color: matrix.ColorGreen(), Kind: "point", Intensity: 1, Radius: 8, Height: 2, Angle: 50, Shadows: true, Layers: "7"}
	var emitter *engine.Entity
	spawn := func(kind string) {
		if emitter != nil {
			emitter.Deactivate()
		}
		emitter = h.NewEntity()
		h.SetEntityId(emitter, engine.EntityId(fmt.Sprintf("test-%d", len(h.EntityIDs()))))
		emitter.Transform.SetPosition(matrix.Vec3{-1, 0, 0})
		if kind == "polygon" {
			shape.ShapeEntityData{Kind: "polygon", Points: "[[0,-1],[2,-1],[2,1],[0,1]]"}.Init(emitter, h)
		}
		d := settings
		d.Kind = kind
		if kind == "global" {
			d.Color = matrix.ColorRed()
		}
		d.Init(emitter, h)
	}
	caster := h.NewEntity()
	h.SetEntityId(caster, "blocker")
	caster.Transform.SetPosition(matrix.Vec3{-.5, 0, 0})
	shape.ShapeEntityData{Kind: "edge", Points: "[[0,-0.13],[0,0.13]]"}.Init(caster, h)
	light.Occluder2DEntityData{Opacity: 1, Layers: "7"}.Init(caster, h)
	caster.Deactivate()
	var samples []color.RGBA
	var capture func(int)
	capture = func(step int) {
		h.RunAfterFrames(8, func() {
			img, err := captureScreenshotImage(h)
			must(err)
			c := img.RGBAAt(img.Bounds().Dx()/2, img.Bounds().Dy()/2)
			samples = append(samples, c)
			fmt.Println("light 2D sample", step, c)
			switch step {
			case 0:
				spawn("global")
			case 1:
				spawn("point")
			case 2:
				caster.Activate()
			case 3:
				settings.Softness = .5
				spawn("point")
			case 4:
				caster.Transform.SetPosition(matrix.Vec3{2, 0, 0})
			case 5:
				spawn("cone")
				emitter.Transform.SetRotation(matrix.Vec3{0, 0, 180})
			case 6:
				emitter.Transform.SetRotation(matrix.Vec3{})
			case 7:
				spawn("polygon")
			case 8:
				emitter.Transform.SetPosition(matrix.Vec3{-4, 0, 0})
			case 9:
				settings.Layers = "-1,8"
				spawn("point")
			case 10:
				settings.Layers = "7"
				spawn("point")
				lit.ShaderData.Deactivate()
				normal.ShaderData.Activate()
			case 11:
				emitter.Transform.SetPosition(matrix.Vec3{1, 0, 0})
			case 12:
				s := samples
				if s[0].G < 120 || s[1].R < 120 || s[1].G > 20 || s[2].G < 100 || s[3].G > 20 || s[4].G <= s[3].G+20 || s[4].G+20 >= s[5].G || s[6].G > 20 || s[7].G < 100 || s[8].G < 100 || s[9].G > 20 || s[10].R < 120 || s[11].G > 20 || s[12].G < 70 {
					panic(fmt.Sprintf("2D light samples %v", samples))
				}
				os.Exit(0)
			}
			capture(step + 1)
		})
	}
	capture(0)
}
