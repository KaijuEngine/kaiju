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

func init() {
	tests["temporal-rigid"] = func(host *engine.Host) { testTemporalCards(host, "Rigid") }
	tests["temporal-skeletal"] = func(host *engine.Host) { testTemporalCards(host, "Skeletal and rigid") }
	tests["temporal-deforming"] = func(host *engine.Host) { testTemporalCards(host, "Deforming") }
	tests["temporal-gpu-displacement"] = func(host *engine.Host) { testTemporalCards(host, "GPU displacement") }
	tests["temporal-native-displacement"] = func(host *engine.Host) { testTemporalCards(host, "Native displacement") }
}

// Both halves of the mesh start at the same bind position. They move in
// opposite directions under the same two joints, so neither the instance
// model nor any one joint gives the correct motion for either half.
func newTemporalSkeletons(host *engine.Host, split *rendering.Texture) ([4]*matrix.Transform, func()) {
	verts, indices := rendering.MeshQuadData()
	n := len(verts)
	verts = append(verts, verts...)
	indices = slices.Clone(indices)
	for _, index := range indices {
		indices = append(indices, index+uint32(n))
	}
	for i := range verts {
		verts[i].JointIds = matrix.Vec4i{0, 1}
		verts[i].JointWeights = matrix.Vec4{.75, .25}
		if i >= n {
			verts[i].JointWeights = matrix.Vec4{.25, .75}
		}
	}
	mesh := host.MeshCache().Mesh("temporal-weighted-cards", verts, indices)
	// Keep both model transforms fixed. Basic exercises live bones and
	// PBR supplies the equivalent world-space palette directly.
	draw := func(name string, slot int) rendering.DrawInstance {
		mat, err := host.MaterialCache().Material(name + ".material")
		if err != nil {
			panic(err)
		}
		slots := slices.Clone(mat.Textures)
		slots[slot] = split
		data := shader_data_registry.Create(name)
		entity := engine.NewEntity(host.WorkGroup())
		// World-space joint matrices must not be transformed by the model twice.
		entity.Transform.SetPosition(matrix.Vec3{.25, 0, .125})
		host.Drawings.AddDrawing(rendering.Drawing{
			Material: mat.CreateInstance(slots), Mesh: mesh, ShaderData: data,
			Transform: &entity.Transform, ViewCuller: &host.Cameras.Primary,
		})
		return data
	}
	basic := draw("basic_skinned", 0).SkinningHeader()
	basic.CreateBones([]int32{0, 1})
	pbr := draw("pbr_skinned", 3).(*shader_data_registry.ShaderDataPbrSkinned)
	pbr.VertColors = matrix.ColorRed()
	pbr.MeRoEmAo = matrix.Vec4{0, 1, 1, 1}
	var joints [4]*matrix.Transform
	for i := range 2 {
		bone := basic.BoneByIndex(i)
		bone.Skin = matrix.Mat4Identity()
		bone.Transform.SetupRawTransform()
		joints[i] = &bone.Transform
		joints[i+2] = new(matrix.Transform)
		joints[i+2].SetupRawTransform()
	}
	return joints, func() {
		if !pbr.SetSkinPalette([]matrix.Mat4{joints[2].WorldMatrix(), joints[3].WorldMatrix()}) {
			panic("failed to update PBR temporal test palette")
		}
	}
}

// The same dynamic vertex buffer is drawn as Basic above and masked PBR
// below. Two leaves of that mesh move in opposite directions under fixed
// model matrices. A third, stretching panel combines a moving model with
// ordinary device-local vertex uploads. No bone matrices are involved.
func newTemporalDeformingCards(host *engine.Host, split *rendering.Texture) ([]*matrix.Transform, func()) {
	quad, indices := rendering.MeshQuadData()
	leaves := append(slices.Clone(quad), quad...)
	pair := slices.Clone(indices)
	for _, index := range indices {
		pair = append(pair, index+uint32(len(quad)))
	}
	cache := host.MeshCache()
	mesh := cache.DynamicMesh("temporal-leaves", leaves, pair)
	basic, err := host.MaterialCache().Material(assets.MaterialDefinitionBasic)
	if err != nil {
		panic(err)
	}
	upper := engine.NewEntity(host.WorkGroup())
	host.Drawings.AddDrawing(rendering.Drawing{
		Material: basic.CreateInstance([]*rendering.Texture{split}), Mesh: mesh,
		ShaderData: shader_data_registry.Create("basic"), Transform: &upper.Transform, ViewCuller: &host.Cameras.Primary,
	})
	masked, err := host.MaterialCache().Material("pbr_masked.material")
	if err != nil {
		panic(err)
	}
	// A slit on the right exposes the wall behind the leaf. The emissive
	// texture has solid green here, so any filled-in hole is measurable.
	pixels := make([]byte, 16*4)
	for x := range 16 {
		if x < 11 || x >= 14 {
			pixels[4*x+3] = 255
		}
	}
	mask, err := host.TextureCache().InsertRawLinearTextureWithPriority("temporal-slit.raw",
		pixels, 16, 1, textures.TextureFilterNearest, rendering.TextureUploadPriorityHigh)
	if err != nil {
		panic(err)
	}
	lower, leafData := newPBRTestSphereDrawing(host)
	slots := slices.Clone(lower.Material.Textures)
	slots[0], slots[3] = mask, split
	lower.Material, lower.Mesh = masked.CreateInstance(slots), mesh
	leafData.MeRoEmAo = matrix.Vec4{0, 1, 1, 1}
	host.Drawings.AddDrawing(lower)

	panel, panelData := newPBRTestSphereDrawing(host)
	slots = slices.Clone(panel.Material.Textures)
	slots[3] = split
	panel.Material = panel.Material.CreateInstance(slots)
	// A subdivided panel ripples locally and crosses the 64 KiB Vulkan
	// update boundary. Its center probes sample the second upload chunk.
	const side = 40
	rest := make([]rendering.Vertex, (side+1)*(side+1))
	triangles := make([]uint32, 0, side*side*6)
	for y := range side + 1 {
		for x := range side + 1 {
			u, v := matrix.Float(x)/side, matrix.Float(y)/side
			at := uint32(y*(side+1) + x)
			rest[at] = quad[0]
			rest[at].Position = matrix.Vec3{u - .5, v - .5, 0}
			rest[at].UV0 = matrix.Vec2{u, 1 - v}
			if x < side && y < side {
				top := at + side + 1
				triangles = append(triangles, at, top+1, top, at, at+1, top+1)
			}
		}
	}
	panel.Mesh = cache.Mesh("temporal-panel", rest, triangles)
	panelData.MeRoEmAo = matrix.Vec4{0, 1, 1, 1}
	host.Drawings.AddDrawing(panel)

	// These transforms describe the desired screen probes. Bake their
	// motion into local vertices before each render, exactly once per mesh.
	cards := make([]*matrix.Transform, 5)
	for i := range cards {
		cards[i] = new(matrix.Transform)
		cards[i].SetupRawTransform()
	}
	cloth := slices.Clone(rest)
	return cards, func() {
		offset := matrix.Vec3{0, cards[0].Position().Y(), 0}
		upper.Transform.SetPosition(offset)
		lower.Transform.SetPosition(offset.Negative())
		for i := range 2 {
			m := cards[i].WorldMatrix()
			for j, v := range quad {
				leaves[i*len(quad)+j].Position = m.TransformPoint(v.Position).Subtract(offset)
			}
		}
		cache.UpdateMeshVertices(mesh.Key(), leaves)
		center := cards[4].Position()
		panel.Transform.SetPosition(center.Scale(.5))
		m := cards[4].WorldMatrix()
		for i, v := range rest {
			p := v.Position
			p[1] += p[0] * p[0] * matrix.Sin(10*p[0]+center.X()*6)
			p[0] *= 1 + .2*matrix.Sin(center.X()*5)
			cloth[i].Position = m.TransformPoint(p).Subtract(panel.Transform.Position())
		}
		cache.UpdateMeshVertices(panel.Mesh.Key(), cloth)
	}
}

// Each row shares one mesh and material. Opposite velocities require distinct
// instance histories. Green marks the whole surface, red only half of it.
// A nearest-filtered interior edge tests whether AA follows the object even
// when there is no depth boundary or camera motion to explain the change.
func testTemporalCards(host *engine.Host, kind string) {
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
	paneView, err := host.RenderViews.Create(rendering.RenderViewOptions{
		Name: target.Name(), Target: target, Camera: fixed, LayerMask: rendering.RenderLayerWorld,
		Clear: true, Sky: view.Options().Sky, TemporalAA: true,
	})
	if err != nil {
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
	cards := make([]*matrix.Transform, 4)
	var updateGeometry func()
	var updateShader func(frame int)
	paneStep := 6
	skeletal := kind == "Skeletal and rigid"
	if kind == "Native displacement" {
		paneStep = 9
		cards, updateShader = newTemporalNativeCards(host, split, unit, view, paneView)
	} else if kind == "GPU displacement" {
		paneStep = 9 // The second view advances its own shader clock 50% faster.
		cards, updateShader = newTemporalDisplacedCards(host, unit, view, paneView)
	} else if kind == "Deforming" {
		cards, updateGeometry = newTemporalDeformingCards(host, split)
	} else if skeletal {
		joints, update := newTemporalSkeletons(host, split)
		updateGeometry = update
		// A rigid card in the middle row must keep its own motion when
		// both pipelines render into the same velocity attachment.
		entity := engine.NewEntity(host.WorkGroup())
		host.Drawings.AddDrawing(rendering.Drawing{
			Material: basic.CreateInstance([]*rendering.Texture{split}),
			Mesh:     quad, ShaderData: shader_data_registry.Create("basic"),
			Transform: &entity.Transform, ViewCuller: &host.Cameras.Primary,
		})
		cards = append(joints[:], &entity.Transform)
	} else {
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
			cards[i] = d.Transform
			host.Drawings.AddDrawing(d)
		}
	}
	for _, t := range cards {
		t.SetScale(matrix.Vec3{matrix.Float(h) * unit * .28, matrix.Float(h) * unit * .1, 1})
	}

	const (
		translate = 16
		rotate    = translate + 1
		settled   = rotate + 1
	)
	centers := make([]matrix.Vec3, len(cards))
	pose := func(n int) {
		frame := min(n, translate)
		pan := matrix.Float(2*max(0, frame-8)) * unit
		cam.SetPositionAndLookAt(matrix.Vec3{pan, 0, 4}, matrix.Vec3{pan, 0, 0})
		for i, t := range cards {
			x := (1 - 2*(i%2)) * (6*frame - w/4)
			y := (1 - 2*(i/2)) * (h / 4)
			if i == 4 {
				x, y = 6*(frame-8), 0
			}
			centers[i] = matrix.Vec3{matrix.Float(x) * unit, matrix.Float(y) * unit, 0}
			pos := centers[i]
			if skeletal && i < 4 {
				// The 75/25 blend of opposite joint offsets halves their travel.
				pos[0] *= 2
			}
			t.SetPosition(pos)
			angle := matrix.Float(23)
			if n >= rotate {
				angle += 90
			}
			t.SetRotation(matrix.Vec3{0, 0, angle})
		}
		if updateGeometry != nil {
			updateGeometry()
		}
		if updateShader != nil {
			updateShader(frame)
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
		for i, pos := range centers {
			center, ok := projectWorldToImage(host, img, pos)
			if !ok {
				panic("failed to project moving card")
			}
			x, y := int(center.X()), int(center.Y())
			if kind == "Deforming" && (i == 2 || i == 3) && n != rotate {
				// The center of the slit is at U=12.5/16. The nearby
				// solid sample ensures the entire leaf didn't disappear.
				for _, u := range []matrix.Float{.25, 12.5 / 16} {
					pt := cards[i].WorldMatrix().TransformPoint(matrix.Vec3{u - .5, 0, 0})
					s, ok := projectWorldToImage(host, img, pt)
					g := img.RGBAAt(int(s.X()), int(s.Y())).G
					if !ok || (u < .5 && g < 90) || (u > .5 && g > 10) {
						panic(fmt.Sprintf("masked leaf %d editor=%t frame=%d at U=%v green=%d", i, editor, n, u, g))
					}
				}
			}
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
				x, y, r := w/4+paneStep*n, h/4, h/40
				contrast, _, delta := measure(pane, previousPane, x, y, paneStep, r)
				if contrast < 90 || delta > 2*r*contrast {
					panic(fmt.Sprintf("fixed pane followed main camera: frame=%d contrast=%d delta=%d", n, contrast, delta))
				}
			}
			previousPane = pane
		}
		previous = img
		if n == settled {
			fmt.Printf("%s temporal AA editor=%t: translation, camera pan, rotation and recovery passed\n", kind, editor)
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
