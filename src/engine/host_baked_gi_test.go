// Copyright (c) 2015-present Brent Farris. MIT License.
package engine

import (
	"runtime"
	"slices"
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

type probeStageDatabase struct {
	assets.Database
	data  []byte
	reads []string
}

func (d *probeStageDatabase) Read(path string) ([]byte, error) {
	d.reads = append(d.reads, path)
	return d.data, nil
}

func TestBakedGIStageSwitch(t *testing.T) {
	if runtime.GOOS == "js" {
		t.Skip("WebGPU draws the live light list")
	}
	f, err := lighting.NewProbeField([]lighting.ProbeGrid{{Spacing: 1, Size: [3]int{3, 3, 3}}})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := f.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	digest := lighting.GIDigest(raw)
	product := &lighting.GIBake{Version: lighting.GIBakeVersion, Fingerprint: digest, Digest: digest, Regions: 1, Probes: 27, Bytes: len(raw)}
	p, _ := lighting.Preset("performance")
	p.BakedGI.Enabled = true
	db := &probeStageDatabase{data: raw}
	host := Host{assetDatabase: db, RenderViews: rendering.NewRenderViewManager()}
	host.LightingProfiles = lighting.Config{Default: p}.WithGI("stage", runtime.GOOS, product)
	host.ApplyStageLighting("")
	view, _ := host.RenderViews.Default()
	if view.Lighting() != p || len(db.reads) != 0 {
		t.Fatal("startup should apply the default lighting without loading a Stage")
	}
	host.ApplyStageLighting("stage")
	for range 4 {
		got := host.RenderViews.FrameViews()[0].Options.ActiveProbeField()
		if got == nil || !slices.Equal(got.Words, f.Words) {
			t.Fatal("missing platform-specific Stage product")
		}
	}
	host.ApplyStageLighting("other")
	if host.RenderViews.FrameViews()[0].Options.ActiveProbeField() != nil || !slices.Equal(db.reads, []string{product.AssetKey()}) {
		t.Fatalf("retained stale probes or read the product per frame: %v", db.reads)
	}
}
