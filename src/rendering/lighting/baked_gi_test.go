// Copyright (c) 2015-present Brent Farris. MIT License.
package lighting

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestGIProfileScope(t *testing.T) {
	c := Default()
	raw, err := json.Marshal(c)
	if err != nil || bytes.Contains(raw, []byte("bakedGI")) || bytes.Contains(raw, []byte("giBakes")) {
		t.Fatalf("legacy profile: %v, %s", err, raw)
	}
	p := c.Default
	p.BakedGI = BakedGI{Enabled: true, Backend: "hardware", MemoryMiB: 64}
	global := &GIBake{Digest: "default"}
	android := &GIBake{Digest: "android"}
	c = c.With("hall", "", p, false).WithGI("hall", "", global)
	next := c.WithGI("hall", "android", android)
	if next.GIFor("room", "android") != nil || next.GIFor("hall", "android") != android || next.GIFor("hall", "linux") != global || c.GIFor("hall", "android") != global {
		t.Fatal("bake escaped its scope")
	}
	if next.With("hall", "", p, true).GIFor("hall", "windows") != nil {
		t.Fatal("stale product retained")
	}
	if (BakedGI{}).Defaults("android").MemoryMiB != 8 || (BakedGI{}).Defaults("windows").MemoryMiB != 32 || p.BakedGI.Defaults("windows").MemoryMiB != 64 {
		t.Fatal("platform defaults")
	}
	if (BakedGI{}).Defaults("android").Sampling != "auto" || (BakedGI{Sampling: "pixel"}).Defaults("android").Sampling != "pixel" {
		t.Fatal("sampling defaults changed an explicit preference")
	}
	for _, bad := range []BakedGI{{Backend: "typo"}, {Sampling: "typo"}, {Debug: "typo"}, {Spacing: -1}, {MemoryMiB: 513}, {Samples: -1}, {Workers: -2}, {Strength: 17}, {Bounces: 17}} {
		if bad.Validate() == nil {
			t.Errorf("accepted invalid settings %+v", bad)
		}
	}
}

type testProbeDB struct {
	path string
	raw  []byte
}

func (d *testProbeDB) Read(key string) ([]byte, error) { d.path = key; return d.raw, nil }

func TestGIManifest(t *testing.T) {
	f := testProbeField(t)
	raw, err := f.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	db := testProbeDB{raw: raw}
	b := GIBake{Version: GIBakeVersion, Fingerprint: strings.Repeat("e", 64), Digest: GIDigest(raw), Bytes: len(raw), Regions: 2, Probes: 250}
	got, err := b.Load(&db)
	if err != nil || db.path != b.AssetKey() || !slices.Equal(got.Words, f.Words) {
		t.Fatalf("load: %v", err)
	}
	for _, edit := range []func(*GIBake){
		func(b *GIBake) { b.Version++ }, func(b *GIBake) { b.Preview = true }, func(b *GIBake) { b.Bytes-- },
		func(b *GIBake) { b.Digest = "../" + b.Digest[3:] }, func(b *GIBake) { b.Regions-- }, func(b *GIBake) { b.Probes-- },
	} {
		bad := b
		edit(&bad)
		db.path = ""
		if _, err := bad.Load(&db); err == nil || strings.Contains(db.path, "..") {
			t.Fatalf("accepted bad manifest %+v", bad)
		}
	}
}
