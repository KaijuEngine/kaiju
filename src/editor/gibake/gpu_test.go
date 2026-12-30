package gibake

import (
	"context"
	"errors"
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
	"kaijuengine.com/rendering/virtual_geometry"
	"kaijuengine.com/tinybvh"
)

func gpuTestScene() *Scene {
	scene := new(Scene)
	for i := range 12 {
		m := matrix.Mat4Identity()
		if i%2 != 0 {
			m.Scale(matrix.Vec3{-1, 1, 1})
		}
		m.Translate(matrix.Vec3{matrix.Float(i * 3), 0, 0})
		scene.Instances = append(scene.Instances, Instance{Mesh: "panel", Model: m,
			Vertices: []virtual_geometry.Vertex{{Position: matrix.Vec3{0, 0, 0}}, {Position: matrix.Vec3{1, 0, 0}}, {Position: matrix.Vec3{0, 1, 0}}, {Position: matrix.Vec3{1, 1, 0}}},
			Indices:  []uint32{0, 1, 2, 2, 1, 3}})
	}
	return scene
}

func TestGPUInvalidInput(t *testing.T) {
	ctx := context.Background()
	s := gpuTestScene()
	if _, err := NewGPU(ctx, s, "bad"); err == nil {
		t.Fatal("accepted unknown backend")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := NewGPU(cancelled, s, "compute"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	s.Instances[0].Indices[0] = 1000
	if _, err := NewGPU(ctx, s, "compute"); err == nil {
		t.Fatal("accepted invalid index")
	}
}

func TestGPUProbeSolve(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") == "" {
		t.Skip("set KAIJU_TEST_VULKAN=1")
	}
	s := transportRoom(true)
	s.Lights = []Light{
		{Mode: "mixed", Type: "directional", Direction: matrix.Vec3Down(), Color: matrix.Vec3{.2, .4, .75}, Intensity: 1.5, CastsShadows: true},
		{Mode: "baked", Type: "point", Position: matrix.Vec3{.1, -.7, -.4}, Color: matrix.Vec3{.1, .6, .2}, Intensity: 3, Constant: 1, Quadratic: .1, CastsShadows: true},
	}
	// Force both accepted and rejected hits at the opening.
	source := &s.Instances[len(s.Instances)-1]
	source.Material.Cutoff = .5
	source.Material.Sample = func(i Inputs) Surface {
		if i.Position[0] < 0 {
			return Surface{}
		}
		return Surface{Opacity: 1, Emission: matrix.Vec3{4, 0, 0}}
	}
	points := []matrix.Vec3{{-.22, -.3, .06}, {.53, -.45, .24}, {.17, -1.7, .49}, {-.15, -.7, .52}}
	settings := lighting.BakedGI{Samples: 256, Bounces: 2, Seed: 78}
	ctx := t.Context()
	cpu, err := NewCPU(ctx, s)
	if err != nil {
		t.Fatal(err)
	}
	defer cpu.Close()
	want, err := Solve(ctx, s, cpu, points, settings, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want[0].Visibility[2] != matrix.FloatMax || want[1].Visibility[2] > 2 || want[1].Coefficients[0][0] < .1 {
		t.Fatal("invalid CPU cutout or emission reference")
	}
	for _, mode := range []string{"compute", "hardware"} {
		t.Run(mode, func(t *testing.T) {
			if mode == "hardware" && os.Getenv("KAIJU_TEST_RAY_QUERY") == "" {
				t.Skip("set KAIJU_TEST_RAY_QUERY=1")
			}
			g, err := NewGPU(ctx, s, mode)
			if err != nil {
				t.Fatal(err)
			}
			defer g.Close()
			got, err := Solve(ctx, s, g, points, settings, nil)
			if err != nil {
				t.Fatal(err)
			}
			var delta matrix.Float
			for i, p := range got {
				for j, v := range p.Coefficients {
					delta = max(delta, v.Subtract(want[i].Coefficients[j]).Length())
				}
				for j, v := range p.Visibility {
					if !(matrix.Abs(v-want[i].Visibility[j]) <= .0001) {
						t.Fatalf("visibility %d %d was %g, want %g", i, j, v, want[i].Visibility[j])
					}
				}
			}
			t.Logf("%s %s maximum coefficient error %g", g.Backend(), g.Adapter(), delta)
			if !(delta <= .0001) {
				t.Fatalf("probe coefficient mismatch %g", delta)
			}
		})
	}
}

func TestGPUIntersections(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") == "" {
		t.Skip("set KAIJU_TEST_VULKAN=1")
	}
	s := gpuTestScene()
	ctx := context.Background()
	cpu, err := NewCPU(ctx, s)
	if err != nil {
		t.Fatal(err)
	}
	defer cpu.Close()
	rays := make([]Ray, gpuRayBatch+73)
	for i := range rays {
		obj := s.Instances[i%len(s.Instances)]
		o := obj.Model.TransformPoint(matrix.Vec3{.2, .3, 2})
		rays[i] = Ray{Origin: o, Direction: matrix.Vec3{0, 0, -1}, Limit: 4}
		switch (i / 12) % 4 {
		case 1:
			rays[i].Origin[1] = .95
		case 2:
			rays[i].Limit = 2
		case 3:
			rays[i].Direction = matrix.Vec3{1, 0, 0}
		}
	}
	want := make([]Hit, len(rays))
	if err := cpu.Trace(ctx, rays, want); err != nil {
		t.Fatal(err)
	}
	if want[0].Prim != 0 || want[12].Prim != 1 || want[24].Prim != tinybvh.NoPrimitive {
		t.Fatalf("invalid CPU reference: %v %v %v", want[0], want[12], want[24])
	}
	for _, mode := range []string{"compute", "hardware"} {
		t.Run(mode, func(t *testing.T) {
			if mode == "hardware" && os.Getenv("KAIJU_TEST_RAY_QUERY") == "" {
				t.Skip("set KAIJU_TEST_RAY_QUERY=1")
			}
			g, err := NewGPU(ctx, s, mode)
			if err != nil {
				t.Fatal(err)
			}
			defer g.Close()
			t.Logf("%s %s", g.Backend(), g.Adapter())
			got := make([]Hit, len(rays))
			for _, n := range []int{1, len(rays), 13} {
				if err := g.Trace(ctx, rays[:n], got[:n]); err != nil {
					t.Fatal(err)
				}
				for i, h := range got[:n] {
					w := want[i]
					if h.Prim != w.Prim || h.Instance != w.Instance || matrix.Abs(h.T-w.T) > 1e-5 || matrix.Abs(h.U-w.U) > 1e-5 || matrix.Abs(h.V-w.V) > 1e-5 {
						t.Fatalf("ray %d: got %+v, want %+v", i, h, w)
					}
				}
			}
			canceled, cancel := context.WithCancel(ctx)
			cancel()
			if err := g.Trace(canceled, rays, got); !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
			g.Close()
			if err := g.Trace(ctx, rays, got); err == nil {
				t.Fatal("traced after close")
			}
		})
	}
}

func TestGPUProductionRoom(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") == "" {
		t.Skip("set KAIJU_TEST_VULKAN=1")
	}
	for _, open := range []bool{false, true} {
		s := transportRoom(open)
		opts := lighting.BakedGI{Backend: "cpu", Samples: 64, Bounces: 2, Spacing: 1, MemoryMiB: 1}
		ref, err := Run(t.Context(), s, opts, false, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, mode := range []string{"compute", "hardware"} {
			if mode == "hardware" && os.Getenv("KAIJU_TEST_RAY_QUERY") == "" {
				continue
			}
			opts.Backend = mode
			bake, err := Run(t.Context(), s, opts, false, nil)
			if err != nil {
				t.Fatal(err)
			}
			if bake.Backend != mode || bake.Fingerprint != ref.Fingerprint || bake.Probes != ref.Probes || bake.Bytes != ref.Bytes {
				t.Fatalf("different scene or layout for %s", mode)
			}
			var delta matrix.Float
			for _, point := range []matrix.Vec3{{0, .125, 0}, {0, -1.99, 0}, {.2, -.1, -.25}, {-.7, -.24, .3}} {
				want, c := ref.Field.Sample(point, matrix.Vec3Up())
				got, coverage := bake.Field.Sample(point, matrix.Vec3Up())
				if coverage != c {
					t.Fatalf("different coverage at %v: %v vs %v", point, c, coverage)
				}
				delta = max(delta, got.Subtract(want).Length())
			}
			t.Logf("%s %s open=%t probes=%d field bytes=%d maximum sample error %g", mode, bake.Adapter, open, bake.Probes, bake.Bytes, delta)
			if !(delta <= .01) {
				t.Fatalf("decoded field mismatch %g", delta)
			}
		}
	}
}
