package lighting

import (
	"bytes"
	"encoding/json"
	"testing"

	"kaijuengine.com/matrix"
)

func TestTextureFilteringAndGIBudget(t *testing.T) {
	c := Default()
	raw, err := json.Marshal(c)
	if err != nil || bytes.Contains(raw, []byte("maxAnisotropy")) || bytes.Contains(raw, []byte("giTargetFPS")) {
		t.Fatal("unconfigured profile must remain compatible with earlier SDKs", err)
	}
	for _, level := range []int{0, 1, 2, 4, 8, 16} {
		for _, fps := range []int{0, 1, 60, 1000} {
			p := c.Default
			p.MaxAnisotropy, p.GITargetFPS = level, fps
			raw, err := json.Marshal(c.With("Scene", "android", p, false))
			if err != nil {
				t.Fatal(err)
			}
			got, err := Decode(raw)
			if err != nil || got.Resolve("Scene", "android") != p || got.Resolve("Scene", "windows") != c.Default {
				t.Fatalf("anisotropy %d, target %d: %v", level, fps, err)
			}
		}
	}
	for _, bad := range []struct{ level, fps int }{{-1, 0}, {3, 60}, {32, 0}, {1, -1}, {16, 1001}} {
		p := c.Default
		p.MaxAnisotropy, p.GITargetFPS = bad.level, bad.fps
		if p.Validate() == nil {
			t.Errorf("accepted anisotropy %d, target %d", bad.level, bad.fps)
		}
	}
}

func TestAutomaticLightingMigration(t *testing.T) {
	c := Default()
	p := c.Default
	p.Azimuth = 63
	c = c.With("Hall", "", p, false).With("", "windows", p, false).With("Hall", "windows", p, false)
	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(raw, []byte(`"clustered":true`)) != 4 {
		t.Fatal("new lighting scopes must use automatic lighting")
	}
	for _, replacement := range []string{"", `"clustered":false,`, `"clustered":true,`} {
		old := bytes.ReplaceAll(raw, []byte(`"clustered":true,`), []byte(replacement))
		got, err := Decode(old)
		if err != nil {
			t.Fatal(err)
		}
		if got.Default != c.Default || got.Overrides["Hall@"] != p ||
			got.Overrides["@windows"] != p || got.Overrides["Hall@windows"] != p {
			t.Fatalf("migration changed other settings or missed a scope with %q", replacement)
		}
	}
	if _, err := Decode(bytes.ReplaceAll(raw, []byte(`"clustered":true`), []byte(`"clustered":1`))); err == nil {
		t.Fatal("legacy lighting flags still require boolean values")
	}
}

func TestProfiles(t *testing.T) {
	c := Default()
	for _, name := range []string{"performance", "balanced", "ultra", "off", "2d"} {
		p, err := Preset(name)
		if err != nil || p.Validate() != nil {
			t.Fatal(name)
		}
	}
	fast, _ := Preset("performance")
	ultra, _ := Preset("ultra")
	c = c.With("", "android", fast, false).With("A", "", ultra, false)
	d := c.With("A", "android", fast, false)
	if c.Resolve("A", "android") != ultra || d.Resolve("A", "android") != fast || c.Resolve("B", "android") != fast || c.Resolve("B", "linux") != c.Default {
		t.Fatal("override precedence")
	}
	if c.CapacityFor("android") != 3 || d.CapacityFor("android") != 2 || d.CapacityFor("windows") != 3 {
		t.Fatal("incorrect cross-platform depth reservation")
	}
	if d.With("A", "android", Profile{}, true).Resolve("A", "android") != ultra {
		t.Fatal("did not fall back to stage")
	}
	raw, _ := json.Marshal(c)
	resolved, err := Decode(raw)
	if err != nil || resolved.Resolve("A", "android") != ultra {
		t.Fatal(err)
	}
}

func TestSpriteProfile(t *testing.T) {
	p, err := Preset("2d")
	if err != nil {
		t.Fatal(err)
	}
	want, _ := Preset("off")
	want.Atmosphere.FogDensity = 0
	want.Post.Enabled = true
	want.Post.ToneMap = "none"
	if p != want || p.Post.AutoExposure || p.Post.Exposure != 1 || p.Post.Bloom != 0 ||
		p.Post.Saturation != 1 || p.Post.Contrast != 1 || p.Post.Tint != matrix.Vec3One() {
		t.Fatal("2D must enable only a neutral camera over the off profile")
	}
	c := Config{Default: p}
	if c.CapacityFor("windows") != 0 {
		t.Fatal("2D reserved directional shadows")
	}
	balanced := Default().Default
	if balanced.Post.ToneMap != "aces" {
		t.Fatal("default tone map changed")
	}
	c = c.With("Courtyard", "windows", balanced, false)
	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(raw)
	if err != nil || got.Default != p || got.Resolve("Courtyard", "windows") != balanced ||
		got.CapacityFor("windows") != balanced.Cascades() || got.CapacityFor("linux") != 0 {
		t.Fatalf("2D profile or override changed on reload: %v", err)
	}
}
