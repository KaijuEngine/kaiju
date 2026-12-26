// Copyright (c) 2015-present Brent Farris. MIT License.
package patches

import (
	"math"
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/offscreen"
	"kaijuengine.com/tinybvh"
)

func room() []Face {
	var faces []Face
	rect := func(a, u, v, albedo matrix.Vec3) {
		b, c, d := a.Add(u), a.Add(u).Add(v), a.Add(v)
		faces = append(faces, Face{Points: [3]matrix.Vec3{a, b, c}, Diffuse: albedo}, Face{Points: [3]matrix.Vec3{a, c, d}, Diffuse: albedo})
	}
	rect(matrix.Vec3{-2, 0, 2}, matrix.Vec3{4, 0, 0}, matrix.Vec3{0, 0, -4}, matrix.Vec3{.8, .05, .02})
	rect(matrix.Vec3{-2, 0, -2}, matrix.Vec3{4, 0, 0}, matrix.Vec3{0, 3, 0}, matrix.Vec3One())
	rect(matrix.Vec3{-2, 0, -2}, matrix.Vec3{0, 3, 0}, matrix.Vec3{0, 0, 4}, matrix.Vec3One())
	return faces
}

func TestProjectedGrid(t *testing.T) {
	g, err := New(room(), .25, 4, 1)
	if err != nil {
		t.Fatal(err)
	}
	if g.Words[1] != 16*(16+12+12) || g.Words[3] != 3 {
		t.Fatal(g.Words[:24])
	}
	if _, err := New(room(), .001, 4, 1); err == nil {
		t.Fatal("unbounded grid")
	}
	if _, err := New(room(), matrix.NaN(), 4, 1); err == nil {
		t.Fatal("NaN step")
	}
}

func TestDeviceRays(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("requires Vulkan")
	}
	faces := room()
	var vertices []matrix.Vec3
	for _, f := range faces {
		vertices = append(vertices, f.Points[:]...)
	}
	tree, err := tinybvh.New(vertices, nil, tinybvh.Options{LeafSize: 1})
	if err != nil {
		t.Fatal(err)
	}
	g, err := New(faces, .25, 4, 1)
	if err != nil {
		t.Fatal(err)
	}
	w := g.Words
	w[23] = uint32(len(w))
	var rays []tinybvh.Ray
	for i := -4; i <= 4; i++ {
		for j := -4; j <= 4; j++ {
			for k := -4; k <= 4; k++ {
				if i == 0 && j == 0 && k == 0 {
					continue
				}
				r := tinybvh.Ray{Origin: matrix.Vec3{.137, .831, -.323}, Direction: matrix.Vec3{matrix.Float(i), matrix.Float(j), matrix.Float(k)}.Normal(), Limit: 100}
				if hit, ok := tree.Intersect(r); ok && min(hit.U, hit.V, 1-hit.U-hit.V) < .002 {
					continue
				}
				rays = append(rays, r)
				a := len(w)
				w = append(w, make([]uint32, 8)...)
				put(w[a:], r.Origin)
				put(w[a+3:], r.Direction)
				w[a+6] = bits(r.Limit)
			}
		}
	}
	push := Sun(matrix.Vec3Up(), matrix.Vec3One())
	push[3] = uint32(len(rays))
	pass := offscreen.Pass{SPIRV: Shader, GroupsX: (push[3] + 63) / 64, GroupsY: 1}
	if err := offscreen.RunBindingsPushedWords([]offscreen.Pass{pass}, [][]uint32{w}, push[:]); err != nil {
		t.Fatal(err)
	}
	hits := 0
	var maxDelta matrix.Float
	for i, r := range rays {
		at := int(w[23]) + 8*i
		id, d := w[at+7], matrix.Float(math.Float32frombits(w[at+6]))
		h, ok := tree.Intersect(r)
		if !ok {
			if id != tinybvh.NoPrimitive || d != r.Limit {
				t.Fatalf("false hit %d %v", i, id)
			}
			continue
		}
		hits++
		delta := matrix.Abs(d - h.T)
		if id != h.Prim || !(delta < 1e-5) {
			t.Fatalf("ray %d: GPU %v at %g, CPU %+v", i, id, d, h)
		}
		maxDelta = max(maxDelta, delta)
	}
	if hits == 0 || hits == len(rays) {
		t.Fatal("need hits and misses")
	}
	t.Logf("hits %d misses %d max distance delta %.8g nodes+references %d B build %v grid %d B", hits, len(rays)-hits, maxDelta, g.BVHBytes, g.BuildTime, len(g.Words)*4)
}

func TestMobileTraversal(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("requires Vulkan")
	}
	g, err := New(room(), .25, 2, 1)
	if err != nil {
		t.Fatal(err)
	}
	// Leave an incomplete final workgroup and check the untouched tail too.
	g.Words[1] -= 3
	run := func(shader []byte, sitesPerGroup uint32) []uint32 {
		w := append([]uint32(nil), g.Words...)
		pass := offscreen.Pass{SPIRV: shader, GroupsX: (w[1] + sitesPerGroup - 1) / sitesPerGroup, GroupsY: 1}
		var passes []offscreen.Pass
		var pushes []uint32
		sun := Sun(matrix.Vec3Up(), matrix.Vec3One())
		for i := range 11 {
			sun[7] = 0
			if i == 3 {
				sun[7] = 1
			}
			passes = append(passes, pass)
			pushes = append(pushes, sun[:]...)
		}
		if err := offscreen.RunBindingsPushedWords(passes, [][]uint32{w}, pushes); err != nil {
			t.Fatal(err)
		}
		return w
	}
	want := run(Shader, 64)
	for name, got := range map[string][]uint32{"serial": run(MobileShader, 64), "pair": run(PairShader, 32)} {
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%s traversal word %d = %x, want %x", name, i, got[i], want[i])
			}
		}
	}
	for i := range int(g.Words[1]) {
		if count := want[int(g.Words[19])+10*i+9]; count != 8 {
			t.Fatalf("site %d has %d samples of history", i, count)
		}
	}
	for i := int(g.Words[19] + g.Words[1]*10); i < len(want); i++ {
		if want[i] != g.Words[i] {
			t.Fatalf("padding lane modified word %d", i)
		}
	}
}

func TestDeviceBounce(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("requires Vulkan")
	}
	for _, variant := range []string{"red", "blue", "blocked", "dark"} {
		faces := room()
		if variant == "blue" {
			for i := 0; i < 2; i++ {
				faces[i].Diffuse = matrix.Vec3{.02, .05, .8}
			}
		}
		if variant == "blocked" {
			for _, f := range faces[:2] {
				for i := range f.Points {
					f.Points[i][1] = 4
				}
				faces = append(faces, f)
			}
		}
		g, err := New(faces, .25, 4, 1)
		if err != nil {
			t.Fatal(err)
		}
		w := g.Words
		var passes []offscreen.Pass
		var pushes []uint32
		sun := Sun(matrix.Vec3Up(), matrix.Vec3One())
		for i := 0; i < 16; i++ {
			if variant == "dark" && i == 15 {
				sun = [8]uint32{7: 1}
			}
			passes = append(passes, offscreen.Pass{SPIRV: Shader, GroupsX: (w[1] + 63) / 64, GroupsY: 1})
			pushes = append(pushes, sun[:]...)
		}
		if err := offscreen.RunBindingsPushedWords(passes, [][]uint32{w}, pushes); err != nil {
			t.Fatal(err)
		}
		var wall matrix.Vec3
		for i := int(w[19]); i < len(w); i += 10 {
			if w[i+5] != bits(1) {
				continue
			}
			for j := range wall {
				wall[j] += matrix.Float(math.Float32frombits(w[i+6+j])) / 192
			}
			if w[i+9] != 16 && !(variant == "dark" && w[i+9] == 1) {
				t.Fatal("unexpected history length", w[i+9])
			}
		}
		t.Log(variant, wall)
		switch variant {
		case "red":
			if !(wall[0] > .01 && wall[0] > 10*wall[2]) {
				t.Fatal(wall)
			}
		case "blue":
			if !(wall[2] > .01 && wall[2] > 10*wall[0]) {
				t.Fatal(wall)
			}
		default:
			if wall != matrix.Vec3Zero() {
				t.Fatal(wall)
			}
		}
	}
}
