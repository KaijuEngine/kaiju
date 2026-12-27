/******************************************************************************/
/* light_entity_data_test.go                                                 */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package engine_entity_data_light

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
)

func TestLightModuleAutomaticControlsAndLifetime(t *testing.T) {
	host := engine.NewHost("light", nil, assets.NewMockDB(nil))
	host.Window = &windowing.Window{GpuInstance: &rendering.GPUApplicationInstance{Devices: make([]rendering.GPUDevice, 1)}}
	e := engine.NewEntity(host.WorkGroup())
	data := LightEntityData{Type: LightTypeSpot, Range: 8.5, ShadowPriority: 2, CastsShadows: true}
	data.Init(e, host)
	module := e.NamedData("LightModule")[0].(*LightModule)
	l := module.lightEntry
	if l == nil || l.EffectiveRange() != 8.5 || l.ShadowPriority() != 2 || !l.CastsShadows() {
		t.Fatal("Play did not apply authored light settings")
	}
	parent := engine.NewEntity(host.WorkGroup())
	e.SetParent(parent)
	parent.Transform.SetRotation(matrix.Vec3{0, 0, 90})
	parent.Transform.SetPosition(matrix.Vec3{3, 2, 1})
	module.update(0)
	camera := cameras.NewStandardCamera(100, 100, 100, 100, matrix.Vec3Zero())
	if !l.Direction(camera).Equals(parent.Transform.Up().Negative()) || !l.WorldSpace(camera).Equals(parent.Transform.WorldPosition()) {
		t.Fatal("spotlight failed to follow its parent")
	}
	e.Transform.SetScale(matrix.Vec3Zero())
	module.update(0)
	if !l.Direction(camera).Equals(matrix.Vec3Down()) {
		t.Fatal("collapsed spotlight produced an invalid direction")
	}
	e.Transform.SetScale(matrix.Vec3One())
	module.Data.Range, module.Data.ShadowPriority = 0, 0
	module.update(0)
	if l.Range() != 0 || l.EffectiveRange() <= 0 || l.EffectiveRange() == 8.5 || l.ShadowPriority() != 0 {
		t.Fatal("Play did not restore automatic light settings")
	}
	count := func(want int) {
		t.Helper()
		got := 0
		for _, l := range host.Lighting().Lights.UpdateCache(matrix.Vec3Zero()) {
			if l.IsValid() {
				got++
			}
		}
		if got != want {
			t.Fatalf("active lights = %d, want %d", got, want)
		}
	}
	e.Deactivate()
	module.update(0)
	count(0)
	module.Data.Type = LightTypePoint
	e.Activate()
	module.update(0)
	count(1)
	if module.lightEntry.Type() != rendering.LightTypePoint {
		t.Fatal("reactivation did not apply the new light type")
	}
	e.ForceCleanup()
	count(0)
}

func TestWithLegacyColorDefaultsRepairsAllZeroColors(t *testing.T) {
	got := (LightEntityData{}).WithLegacyColorDefaults()
	if want := matrix.NewVec3(0.1, 0.1, 0.1); got.Ambient != want {
		t.Fatalf("ambient = %v, want %v", got.Ambient, want)
	}
	if got.Diffuse != matrix.Vec3One() {
		t.Fatalf("diffuse = %v, want %v", got.Diffuse, matrix.Vec3One())
	}
	if got.Specular != matrix.Vec3One() {
		t.Fatalf("specular = %v, want %v", got.Specular, matrix.Vec3One())
	}
}

func TestWithLegacyColorDefaultsPreservesAuthoredColors(t *testing.T) {
	want := LightEntityData{
		Ambient:  matrix.Vec3Zero(),
		Diffuse:  matrix.NewVec3(0.2, 0.3, 0.4),
		Specular: matrix.Vec3Zero(),
	}
	if got := want.WithLegacyColorDefaults(); got != want {
		t.Fatalf("normalized colors = %+v, want authored values %+v", got, want)
	}
}
