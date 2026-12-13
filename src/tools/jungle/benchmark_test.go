package jungle

import (
	"encoding/json"
	"os"
	"testing"

	"kaijuengine.com/matrix"
)

func TestSunDirection(t *testing.T) {
	var s Scene
	if err := json.Unmarshal([]byte(`{"sky":[
		{"type":"TEX_SKY","name":"unused","sun_elevation":0},
		{"type":"OUTPUT_WORLD","name":"out","is_active_output":true,"inputs":{"Surface":{"node":"world","output":"Background"}}},
		{"type":"TEX_SKY","name":"sun","sun_disc":true,"sky_type":"SINGLE_SCATTERING","sun_elevation":0.14835298,"sun_rotation":7.92379379},
		{"type":"BACKGROUND","name":"world","inputs":{"Color":{"node":"sun","output":"Color"}}},
		{"type":"OUTPUT_WORLD","name":"other","is_active_output":false}
	]}`), &s); err != nil {
		t.Fatal(err)
	}
	got, err := s.SunDirection()
	if err != nil || got.Distance(matrix.Vec3{-.9866, -.1478, -.0690}) > .0002 {
		t.Fatalf("unexpected sunlight %v: %v", got, err)
	}
	s.Sky[2] = json.RawMessage(`{"type":"TEX_SKY","name":"sun","sun_disc":true,"sky_type":"SINGLE_SCATTERING","sun_elevation":0,"sun_rotation":0}`)
	if got, err = s.SunDirection(); err != nil || got != (matrix.Vec3{0, 0, 1}) {
		t.Fatalf("unexpected horizon direction %v: %v", got, err)
	}
	s.Sky = s.Sky[2:]
	if _, err := s.SunDirection(); err == nil {
		t.Fatal("picked an unconnected sky")
	}
}

func TestJungleBenchmarkManifest(t *testing.T) {
	root := os.Getenv("KAIJU_JUNGLE")
	if root == "" {
		t.Skip("set KAIJU_JUNGLE to validate the extracted benchmark")
	}
	s, err := OpenBenchmark(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Verify(); err != nil {
		t.Fatal(err)
	}
	s.Camera.Path[33] = s.Camera.Path[0]
	if err := s.Camera.validateBenchmarkPath(); err == nil {
		t.Fatal("accepted an incorrect camera path")
	}
}
