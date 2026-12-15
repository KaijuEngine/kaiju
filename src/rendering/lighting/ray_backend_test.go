package lighting

import (
	"encoding/json"
	"testing"
)

func TestRayBackendProfile(t *testing.T) {
	for _, tc := range []struct {
		name string
		want RayBackend
	}{{"auto", RayBackendAuto}, {"query", RayBackendQuery}, {"pipeline", RayBackendPipeline}} {
		cfg := Default()
		p, _ := RayTracingPreset("advanced")
		if err := json.Unmarshal([]byte(`{"backend":"`+tc.name+`"}`), &p); err != nil || p.Backend != tc.want {
			t.Fatal(tc, p, err)
		}
		cfg.Default.RayTracing = p
		data, err := json.Marshal(cfg)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Decode(data)
		if err != nil || got.Default.RayTracing != p {
			t.Fatal(tc, err, got.Default.RayTracing)
		}
	}
	for _, invalid := range []string{`""`, `"compute"`, `"Pipeline"`, `1`, `true`} {
		var r RayTracing
		if json.Unmarshal([]byte(`{"backend":`+invalid+`}`), &r) == nil {
			t.Fatalf("accepted invalid backend %s", invalid)
		}
	}
	p, _ := RayTracingPreset("advanced")
	p.Backend = RayBackend(255)
	if _, err := json.Marshal(p); err == nil || p.Validate() == nil {
		t.Fatal("accepted invalid programmatic backend")
	}
}
