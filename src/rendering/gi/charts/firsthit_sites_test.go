// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/rendering/offscreen"
	"kaijuengine.com/tinybvh"
	"math"
	"os"
	"os/exec"
	"testing"
)

func siteShader(t *testing.T, name string) []byte {
	t.Helper()
	cmd := exec.Command("glslc", "-O", "../../../editor/editor_embedded_content/editor_content/renderer/src/"+name+".comp", "-o", "-")
	b, e := cmd.Output()
	if e != nil {
		if s, ok := e.(*exec.ExitError); ok {
			t.Log(string(s.Stderr))
		}
		t.Fatal(e)
	}
	return b
}

func TestSiteGPU(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || os.Getenv("KAIJU_TEST_VULKAN") != "1" || matrix.FloatBits != 32 {
		t.Skip("requires chartcheck and Vulkan")
	}
	code := siteShader(t, "firsthit_sites")
	for _, f := range []struct {
		name string
		peak int
	}{{"gallery", 11}, {"textured", 357}, {"nocturne", 16}} {
		t.Run(f.name, func(t *testing.T) {
			parts := visibleParts(t, dir, f.name)
			faces, d := visibleDonors(t, dir, f.name, parts)
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			g, err := PackGuards(parts, l)
			if err != nil {
				t.Fatal(err)
			}
			r := newVisibleRaster(t, parts, l)
			s := newVisibleSupport(t, parts, l)
			v, prefix, err := firsthit.PrepareVisible(faces, firstMaterials(d), g, visibleWidth, visibleHeight, 256)
			if err != nil {
				t.Fatal(err)
			}
			for _, tick := range []int{12, f.peak} {
				camera := visibleTourView(f.name, tick)
				r.project(t, camera)
				_, view, proj := visibleCamera(f.name, tick)
				if err = v.Update(view, proj, nil, 8); err != nil {
					t.Fatal(err)
				}
				data := make([]uint32, v.Size)
				copy(data, prefix)
				copy(data, v.Header[:])
				copy(data[v.CameraOffset:], v.Camera[:])
				copy(data[v.Owners:], r.owner)
				pass := offscreen.Pass{SPIRV: code, GroupsX: (visibleWidth + 15) / 16, GroupsY: (visibleHeight + 15) / 16}
				if err = offscreen.RunResidentSequence([]offscreen.Pass{pass}, data, nil, 0); err != nil {
					t.Fatal(err)
				}
				if data[14] != 0 || data[6] > firsthit.MaxQueries || data[6] == 0 {
					t.Fatalf("tick %d status %d sites %d", tick, data[14], data[6])
				}
				var hits, links, blocked, far int
				var longest matrix.Float
				seen := make([]bool, data[6])
				for j, id := range r.owner {
					pair := data[v.Owners+j]
					u := math.Float32frombits(data[v.Owners+len(r.owner)+j])
					if id == 0 {
						if pair != 0 || u != 0 {
							t.Fatal("sky assigned")
						}
						continue
					}
					hits++
					if !(u >= 0 && u <= 1) {
						t.Fatal("invalid weight", u)
					}
					p := camera.origin.Add(camera.ray(j%visibleWidth, j/visibleWidth).Scale(r.depth[j]))
					dst := matrix.NewVec3(p[0], p[1], p[2])
					for k, x := range [2]uint32{pair & 65535, pair >> 16} {
						if k == 1 && pair&65535 == x {
							continue
						}
						if x < 1 || x > data[6] {
							t.Fatal("missing address", tick, j, x)
						}
						seen[x-1] = true
						a := v.Queries + 4*int(x-1)
						if data[a+3]+1 != id {
							t.Fatal("crossed triangle", tick, j, id, data[a+3]+1)
						}
						var src matrix.Vec3
						for z := range src {
							src[z] = matrix.Float(math.Float32frombits(data[a+z]))
						}
						delta := dst.Subtract(src)
						length := delta.Length()
						if !(length <= .2501) {
							far++
						}
						longest = max(longest, length)
						if length < 1e-5 {
							continue
						}
						links++
						if s.tree.IsOccluded(tinybvh.Ray{Origin: src.Add(s.normals[id-1].Scale(1e-5)), Direction: delta, Limit: 1}) {
							blocked++
						}
					}
				}
				for _, ok := range seen {
					if !ok {
						t.Fatal("unused site")
					}
				}
				t.Logf("tick %d sites %d hits %d links %d blocked %d far %d radius %.6g SSBO %d bytes", tick, data[6], hits, links, blocked, far, longest, v.Size*4)
				if blocked+far != 0 {
					t.Error("failed support")
				}
			}
		})
	}
}
