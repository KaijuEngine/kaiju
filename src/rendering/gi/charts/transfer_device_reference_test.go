//go:build gireference && surfacegi && !android

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"encoding/binary"
	"math"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/rendering/offscreen"
	"kaijuengine.com/tinybvh"
)

// Use the actual packed segment origins but trace against an independent
// TinyBVH built from the original triangles. A clear ray must remain clear
// even if its contribution would have rounded to zero in the final atlas.
func deviceLampStatus(tree *tinybvh.BVH, d []uint32, lights []incident.Source) uint32 {
	v := func(at int) matrix.Vec3 {
		return matrix.NewVec3(math.Float32frombits(d[at]), math.Float32frombits(d[at+1]), math.Float32frombits(d[at+2]))
	}
	if len(lights) == 0 || lights[0].Radiance == (matrix.Vec3{}) || v(9) == (matrix.Vec3{}) {
		return 0
	}
	lamp := lights[0]
	delta, normal := lamp.Position.Subtract(v(0)), v(3)
	dist := delta.Length()
	if delta.Dot(normal) <= 0 || dist == 0 || lamp.ClusterRange > 0 && dist >= lamp.ClusterRange ||
		delta.Scale(1/dist).Dot(normal) <= 0 {
		return 0
	}
	origin := v(6)
	if tree.IsOccluded(tinybvh.Ray{Origin: origin, Direction: lamp.Position.Subtract(origin), Limit: 1}) {
		return 2
	}
	return 1
}

// Preserve the preceding output across re-uploads so a missing write on
// blackout, removal or restoration cannot be disguised by a fresh buffer.
// Synchronous dispatch checks numerical parity only, never game timing.
func TestTransferDeviceReference(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || os.Getenv("KAIJU_TEST_VULKAN") != "1" || matrix.FloatBits != 32 {
		t.Skip("requires FP32 public chartcheck inputs and KAIJU_TEST_VULKAN=1")
	}
	t.Setenv("KAIJU_GI_REGION_TRUTH", "")
	t.Setenv("KAIJU_GI_INTERIOR", "")
	t.Setenv("KAIJU_GI_WEIGHTED", "")
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			faces, materials := visibleDonors(t, dir, name, parts)
			replay := newTransferReplay(t, parts)
			field, err := firsthit.NewTransfer(faces, firstMaterials(materials), replay.query, 32)
			if err != nil {
				t.Fatal(err)
			}
			vertices := make([]matrix.Vec3, 0, 3*len(faces))
			for _, f := range faces {
				vertices = append(vertices, f.P[:]...)
			}
			tree, err := tinybvh.New(vertices, nil, tinybvh.Options{})
			if err != nil {
				t.Fatal(err)
			}
			taps := make([]uint32, len(replay.query))
			for i, id := range replay.index {
				if id != 0 {
					taps[id-1] = uint32(i)
				}
			}
			w, h := replay.width, len(replay.index)/replay.width
			data, err := firsthit.NewDeviceTransfer(field, faces, taps, w, h)
			if err != nil {
				t.Fatal(err)
			}
			header := 2 * w * h
			meta := data[header : header+12]
			base, scratch := int(meta[6]), int(meta[9])
			if int(meta[0]) != field.Donors() || int(meta[1]) != len(taps) || meta[0] == 0 || meta[1] == 0 ||
				int(meta[3]) != len(faces) || meta[10] != 32 || len(data) != scratch+4*(field.Donors()+1) {
				t.Fatal("unexpected device transfer header", meta)
			}
			// Includes the immutable zero donor at index zero.
			immutable := slices.Clone(data[header : scratch+4])
			passes := []offscreen.Pass{
				{SPIRV: firsthit.DeviceTransferShader, GroupsX: (meta[0] + 63) / 64, GroupsY: 1},
				{SPIRV: firsthit.DeviceTransferShader, GroupsX: (meta[1] + 63) / 64, GroupsY: 1},
			}
			var first []uint32
			for _, tick := range []int{12, 120, 324, 325, 361, 0, 12} {
				lamp, power := visibleLamp(name, max(1, tick))
				lights := []incident.Source{lamp}
				if tick == 0 { // Remove the source after a lit frame.
					lights, power = nil, 0
				}
				expected, changed, err := field.Update(lights)
				if err != nil || !changed {
					t.Fatal("CPU update", tick, changed, err)
				}
				p, err := firsthit.DeviceTransferPush(lights, w, h)
				if err != nil {
					t.Fatal(err)
				}
				gather := p
				gather[0] = 1
				if err := offscreen.RunBindingsPushedWords(passes, [][]uint32{data}, append(p[:], gather[:]...)); err != nil {
					t.Fatal("device update", tick, err)
				}
				if !slices.Equal(immutable, data[header:scratch+4]) {
					t.Fatal("changed geometry, weights or zero donor", tick)
				}
				var counts [3]int
				var badStatus, badSignal, rounded, badHalf, lit int
				for i, rgb := range field.AttributionSignals() {
					d := data[base+15*i:][:15]
					got := data[scratch+4*(i+1):][:4]
					want := deviceLampStatus(tree, d, lights)
					counts[want]++
					if got[3] != want {
						if badStatus == 0 {
							t.Errorf("tick %d donor %d status %d want %d, packed donor %x", tick, i+1, got[3], want, d)
						}
						badStatus++
					}
					for k, x := range rgb {
						y := matrix.Float(math.Float32frombits(got[k]))
						// Allow small FP32 differences from normalization.
						// An exact black channel must stay black.
						if !(y >= 0 && matrix.Abs(y-x) <= 2e-6*max(1, x)) || (x == 0) != (y == 0) {
							if badSignal == 0 {
								t.Errorf("tick %d donor %d channel %d got %g want %g", tick, i+1, k, y, x)
							}
							badSignal++
						}
					}
				}
				pixels := make([]byte, 8*w*h)
				if !attributionPack(pixels, taps, expected) {
					t.Fatal("invalid CPU atlas")
				}
				// Compare the whole atlas, including unsupported texels
				// and alpha. A rounding difference may straddle one half
				// step on a positive channel. Never allow light in black.
				for k := range 4 * w * h {
					want := binary.LittleEndian.Uint16(pixels[2*k:])
					got := uint16(data[k/2] >> (16 * (k % 2)))
					if got != 0 {
						lit++
					}
					if got == want {
						continue
					}
					if got > 0 && got < 0x7c00 && want > 0 && max(got, want)-min(got, want) == 1 {
						rounded++
					} else {
						if badHalf == 0 {
							t.Errorf("tick %d texel %d channel %d got %#x want %#x", tick, k/4, k%4, got, want)
						}
						badHalf++
					}
				}
				t.Logf("tick=%d rows=%d skipped/clear/blocked=%v wrong status=%d FP32 errors=%d nonzero channels=%d one-step=%d half errors=%d",
					tick, len(taps), counts, badStatus, badSignal, lit, rounded, badHalf)
				if (power == 0) != (lit == 0) || (power == 0) != (counts[1] == 0) {
					t.Error("missing powered signal or stale blackout", tick)
				}
				if tick == 12 {
					if first == nil {
						first = slices.Clone(data)
					} else if !slices.Equal(first, data) {
						t.Error("non-repeatable return to tick 12")
					}
				}
			}
		})
	}
}
