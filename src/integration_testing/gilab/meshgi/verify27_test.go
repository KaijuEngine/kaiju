package meshgi

import (
	"math"
	"math/rand/v2"
	"os"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
)

// All probes are actual triangle hits, including triangle id and barycentrics,
// to allow representations that don't use world-space addressing. Misses
// are black and counted, never discarded. Quality failures remain in the
// report, while invalid data makes the run unusable.
func probe27(t *testing.T, op Operator27, h Hit) (vec, int) {
	v, ok := op.Lookup(h)
	for _, x := range v {
		if !(x >= 0 && x < matrix.FloatMax) {
			t.Fatalf("invalid radiance at %+v: %v", h, v)
		}
	}
	if !ok {
		return vec{}, 1
	}
	return v, 0
}

func cavity27(t *testing.T) (*Scene, [2][]Hit) {
	t.Helper()
	m := room(1)
	m.Albedo = vec{.85, .7, .55}
	i := uint32(len(m.Positions))
	m.Positions = append(m.Positions, vec{-3, 0, 2}, vec{3, 0, 2}, vec{-3, 3, 2}, vec{3, 3, 2})
	m.Indices = append(m.Indices, i, i+1, i+2, i+2, i+1, i+3)
	const dx = 6.04
	scene, err := NewScene([]Instance{placed(m, 0), placed(m, dx)})
	if err != nil {
		t.Fatal(err)
	}
	var faces [2][]Hit
	// 108 square metres per cavity, 16 probes per square metre.
	ext := [3]int{24, 12, 16}
	for id := range faces {
		o := vec{scalar(id) * dx, 1.5, 0}
		for k := range 3 {
			a, b := (k+1)%3, (k+2)%3
			for _, sign := range []scalar{-1, 1} {
				for u := range ext[a] {
					for v := range ext[b] {
						d := vec{}
						d[k] = sign * scalar(ext[k]) / 8
						d[a] = scalar(2*u+1-ext[a]) / 8
						d[b] = scalar(2*v+1-ext[b]) / 8
						h, ok := scene.Trace(o, d, 2)
						if !ok || h.Instance != id || h.Normal[k]*sign > -.9999 {
							t.Fatalf("invalid cavity probe %d: %v", id, h)
						}
						faces[id] = append(faces[id], h)
					}
				}
			}
		}
	}
	return scene, faces
}

// In a sealed Lambertian cavity of constant reflectance rho, the full
// hemisphere sees another surface. Each subsequent bounce therefore has
// rho times the previous integrated power. A centered isotropic source
// emits 4*pi*P. Divide by pi to integrate outgoing surface radiance.
// Maximum direct radiance occurs at the nearest face (distance 1.5).
func cavityEnergy27(l Light, rho vec) (integral, upper vec) {
	for k, r := range rho {
		weight := r * r
		for range depth {
			integral[k] += 4 * l.Power[k] * weight
			weight *= r
		}
		upper[k] = integral[k] / (4 * math.Pi * (1.5 - offset) * (1.5 - offset))
	}
	return
}

// Validate the geometry, quadrature and intensity convention independently
// of all transport operators. This must pass before interpreting energy.
func TestCavity27Quadrature(t *testing.T) {
	scene, faces := cavity27(t)
	s := NewSolver(scene, Config{Pages: 1, Width: 1, Height: 1})
	for id, hits := range faces {
		l := Light{Position: vec{scalar(id) * 6.04, 1.5, 0}, Power: vec{9, 8, 7}}
		var measured vec
		for _, h := range hits {
			measured.AddAssign(s.Direct(h, l).Scale(1. / 16))
		}
		expected := l.Power.Multiply(hits[0].Albedo).Scale(4)
		for k, x := range expected {
			if len(hits) != 1728 || matrix.Abs(measured[k]/x-1) > .005 {
				t.Fatalf("room %d direct %v want %v (%d probes)", id, measured, expected, len(hits))
			}
		}
	}
}

func auditCavity27(t *testing.T, mode string) {
	scene, faces := cavity27(t)
	c, _ := pose(0)
	c.Eye = vec{0, 1.45, 1.8}
	l := Light{Position: vec{0, 1.5, 0}, Power: vec{9, 8, 7}}
	op := NewOperator27(mode, scene, DefaultConfig())
	integral, bound := cavityEnergy27(l, faces[0][0].Albedo)
	// Illuminate each side in turn. A method returning black everywhere
	// cannot pass via a false negative in the dark half.
	for lit := range faces {
		l.Position[0] = scalar(lit) * 6.04
		c.Eye[0], c.Target[0] = l.Position[0], l.Position[0]
		for frame := 1; frame <= 40; frame++ {
			// Move the camera after settling to force actual lookup coverage
			// in the dark cavity. Some controls omit off-camera lighting here.
			if frame == 33 {
				c.Eye[0], c.Target[0] = scalar(1-lit)*6.04, scalar(1-lit)*6.04
			}
			op.Update(c, l, Screen{})
			if frame != 1 && frame != 4 && frame != 32 && frame != 40 {
				continue
			}
			var observed vec
			var leak scalar
			missing, darkMissing, nonzero, violations := 0, 0, 0, 0
			for i, h := range faces[lit] {
				value, miss := probe27(t, op, h)
				missing += miss
				observed.AddAssign(value.Scale(1. / 16))
				for k, x := range value {
					if x > bound[k]*(1+1e-5)+1e-6 {
						violations++
					}
				}
				dark, miss := probe27(t, op, faces[1-lit][i])
				darkMissing += miss
				if dark != (vec{}) {
					nonzero++
				}
				leak = max(leak, dark[0], dark[1], dark[2])
			}
			ratio := vec{}
			for k, x := range integral {
				ratio[k] = observed[k] / x
			}
			// mode,lit,frame,N,litMiss,darkMiss,nonzeroDark,maxLeak,
			// boundViolations (channels), observed/expected RGB integrals
			t.Logf("CAVITY27,%s,%d,%d,%d,%d,%d,%d,%.9g,%d,%.7f,%.7f,%.7f",
				mode, lit, frame, len(faces[lit]), missing, darkMissing, nonzero, leak, violations, ratio[0], ratio[1], ratio[2])
		}
	}
}

func wallProbes27(t *testing.T, scene *Scene) [deltaProbeCount]Hit {
	var wall [deltaProbeCount]Hit
	for i := range wall {
		target := wallHit(i)
		h, ok := scene.Trace(target.Position.Add(vec{0, 0, .5}), vec{0, 0, -1}, 1)
		if !ok || h.Instance != 0 || h.Normal[2] < .9999 {
			t.Fatal("invalid back wall probe", i)
		}
		wall[i] = h
	}
	return wall
}

func auditPower27(t *testing.T, mode string, scene *Scene, c Camera, l Light, wall [deltaProbeCount]Hit) {
	// Keep the frame and geometry schedule identical, including a motion
	// in blackout. In a linear solve each output channel scales independently.
	unit, rgb := NewOperator27(mode, scene, DefaultConfig()), NewOperator27(mode, scene, DefaultConfig())
	for step, power := range []vec{{}, {1, 0, 0}, {.25, 2, .5}, {}, {2, 1, 3}} {
		if step == 3 {
			l.Position[0] -= 1.2
		}
		l.Power = vec{1, 1, 1}
		unit.Update(c, l, Screen{})
		l.Power = power
		rgb.Update(c, l, Screen{})
		var worst, black scalar
		lit, coverage := 0, 0
		for _, h := range wall {
			base, a := probe27(t, unit, h)
			v, b := probe27(t, rgb, h)
			if a != b {
				coverage++
			}
			if base != (vec{}) {
				lit++
			}
			for k, x := range v {
				worst = max(worst, matrix.Abs(x-base[k]*power[k]))
				if power[k] == 0 {
					black = max(black, x)
				}
			}
		}
		// mode,step,litUnitSamples,coverageMismatches,maxAbsError,maxZeroChannel
		t.Logf("POWER27,%s,%d,%d,%d,%.9g,%.9g", mode, step, lit, coverage, worst, black)
	}
}

func auditWall27(t *testing.T, mode string, scene *Scene, c Camera, l Light, first, last deltaWall) {
	wall := wallProbes27(t, scene)
	auditPower27(t, mode, scene, c, l, wall)
	op := NewOperator27(mode, scene, DefaultConfig())
	var previous, refPrevious deltaWall
	for _, phase := range []string{"warm", "jump", "return", "away", "back"} {
		cam, light, target := c, l, first
		if phase == "jump" {
			light.Position[0] = -1.7
			target = last
		}
		if phase == "away" {
			cam.Target = vec{3, 1.5, 1.9}
		}
		var samples [32]deltaWall
		var misses [32]int
		for step := range samples {
			op.Update(cam, light, Screen{})
			for j, h := range wall {
				value, miss := probe27(t, op, h)
				samples[step][j] = value
				misses[step] += miss
			}
		}
		// Compare progress along the true change with residual to the solver's
		// own late result. A biased instantaneous response can have zero lag.
		for _, frame := range []int{1, 2, 3, 4, 8, 16, 32} {
			var signal, estimate, absErr, rgbErr, dot, norm, lag, amplitude scalar
			for i, v := range samples[frame-1] {
				ref, old, late := luminance(target[i]), luminance(previous[i]), luminance(samples[31][i])
				signal += ref
				estimate += luminance(v)
				absErr += matrix.Abs(luminance(v) - ref)
				rgbErr += difference(v, target[i])
				d := ref - luminance(refPrevious[i])
				dot += (luminance(v) - old) * d
				norm += d * d
				lag += matrix.Abs(luminance(v) - late)
				amplitude += matrix.Abs(late - old)
			}
			progress, residual := scalar(-1), scalar(-1)
			if norm > 0 && phase != "warm" {
				progress = dot / norm
				if amplitude > 0 {
					residual = lag / amplitude
				}
			}
			// mode,phase,frame,misses,brightnessRatio,normalizedL1,RGB_MAE,
			// changeProjection,lagRelativeToLateChange (-1 when undefined)
			t.Logf("WALL27,%s,%s,%d,%d,%.7f,%.7f,%.9g,%.7f,%.7f", mode, phase, frame, misses[frame-1],
				estimate/signal, absErr/signal, rgbErr/deltaProbeCount, progress, residual)
		}
		previous, refPrevious = samples[31], target
	}
}

// Separate closures using an analytical screen and real black triangles.
// Both cut the room completely in half. Camera and back-wall probes stay
// behind z=0. The source is in front. Any path crossing is invalid.
func closure27(t *testing.T) (*Scene, Instance) {
	panel := &Mesh{Positions: []vec{{-4, -1, 0}, {4, -1, 0}, {4, 4, 0}, {-4, 4, 0}}, Indices: []uint32{0, 1, 2, 0, 2, 3}}
	open := placed(panel, 0)
	open.Transform.Translate(vec{0, 0, 4})
	scene, err := NewScene([]Instance{placed(room(1), 0), open})
	if err != nil {
		t.Fatal(err)
	}
	return scene, open
}

func TestClosure27IndependentPaths(t *testing.T) {
	scene, _ := closure27(t)
	probes := wallProbes27(t, scene)
	s := NewSolver(scene, Config{Pages: 1, Width: 1, Height: 1})
	_, l := pose(0)
	for _, closed := range []bool{false, true} {
		if closed {
			if err := scene.SetTransform(1, matrix.Mat4Identity()); err != nil {
				t.Fatal(err)
			}
		}
		rng := rand.New(rand.NewPCG(27, 0))
		for i, h := range probes {
			var sum vec
			for range 64 {
				sum.AddAssign(walk(s, h, l, rng))
			}
			if (sum == (vec{})) != closed {
				t.Fatalf("closure %t probe %d returned %v", closed, i, sum)
			}
		}
	}
}

func auditClosure27(t *testing.T, mode string) {
	scene, open := closure27(t)
	op := NewOperator27(mode, scene, DefaultConfig())
	wall := wallProbes27(t, scene)
	c, l := pose(0)
	c.Eye, c.Target, c.FovY = vec{0, 1.5, -.1}, vec{0, 1.5, -2}, 85
	for _, phase := range []string{"open", "screen", "unscreen", "geometry", "reopen"} {
		screen := Screen{}
		var err error
		switch phase {
		case "screen":
			screen = Screen{Axis: 2, Width: 8, Low: -1, High: 4}
		case "geometry":
			err = scene.SetTransform(1, matrix.Mat4Identity())
		case "reopen":
			err = scene.SetTransform(1, open.Transform)
		}
		if err != nil {
			t.Fatal(err)
		}
		for frame := 1; frame <= 32; frame++ {
			op.Update(c, l, screen)
			if frame != 1 && frame != 4 && frame != 32 {
				continue
			}
			misses, lit := 0, 0
			var sum, peak scalar
			for _, h := range wall {
				v, miss := probe27(t, op, h)
				misses += miss
				if v != (vec{}) {
					lit++
				}
				sum += luminance(v)
				peak = max(peak, v[0], v[1], v[2])
			}
			// mode,phase,frame,probes,misses,lit,meanLuminance,maxChannel
			t.Logf("CLOSE27,%s,%s,%d,%d,%d,%d,%.9g,%.9g", mode, phase, frame, len(wall), misses, lit, sum/scalar(len(wall)), peak)
		}
	}
}

func TestOperator27Audit(t *testing.T) {
	if os.Getenv("KAIJU_GI_27") != "1" {
		t.Skip("set KAIJU_GI_27=1 for independent transport qualification")
	}
	modes := os.Getenv("KAIJU_GI_27_MODES")
	if modes == "" {
		modes = "energy,differential,indexed,sparsefull,sparse,compressed,preview,full,hybrid,fine,cascade,residual"
	}
	scene, _ := makeRooms(t, 1, 1)
	c, l := pose(0)
	jump := l
	jump.Position[0] = -1.7
	a, base, noiseA := wallReference(t, scene, l)
	b, moved, noiseB := wallReference(t, scene, jump)
	t.Logf("REF27,%d,%.9g,%.9g,%.9g,%.9g", deltaProbeCount, base, noiseA, moved, noiseB)
	for _, mode := range strings.Split(modes, ",") {
		mode = strings.TrimSpace(mode)
		auditWall27(t, mode, scene, c, l, a, b)
		auditCavity27(t, mode)
		auditClosure27(t, mode)
	}
}
