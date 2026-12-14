package lighting

import (
	"encoding/json"
	"testing"
)

func TestProfiles(t *testing.T) {
	c := Default()
	for _, name := range []string{"performance", "balanced", "ultra", "off"} {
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
