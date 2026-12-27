package lighting

import (
	"encoding/json"
	"testing"
)

func TestRayDebugProfile(t *testing.T) {
	p, _ := RayTracingPreset("advanced")
	for _, name := range []string{"off", "shadows", "ao", "reflections", "gi", "raw", "filtered", "coverage"} {
		if err := json.Unmarshal([]byte(`{"debug":"`+name+`"}`), &p); err != nil {
			t.Fatal(err)
		}
		if err := p.Validate(); err != nil || p.Debug.String() != name {
			t.Fatal(name, p.Debug, err)
		}
		if value, err := json.Marshal(p.Debug); err != nil || string(value) != `"`+name+`"` {
			t.Fatal(name, string(value), err)
		}
	}
	for _, bad := range []string{`"gi-only"`, `1`, `true`} {
		if err := json.Unmarshal([]byte(bad), &p.Debug); err == nil || p.Debug != RayDebugCoverage {
			t.Fatal("invalid debug value accepted or changed settings", bad)
		}
	}
	p.Debug = 255
	if p.Validate() == nil {
		t.Fatal("invalid debug enum")
	}
	if _, err := json.Marshal(p); err == nil {
		t.Fatal("invalid debug enum serialized")
	}
}

func TestRayDebugRequiresEffect(t *testing.T) {
	p, _ := RayTracingPreset("medium")
	p.DirectionalShadows, p.ContactShadows, p.LocalShadows, p.AmbientOcclusion = false, false, false, false
	for _, debug := range []RayDebug{RayDebugShadows, RayDebugAO, RayDebugReflections, RayDebugGI, RayDebugCoverage} {
		p.Debug = debug
		if p.Validate() == nil {
			t.Fatalf("missing effect accepted for %s", debug)
		}
	}
	p.Debug, p.ContactShadows = RayDebugShadows, true
	if err := p.Validate(); err != nil {
		t.Fatal("contact shadows should support visibility view", err)
	}
}
