package editor_embedded_content

import (
	"math"
	"os"
	"strings"
	"testing"
)

// Mirror the FP32 guard. Keep the ceiling, material decode and final
// attenuation in sync with the source used by both camera resolves.
func canOmitHorizons(i int, blocked, gain, normal2, strength, share, visible, pixels float32) bool {
	bounded := gain == 0 && normal2 <= 1.005 && strength > 0 && share > 0 && share <= 1 &&
		visible >= 0 && pixels > 1
	limit := 6*(1-visible) - .001
	return bounded && i&1 == 0 && strength*(blocked+float32(6-i)*.95) <= limit
}

func TestCameraOcclusionGuard(t *testing.T) {
	source, err := os.ReadFile("editor_content/renderer/src/camera_scene.glsl")
	if err != nil {
		t.Fatal(err)
	}
	shader := strings.Join(strings.Fields(string(source)), " ")
	for _, term := range []string{
		"bounceGain == 0.0 && dot(normal.xyz, normal.xyz) <= 1.005",
		"sceneIndirect.y > 0.0 && response.x > 0.0 && response.x <= 1.0 && response.z >= 0.0 && pixels > 1.0",
		"limit = 6.0 * (1.0 - response.z) - 0.001",
		"for (int i = 0; i < 6; ++i, axis = turn * axis) { if (bounded && (i & 1) == 0 && sceneIndirect.y * (blocked + float(6 - i) * 0.95) <= limit) return radiance;",
		"(dot(normal.xyz, direction) - 0.06) * falloff * falloff",
		"smoothstep(1.0, 3.0, pixels) / 6.0",
		"local = clamp(sceneIndirect.y * weight * blocked, 0.0, 1.0)",
		"extra = max(0.0, local - (1.0 - response.z))",
	} {
		if !strings.Contains(shader, term) {
			t.Fatalf("recheck occlusion proof after shader change to %q", term)
		}
	}
	// A longer normal or even a tiny bounce can require all six directions.
	nan := float32(math.NaN())
	if canOmitHorizons(0, 0, 0, 1.1, .9, 1, 2.0/15, 48) ||
		canOmitHorizons(0, 0, 1e-20, 1, .9, 1, 0, 48) ||
		canOmitHorizons(0, 0, 0, nan, .9, 1, 0, 48) ||
		canOmitHorizons(0, 0, 0, 1, .9, 1, 0, nan) ||
		canOmitHorizons(4, 0, 0, 1, .9, 1, 1, 48) {
		t.Fatal("omitted potentially contributing samples")
	}
	for _, c := range []struct{ i, visible int }{{0, 2}, {2, 6}, {4, 10}} {
		z := float32(c.visible) / 15
		if !canOmitHorizons(c.i, 0, 0, 1.005, .9, 1, z, 48) ||
			canOmitHorizons(c.i, 0, 0, 1, .9, 1, z+1.0/15, 48) {
			t.Fatalf("wrong zero-horizon cutoff at %d directions", c.i)
		}
	}
}

func TestCameraOcclusionBound(t *testing.T) {
	// For each packed visibility and partial sum, push the remaining
	// horizons to the *padded* ceiling, accumulating in the original FP32
	// order. Saturating smoothstep maximizes attenuation. Probe both sides
	// of every skip threshold as well as ordinary lighting strengths.
	for i := 0; i <= 4; i += 2 {
		for z := range 16 {
			visible := float32(z) / 15
			for partial := 0; partial <= 256*i; partial++ {
				blocked := float32(partial) * .95 / 256
				total := blocked
				for j := i; j < 6; j++ {
					total += .95
				}
				cut := (6*(1-visible) - .001) / (blocked + float32(6-i)*.95)
				for _, strength := range [...]float32{.01, .9, 1, 2, cut, math.Nextafter32(cut, 0), math.Nextafter32(cut, 10)} {
					if !canOmitHorizons(i, blocked, 0, 1.005, strength, 1, visible, 48) {
						continue
					}
					local := min(1, strength*float32(1.0/6)*total)
					if extra := max(0, local-(1-visible)); extra != 0 {
						t.Fatalf("omitted extra=%g i=%d z=%d blocked=%g strength=%g", extra, i, z, blocked, strength)
					}
				}
			}
		}
	}
}
