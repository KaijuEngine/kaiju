package vfx

import (
	"bytes"
	"testing"

	"kaijuengine.com/matrix"
)

func TestBakePlatformLibrary(t *testing.T) {
	for _, preset := range Library() {
		source, err := PresetSource(preset.ID)
		if err != nil {
			t.Fatal(err)
		}
		base, err := Validate(source)
		if err != nil {
			t.Fatal(err)
		}
		for _, profile := range []string{"desktop", "handheld", "mobile"} {
			data, err := BakePlatform(source, profile)
			if err != nil {
				t.Fatal(preset.ID, profile, err)
			}
			if profile == "desktop" && !bytes.Equal(data, source) {
				t.Fatal("desktop should be lossless")
			}
			got, err := Validate(data)
			if err != nil || len(got.Layers) != len(base.Layers) || got.RenderCapacity > base.RenderCapacity {
				t.Fatal(preset.ID, profile, err, got)
			}
			for _, l := range got.Layers {
				if l.Peak > uint64(l.Capacity) {
					t.Fatal(preset.ID, profile, l)
				}
			}
		}
	}
}

func TestBakePlatformMetadata(t *testing.T) {
	source := []byte(`{"$schema":"local.json","seed":18446744073709551615,"version":1,"name":"Baking",
		"recipes":{"plume":{"rate":40,"capacity":50,"lifetime":[1,1],"appearance":{"shape":"glow","color":["#ffffff"],"size":[1]}}},
		"layers":[
		{"name":"Fountain","recipe":"plume","group":"Hot/Dust","appearance":{"emission":0}},
		{"name":"Protected","recipe":"plume","locked":true},
		{"name":"Important","recipe":"plume","qualityPriority":"critical"},
		{"name":"Background","recipe":"plume","qualityPriority":"background"},
		{"name":"High","recipe":"plume","qualityPriority":"high"},
		{"name":"Emitter","recipe":"plume"},
		{"name":"Receiver","recipe":"plume","locked":true,"events":[{"on":"birth","source":"Emitter","count":1}]},
		{"name":"Sparse","recipe":"plume","emission":{"duration":0.025}},
		{"name":"Extra","recipe":"plume","emission":{"bursts":[{"time":0,"count":5},{"time":0.5,"count":2}]}}
		]}`)
	data, err := BakePlatform(source, "mobile")
	if err != nil {
		t.Fatal(err)
	}
	for _, needle := range []string{`"$schema":"local.json"`, `"recipe":"plume"`, `"emission":0`, `"group":"Hot/Dust"`} {
		if !bytes.Contains(data, []byte(needle)) {
			t.Fatalf("missing %s in %s", needle, data)
		}
	}
	e, err := Decode(data)
	if err != nil || e.Seed != ^uint64(0) {
		t.Fatal(err, e.Seed)
	}
	for i, want := range []matrix.Float{20, 40, 40, 10, 30, 40, 40, 40, 20} {
		if e.Layers[i].Rate != want {
			t.Fatalf("got %v, want %g for %q", e.Layers[i].Rate, want, e.Layers[i].Name)
		}
	}
	last := e.Layers[len(e.Layers)-1]
	if last.Capacity < 25 || last.Emission.Bursts[0].Count != 3 || last.Emission.Bursts[1].Count != 2 {
		t.Fatal(last)
	}
	if _, err = BakePlatform(source, "unknown"); err == nil {
		t.Fatal("accepted unknown platform")
	}
	if _, err = BakePlatform([]byte("{}"), "desktop"); err == nil {
		t.Fatal("accepted invalid source")
	}
}
