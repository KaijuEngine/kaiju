//go:build debug && editor

package integration_testing

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"uuid"

	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/stages"
	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

func init() { tests["streaming-texture"] = testStreamingTexture }

// Alternating strips average to a solid color in the pinned 128px mip.
// A detailed capture therefore requires actual feedback, disk reads, GPU
// region uploads and page-table lookups through a saved Studio material.
func streamingTextureFixture() (string, *authoring.Document, string, string) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	ctx := context.Background()
	root := automationEditorFixture()
	source := image.NewNRGBA(image.Rect(0, 0, 1024, 512))
	for y := range 512 {
		for x := range 1024 {
			c := color.NRGBA{R: 254, A: 255}
			if x%8 >= 4 {
				c = color.NRGBA{G: 254, A: 255}
			}
			source.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	must(png.Encode(&buf, source))
	must(os.WriteFile(filepath.Join(root, "Content", "stripe.png"), buf.Bytes(), 0600))
	d, err := authoring.Open(root, "")
	must(err)
	imported, err := d.ImportAsset(ctx, map[string]any{"source": "Content/stripe.png"})
	must(err)
	texture := imported["id"].(string)
	id := uuid.NewV7().String()
	graph := m.New("Stripe", m.DomainSurface)
	graph.Parameters = []m.Parameter{{ID: "albedo", Type: m.ColorTexture, Asset: texture}, {ID: "linear", Type: m.Sampler}}
	graph.Nodes = []m.Node{{ID: "image", Op: "param", Ref: "albedo"}, {ID: "sampler", Op: "param", Ref: "linear"}, m.Apply("uv", "uv"), m.Apply("stripe", "sample", "image", "sampler", "uv")}
	graph.Outputs = map[string]string{"color": "stripe"}
	ms.Arrange(&graph)
	state := ms.State{Doc: graph, Blend: "opaque", Cutoff: .5, TwoSided: true}
	raw, err := authoring.CookStudio(ctx, state, id)
	must(err)
	must(d.WriteStudio(ctx, "Content/Stripe.material", id, "", raw))
	changed, err := d.Cache.SetVirtualTexture(ctx, d.Files, texture, "srgb")
	must(err)
	if len(changed) != 1 || changed[0] != id {
		panic(fmt.Sprintf("Studio recook %v", changed))
	}
	reopened, _, _, err := d.OpenStudio(id)
	must(err)
	if reopened.Doc.Parameters[0].Asset != texture {
		panic("lost editable texture")
	}
	return root, d, texture, id
}

func testStreamingTexture(h *engine.Host) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	root, d, texture, id := streamingTextureFixture()
	database := h.AssetDatabase().(*editor_embedded_content.EditorContent)
	database.Pfs = d.Files
	database.SetProjectContentIndex(d.Cache.List())
	mat, err := h.MaterialCache().Material(id)
	must(err)
	if len(mat.Textures) != 3 || mat.Textures[0].Width > 128 {
		panic(fmt.Sprintf("missing virtual binding %d", len(mat.Textures)))
	}
	stage := stages.Stage{Entities: []stages.EntityDescription{{Id: "sample", Mesh: "quad", Material: id, Textures: []string{texture}, Scale: matrix.Vec3{3, 1.5, 1}}}}
	scene := stage.Load(h)
	if len(scene.Roots) != 1 {
		panic("streaming fixture load")
	}
	h.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 0, 2}, matrix.Vec3{})
	var retiredLoads int
	var check func(int)
	check = func(frames int) {
		stats := h.TextureCache().StreamingTextureStats()[texture]
		if stats.Error != "" {
			panic(stats.Error)
		}
		if frames < 100 && (stats.Loaded <= retiredLoads+2 || stats.Reading || stats.Pending != 0 || frames < 24) {
			h.RunAfterFrames(4, func() { check(frames + 4) })
			return
		}
		fmt.Printf("SVT %+v\n", stats)
		shot, err := captureScreenshotImage(h)
		must(err)
		must(writeScreenshotImage(shot, "integration_test_streaming_texture.png"))
		if stats.Loaded <= retiredLoads+2 || stats.Dormant {
			panic("no new SVT pages loaded")
		}
		w, height := shot.Bounds().Dx(), shot.Bounds().Dy()
		red, green, crossings := 0, 0, 0
		for y := height / 3; y < 2*height/3; y++ {
			last := 0
			for x := w / 4; x < 3*w/4; x++ {
				c := shot.RGBAAt(x, y)
				sign := 0
				if int(c.R) > int(c.G)+45 {
					red++
					sign = 1
				}
				if int(c.G) > int(c.R)+45 {
					green++
					sign = -1
				}
				if sign != 0 {
					if last*sign < 0 {
						crossings++
					}
					last = sign
				}
			}
		}
		fmt.Println("SVT red, green, stripe transitions", red, green, crossings)
		if red < 500 || green < 500 || crossings < 500 {
			panic("streamed detail missing")
		}
		if retiredLoads == 0 {
			// Turn away long enough to release the atlas and CPU cache.
			// The same instance must refine again using just the feedback
			// header and pinned fallback, without rebinding the material.
			h.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 0, 2}, matrix.Vec3{0, 0, 3})
			h.RunAfterFrames(330, func() {
				idle := h.TextureCache().StreamingTextureStats()[texture]
				fmt.Printf("SVT idle %+v\n", idle)
				if !idle.Dormant || idle.Bytes >= stats.Bytes || idle.Resident != 0 || idle.FeedbackID != stats.FeedbackID {
					panic("unseen stream did not release its page pool")
				}
				retiredLoads = idle.Loaded
				h.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 0, 2}, matrix.Vec3{})
				h.RunAfterFrames(4, func() { check(4) })
			})
			return
		}
		d.Close()
		must(os.RemoveAll(root))
		fmt.Println("streaming-texture passed")
		os.Exit(0)
	}
	h.RunAfterFrames(4, func() { check(4) })
}
