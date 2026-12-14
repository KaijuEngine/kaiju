package vfx_test

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

func ExampleNewEffect() {
	embers := vfx.Spiral("Embers")
	echo := embers.Clone("Echo")
	echo.Emission.Delay = 0.2
	echo.Motion[0].Strength *= -1
	echo.Appearance.Color = []string{"#d2ffff", "#427aff"}

	spell := vfx.NewEffect("Twin spirals", embers, echo)
	spell.Markers = map[string]matrix.Float{"release": 0.5}
	spell.Add(vfx.Shockwave("Release"))
	release, _ := spell.Layer("Release")
	release.Emission.At = "release"

	plan, err := vfx.Compile(spell)
	if err != nil {
		panic(err)
	}
	player, _ := plan.NewPool(1).Acquire()
	defer player.Release()
	for range 31 {
		player.Step(vfx.Tick, matrix.Vec3Zero())
	}
	for i := range plan.Layers() {
		fmt.Println(plan.LayerName(i), len(player.Sprites(i)))
	}
	// Output:
	// Embers 144
	// Echo 144
	// Release 1
}

func TestIndependentLayerCopies(t *testing.T) {
	base := vfx.Sparks("Base")
	variant := base.Clone("Variant")
	effect := vfx.NewEffect("Fire", base)
	effect.Add(variant)
	if _, ok := effect.Layer("variant"); ok {
		t.Fatal("layer names must be exact")
	}
	mutate := func(l *vfx.Layer) {
		l.Emission.Bursts[0].Count++
		l.Motion[0].Strength++
		l.Appearance.Size[0]++
		l.Appearance.Opacity[0] = 0.25
		l.Appearance.Color[0] = "#abcdef"
	}
	mutate(&variant)
	if !reflect.DeepEqual(base, vfx.Sparks("Base")) ||
		!reflect.DeepEqual(effect.Layers[1], vfx.Sparks("Variant")) {
		t.Fatal("recipe, clone or appended layer share mutable data")
	}
	layer, ok := effect.Layer("Base")
	if !ok {
		t.Fatal("missing Base")
	}
	mutate(layer)
	if !reflect.DeepEqual(base, vfx.Sparks("Base")) ||
		!reflect.DeepEqual(effect.Layers[0], variant.Clone("Base")) {
		t.Fatal("edit did not target only the layer in the effect")
	}
}

func TestRecipeExportAndPlayback(t *testing.T) {
	effect := vfx.NewEffect("Ritual",
		vfx.Smoke("Incense"), vfx.Sparks("Torch"), vfx.Spiral("Charge"), vfx.Shockwave("Pulse"))
	fromJSON, err := vfx.Decode([]byte(`{
		"version": 1, "name": "Ritual",
		"layers": [
			{"name": "Incense", "recipe": "builtin/smoke"},
			{"name": "Torch",   "recipe": "builtin/sparks"},
			{"name": "Charge",  "recipe": "builtin/spiral"},
			{"name": "Pulse",   "recipe": "builtin/shockwave"}
		]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(fromJSON.Layers, effect.Layers) {
		t.Fatal("Go and JSON recipes have different defaults")
	}
	effect.Seed = 0xfedcba9876543210
	effect.Wind = matrix.Vec3{0.6, 0, -0.12}
	effect.Markers = map[string]matrix.Float{"start": 0, "release": 0.5}
	effect.Layers[2].Emission.At = "start"
	effect.Layers[3].Emission.At = "release"
	data, err := effect.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if again, err := effect.Encode(); err != nil || !slices.Equal(again, data) {
		t.Fatal("repeated exports must produce identical bytes")
	}
	original, err := vfx.Compile(effect)
	if err != nil {
		t.Fatal(err)
	}
	exported, err := vfx.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := original.NewPool(1).Acquire()
	b, _ := exported.NewPool(1).Acquire()
	defer a.Release()
	defer b.Release()
	for frame := range 360 {
		a.Step(vfx.Tick, matrix.Vec3Zero())
		b.Step(vfx.Tick, matrix.Vec3Zero())
		for i := range original.Layers() {
			if !slices.Equal(a.Sprites(i), b.Sprites(i)) || b.Dropped(i) != 0 {
				t.Fatalf("layer %q differs after export or dropped particles on frame %d", original.LayerName(i), frame)
			}
		}
	}
	if len(b.Sprites(0)) == 0 || len(b.Sprites(1)) == 0 || len(b.Sprites(2)) != 0 || len(b.Sprites(3)) != 0 {
		t.Fatal("expected continuous smoke and sparks, with both one-shots drained")
	}
	effect.Add(vfx.Sparks("Torch"))
	if data, err := effect.Encode(); err == nil || data != nil {
		t.Fatal("exported an invalid effect with duplicate layer names")
	}
}
