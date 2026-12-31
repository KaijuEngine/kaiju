// Copyright (c) 2015-present Brent Farris. MIT License.

package integration_testing

import (
	"fmt"
	"image"
	"os"
	"slices"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

func init() {
	tests["temporal-specular"] = testTemporalSpecular
	tests["temporal-sparkle"] = testTemporalSparkle
	tests["temporal-static"] = testTemporalStatic
}

// Shallow corrugations put narrow specular ridges next to dark troughs
// on the same surface, so depth rejection cannot separate them.
func temporalRidges(cache *rendering.MeshCache) *rendering.Mesh {
	const nx, ny = 1200, 100
	vertices := make([]rendering.Vertex, 0, (nx+1)*(ny+1))
	indices := make([]uint32, 0, nx*ny*6)
	for j := range ny + 1 {
		for i := range nx + 1 {
			u, v := matrix.Float(i)/nx, matrix.Float(j)/ny
			x, y := (u-.5)*3, (v-.5)*2
			b, c := 9*y+2*x, 13*x-6*y
			a := 210*x + 3*matrix.Sin(b) + 1.5*matrix.Sin(c)
			z := .003 * matrix.Sin(a)
			dx := .003 * matrix.Cos(a) * (210 + 6*matrix.Cos(b) + 19.5*matrix.Cos(c))
			dy := .003 * matrix.Cos(a) * (27*matrix.Cos(b) - 9*matrix.Cos(c))
			// The second joint only deforms the far right of the skinned plate.
			weight := matrix.Clamp((x-1)*2, 0, 1)
			vertices = append(vertices, rendering.Vertex{
				JointIds: matrix.Vec4i{0, 1}, JointWeights: matrix.Vec4{1 - weight, weight},
				Position: matrix.Vec3{x, y, z}, Normal: matrix.Vec3{-dx, -dy, 1}.Normal(),
				UV0: matrix.Vec2{u, 1 - v}, Color: matrix.ColorWhite(),
			})
			if i < nx && j < ny {
				k := uint32(j*(nx+1) + i)
				indices = append(indices, k, k+nx+2, k+nx+1, k, k+1, k+nx+2)
			}
		}
	}
	return cache.Mesh("temporal-ridges", vertices, indices)
}

type ridgeStats struct {
	luma, contrast float64
	bright         int
}

func measureRidges(img *image.RGBA) ridgeStats {
	// Stay inside the metal. Horizontal differences measure contrast
	// across the ridges independently of the sky and silhouette.
	cx, cy := img.Rect.Dx()/2, img.Rect.Dy()/2
	luma := func(x, y int) float64 {
		c := img.RGBAAt(x, y)
		return .2126*float64(c.R) + .7152*float64(c.G) + .0722*float64(c.B)
	}
	var s ridgeStats
	for y := cy - 90; y < cy+90; y++ {
		for x := cx - 160; x < cx+160; x++ {
			l := luma(x, y)
			s.luma += l
			s.contrast += matrix.Abs(l - luma(x+1, y))
			if l > 120 {
				s.bright++
			}
		}
	}
	s.luma /= 320 * 180
	s.contrast /= 320 * 180
	return s
}

func lightTemporalRidges(host *engine.Host) {
	view, _ := host.RenderViews.Default()
	sky := matrix.Vec3One()
	view.SetSkyEnvironment(rendering.SkyEnvironment{Zenith: sky, Horizon: sky, Ground: sky, Exposure: .035})
	lightEntity := engine.NewEntity(host.WorkGroup())
	light := rendering.NewLight(host.Window.GpuInstance.PrimaryDevice(), host.AssetDatabase(), host.MaterialCache(), rendering.LightTypeDirectional)
	light.SetDirection(matrix.Vec3{-.45, -.05, -1}.Normal())
	light.SetIntensity(16)
	light.SetCastsShadows(false)
	host.Lighting().Lights.Add(&lightEntity.Transform, light)
	view.SetTemporalAA(true)
}

func testTemporalSpecular(host *engine.Host) {
	lightTemporalRidges(host)
	d, m := newPBRTestSphereDrawing(host)
	m.VertColors = matrix.Color{1, .61, .17, 1}
	m.MeRoEmAo = matrix.Vec4{1, .24, 0, 1}
	textures := slices.Clone(d.Material.Textures)
	textures[2] = textures[0] // White ORM lets the material supply metallic and roughness.
	d.Material = d.Material.CreateInstance(textures)
	d.Mesh = temporalRidges(host.MeshCache())
	host.Drawings.AddDrawing(d)

	const stop = 24
	pose := func(n int) {
		a := matrix.Float(n-stop)*.004 + .36
		host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{4 * matrix.Sin(a), 0, 4 * matrix.Cos(a)}, matrix.Vec3Zero())
	}
	measure := func(n int) ridgeStats {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		s := measureRidges(img)
		fmt.Printf("Temporal specular frame %d: mean %.2f, bright %d, contrast %.2f\n", n, s.luma, s.bright, s.contrast)
		return s
	}
	var initial, moving, stopped ridgeStats
	var sample func(int)
	sample = func(n int) {
		switch n {
		case 0:
			initial = measure(n)
		case 1:
			// Check the private HDR history seeded at rest before
			// subsequent frames have a chance to replace it.
			if matrix.Abs(measure(n).luma-initial.luma) > .04*initial.luma {
				panic("specular brightness changed on camera start")
			}
		case stop:
			moving = measure(n)
		case stop + 1:
			stopped = measure(n)
			host.RunAfterFrames(9, func() { sample(stop + 10) })
			return
		case stop + 10:
			settled := measure(n)
			// The eight-phase average must soften the single stationary
			// sample. This also catches an inactive temporal pass.
			if stopped.bright < 1000 || stopped.contrast < 40 || settled.contrast > .95*stopped.contrast {
				panic("missing specular ridges or stationary temporal integration")
			}
			if matrix.Abs(moving.luma-stopped.luma) > .05*stopped.luma || moving.bright > stopped.bright*13/10 {
				panic("specular brightness changed on camera stop")
			}
			if matrix.Abs(moving.contrast-settled.contrast) > .1*settled.contrast {
				panic("moving specular detail differs from settled temporal AA")
			}
			os.Exit(0)
		}
		if n < stop {
			pose(n + 1)
		}
		host.RunNextFrame(func() { sample(n + 1) })
	}
	pose(0)
	host.RunAfterFrames(25, func() { sample(0) })
}

// At this distance the specular peaks are narrower than a pixel. Only
// the outer edge of the plate and the separate card can animate.
func skinnedRidges(host *engine.Host) (func(int), func(matrix.Float, matrix.Float)) {
	lightTemporalRidges(host)
	mat, err := host.MaterialCache().Material("pbr_skinned.material")
	if err != nil {
		panic(err)
	}
	add := func(mesh *rendering.Mesh) *shader_data_registry.ShaderDataPbrSkinned {
		d, _ := newPBRTestSphereDrawing(host)
		m := shader_data_registry.Create("pbr_skinned").(*shader_data_registry.ShaderDataPbrSkinned)
		m.VertColors = matrix.Color{1, .61, .17, 1}
		m.MeRoEmAo = matrix.Vec4{1, .24, 0, 1}
		slots := slices.Clone(d.Material.Textures)
		slots[2] = slots[0]
		d.Material = mat.CreateInstance(slots)
		d.Mesh = mesh
		d.ShaderData = m
		host.Drawings.AddDrawing(d)
		return m
	}
	plate := add(temporalRidges(host.MeshCache()))
	quad, idx := rendering.MeshQuadData()
	for i := range quad {
		quad[i].JointWeights = matrix.Vec4{1}
		quad[i].Position = quad[i].Position.Scale(.3).Add(matrix.Vec3{-1.85, 0, 0})
	}
	card := add(host.MeshCache().Mesh("temporal-skinned-card", quad, idx))
	animate := func(cardY, edgeY matrix.Float) {
		a, b := matrix.Mat4Identity(), matrix.Mat4Identity()
		a[13], b[13] = cardY, edgeY
		if !plate.SetSkinPalette([]matrix.Mat4{matrix.Mat4Identity(), b}) || !card.SetSkinPalette([]matrix.Mat4{a}) {
			panic("failed to update ridge palettes")
		}
	}
	pose := func(k int) {
		a := .36 + matrix.Float(k)*.007
		host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{9 * matrix.Sin(a), 0, 9 * matrix.Cos(a)}, matrix.Vec3Zero())
	}
	animate(0, 0)
	return pose, animate
}

const ridgeWidth, ridgeHeight = 96, 64

type ridgeSequence struct {
	sum, square [ridgeWidth * ridgeHeight]float64
	count       int
}

func (s *ridgeSequence) capture(host *engine.Host) *image.RGBA {
	img, err := captureScreenshotImage(host)
	if err != nil {
		panic(err)
	}
	for y := range ridgeHeight {
		for x := range ridgeWidth {
			c := img.RGBAAt((img.Rect.Dx()-ridgeWidth)/2+x, (img.Rect.Dy()-ridgeHeight)/2+y)
			v := .2126*float64(c.R) + .7152*float64(c.G) + .0722*float64(c.B)
			i := x + ridgeWidth*y
			s.sum[i] += v
			s.square[i] += v * v
		}
	}
	s.count++
	return img
}

// Measure variation about each pixel's mean across phases. Measure
// detail on the mean image so random sparkle cannot pass as contrast.
func (s *ridgeSequence) report(label string) (flicker, contrast float64) {
	n := float64(s.count)
	for i, v := range s.sum {
		flicker += max(0, s.square[i]/n-v*v/(n*n))
		if i%ridgeWidth > 0 {
			contrast += matrix.Abs(v-s.sum[i-1]) / n
		}
	}
	flicker = matrix.Sqrt(flicker / float64(len(s.sum)))
	contrast /= float64(len(s.sum))
	fmt.Printf("Temporal %s: RMS %.3f, contrast %.2f\n", label, flicker, contrast)
	return
}

func testTemporalSparkle(host *engine.Host) {
	pose, _ := skinnedRidges(host)
	// 25 frames at the starting pose and 24 moving frames advance the
	// jitter by one phase between identical orbit endpoints.
	const cycle = 49
	var s ridgeSequence
	var step func(int)
	step = func(n int) {
		k := n % cycle
		if k == cycle-1 {
			s.capture(host)
			if s.count == 8 {
				flicker, contrast := s.report("orbit")
				if flicker > 18 || contrast < 46 {
					panic("unstable or blurred moving ridges")
				}
				os.Exit(0)
			}
		}
		pose(max(-24, (k+1)%cycle-(cycle-1)))
		host.RunNextFrame(func() { step(n + 1) })
	}
	pose(-24)
	host.RunAfterFrames(25, func() { step(0) })
}

func testTemporalStatic(host *engine.Host) {
	pose, animate := skinnedRidges(host)
	pose(0)
	names := [...]string{"paused", "separate skeleton", "same skeleton", "paused again"}
	var samples [len(names)]ridgeSequence
	// Check the silhouette on each moving part against the sky. An
	// inactive skeleton or a frozen frame would otherwise look stable.
	var covered, uncovered [len(names)]bool
	var edge []byte
	var step func(int)
	step = func(n int) {
		phase, k := n/48, n%48
		if k >= 32 {
			img := samples[phase].capture(host)
			// The fixed left edge crosses a depth discontinuity. Compare
			// it directly with the paused image, including sky coverage.
			left, ok := projectWorldToImage(host, img, matrix.Vec3{-1.5, 0, 0})
			if !ok {
				panic("missing fixed plate edge")
			}
			x, y := int(left.X()), int(left.Y())
			start := img.PixOffset(x-4, y)
			row := img.Pix[start : start+8*4]
			if edge == nil {
				if img.RGBAAt(x-4, y) == img.RGBAAt(x+3, y) {
					panic("missing fixed depth discontinuity")
				}
				edge = slices.Clone(row)
			} else if !slices.Equal(row, edge) {
				panic("fixed silhouette changed during " + names[phase])
			}
			if phase == 1 || phase == 2 {
				point := matrix.Vec3{-1.85, .15, 0}
				if phase == 2 {
					point = matrix.Vec3{1.35, 1, 0}
				}
				p, ok := projectWorldToImage(host, img, point)
				if !ok {
					panic("missing skinned edge")
				}
				sky := img.RGBAAt(2, 2)
				var count int
				for x := int(p.X()) - 3; x <= int(p.X())+3; x++ {
					if img.RGBAAt(x, int(p.Y())) != sky {
						count++
					}
				}
				covered[phase] = covered[phase] || count >= 5
				uncovered[phase] = uncovered[phase] || count == 0
			}
		}
		if n == 48*len(samples)-1 {
			failed := false
			for i := range samples {
				flicker, contrast := samples[i].report(names[i])
				failed = failed || flicker > 1 || contrast < 60
				if (i == 1 || i == 2) && !(covered[i] && uncovered[i]) {
					panic("missing animation or trailing silhouette on " + names[i])
				}
			}
			if failed {
				panic("static detail changed during skinned animation")
			}
			os.Exit(0)
		}
		var cardY, edgeY matrix.Float
		switch phase {
		case 1:
			cardY = .18 * matrix.Sin(matrix.Float(n)*.23)
		case 2:
			edgeY = .09 * matrix.Sin(matrix.Float(n)*.23)
		}
		animate(cardY, edgeY)
		host.RunNextFrame(func() { step(n + 1) })
	}
	host.RunAfterFrames(25, func() { step(0) })
}
