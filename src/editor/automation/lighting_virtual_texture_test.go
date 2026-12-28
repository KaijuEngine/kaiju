package automation

import (
	"context"
	"fmt"
	"testing"

	stats "kaijuengine.com/editor/virtual_texture_stats"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/terrainvt"
	vt "kaijuengine.com/rendering/virtual_texture"
)

type liveTextureStats struct{ *Offline }

func (e *liveTextureStats) Invoke(_ context.Context, name string, _ Args) (any, error) {
	if name != "render.virtualTextures" {
		return nil, fmt.Errorf("unexpected call %s", name)
	}
	return stats.Snapshot{
		Available: true, Feedback: true, Bytes: 2000,
		Streaming: map[string]rendering.StreamingTextureStats{"tiles": {Stats: vt.Stats{Loaded: 9, Resident: 3, Evicted: 6}, Bytes: 1500, FeedbackID: 18, Reading: true}},
		Runtime: map[string]terrainvt.Stats{"volume": {Pending: 3, Dirty: 2, Bytes: 500, Format: "bc3", AtlasBytes: 256,
			DirectPages: 1, DirectResident: 3, DirectBytes: 1024,
			Adaptive: true, Regions: 3, RegionCapacity: 5, GPULoaded: 11, GPUFallbacks: 1, GPUError: "unsupported graph"}},
	}, nil
}

func TestVirtualTextureDiagnostics(t *testing.T) {
	_, o := contentProject(t)
	run(t, Session("headless", o, Permissions{}).Handler(), `
local v=kaiju.render.settings().virtualTextures
assert(v.available==false and v.bytes==0)`)
	run(t, Session("editor", &liveTextureStats{o}, Permissions{}).Handler(), `
local v=kaiju.render.settings().virtualTextures
assert(v.available and v.feedback and v.bytes==2000)
local s=v.streaming.tiles
assert(s.loaded==9 and s.evicted==6 and s.resident==3)
assert(s.feedbackId==18 and s.reading and s.bytes==1500)
local r=v.runtime.volume
assert(r.pending==3 and r.dirty==2 and r.bytes==500)
assert(r.format=="bc3" and r.atlasBytes==256)
assert(r.adaptive and r.regions==3 and r.regionCapacity==5)
assert(r.directPages==1 and r.directResident==3 and r.directBytes==1024)
assert(r.gpuLoaded==11 and r.gpuFallbacks==1 and r.gpuError=="unsupported graph")`)
}
