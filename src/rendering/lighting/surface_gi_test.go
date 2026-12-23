package lighting

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestSurfaceGIProfiles(t *testing.T) {
	for _, preset := range []string{"performance", "balanced", "ultra", "off"} {
		p, err := Preset(preset)
		if err != nil || p.SurfaceGI != (SurfaceGI{}) {
			t.Fatal(preset, err, p.SurfaceGI)
		}
		raw, err := json.Marshal(Config{Default: p})
		if err != nil || bytes.Contains(raw, []byte("surfaceGI")) {
			t.Fatal("disabled profiles must remain readable by legacy runtimes", err)
		}
		c, err := Decode(raw)
		if err != nil || c.Default != p || c.RequiresSurfaceGI("windows") {
			t.Fatal("legacy profile changed", err)
		}
	}
	c := Default()
	off := c.Default
	active := off
	active.SurfaceGI = SurfaceGI{Version: 1, Orders: 16, Temporal: true, GuideOpenings: true, IndirectOnly: true}
	if !active.SurfaceGI.Enabled() || active.Validate() != nil {
		t.Fatal(active.SurfaceGI)
	}
	first := active.SurfaceGI.WithOrders(1)
	if first != (SurfaceGI{Version: 1, Orders: 1, GuideOpenings: true, IndirectOnly: true}) ||
		!first.Enabled() || first.WithOrders(0) != (SurfaceGI{}) {
		t.Fatal("mode switch left stale settings", first)
	}
	c = c.With("Room", "", active, false).With("Room", "android", off, false)
	if c.RequiresSurfaceGI("android") || !c.RequiresSurfaceGI("linux") || c.Default != off {
		t.Fatal("incorrect allocation for stage overrides")
	}
	c = c.With("", "", active, false).With("", "android", off, false)
	if c.RequiresSurfaceGI("android") || !c.RequiresSurfaceGI("windows") {
		t.Fatal("incorrect allocation for platform overrides")
	}
	raw, err := json.Marshal(c)
	if err != nil || bytes.Count(raw, []byte("surfaceGI")) != 2 {
		t.Fatal("unexpected surfaceGI blocks", err)
	}
	got, err := Decode(raw)
	if err != nil || got.Resolve("Room", "linux") != active || got.Resolve("Room", "android") != off ||
		got.Resolve("", "linux") != active || got.RequiresSurfaceGI("android") {
		t.Fatal("scope changed after reload", err)
	}
	if !got.With("Room", "android", Profile{}, true).RequiresSurfaceGI("android") {
		t.Fatal("removing the override must expose the enabled stage")
	}
}

func TestSurfaceGIValidation(t *testing.T) {
	for _, bad := range []SurfaceGI{
		{Orders: 1}, {Version: 2, Orders: 16}, {Version: 1, Orders: -1},
		{Version: 1, Orders: 2}, {Version: 1, Orders: 1, Temporal: true},
		{Version: 1, Orders: 0, GuideOpenings: true}, {IndirectOnly: true},
	} {
		base := Default()
		p := base.Default
		p.SurfaceGI = bad
		if bad.Enabled() || p.Validate() == nil {
			t.Fatal("invalid profile", bad)
		}
		for _, cfg := range []Config{{Default: p}, base.With("Room", "android", p, false)} {
			raw, err := json.Marshal(cfg)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Decode(raw); err == nil {
				t.Fatal("decoded invalid profile", bad)
			}
		}
	}
}
