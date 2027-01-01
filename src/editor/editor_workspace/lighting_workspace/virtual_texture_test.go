package lighting_workspace

import (
	"slices"
	"strings"
	"testing"

	stats "kaijuengine.com/editor/virtual_texture_stats"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/terrainvt"
	vt "kaijuengine.com/rendering/virtual_texture"
)

func TestVirtualTextureReadout(t *testing.T) {
	snapshot := stats.Read(nil)
	if snapshot.Available || !strings.Contains(cacheDetail(nil, snapshot, ""), "No active") {
		t.Fatal("invalid offline readout")
	}
	snapshot.Streaming["moss"] = rendering.StreamingTextureStats{Stats: vt.Stats{Resident: 3, Capacity: 4}, Width: 512, Height: 256, Bytes: 1123, FeedbackID: 7, Error: "bad page"}
	snapshot.Runtime["moss"] = terrainvt.Stats{Bytes: 571, Border: 3, Updated: 13, Dirty: 7,
		Format: "bc3", AtlasBytes: 500, Adaptive: true, Regions: 4, RegionCapacity: 8,
		DirectResident: 10, Resident: 12, DirectPages: 8, DirectBytes: 4096,
		GPUPages: 8, CPUPages: 2, BakedPages: 3, GPULoaded: 150, GPUError: "unsupported graph"}
	if !slices.Equal(cacheChoices(snapshot), []string{"RVT moss", "SVT moss"}) {
		t.Fatal("type collision")
	}
	for k, want := range map[string][]string{
		"SVT moss": {"512 × 256", "3 / 4 resident", "1123 bytes", "Feedback ID 7", "bad page"},
		"RVT moss": {"571 bytes", "13 updated", "border 3 px", "7 dirty", "BC3 atlas · 500 bytes",
			"4 / 8 regions", "GPU 8 · CPU 2 · baked 3", "GPU total 150", "unsupported graph",
			"GPU-only slots 10 / 12", "Direct writes 8 · 4096 raw bytes"},
	} {
		for _, v := range want {
			if !strings.Contains(cacheDetail(nil, snapshot, k), v) {
				t.Errorf("%s lacks %s", k, v)
			}
		}
	}
}
