// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
)

func TestLocalShadowMaskUpload(t *testing.T) {
	f := newLocalShadowFixture(1, LightTypeSpot)
	view := newRenderViewFrame(newRenderView(RenderViewOptions{}, 0))
	mask := &Texture{}
	group := shadowDamageGroup(&maskedShadowShaderData{ShaderDataBase: NewShaderDataBase(), Opacity: 1})
	group.Mesh.MeshId.native = new(countingBackendResource)
	group.MaterialInstance.Textures = []*Texture{mask}
	group.CaptureDataForView(f.lights, view)
	pass := &RenderPassGroup{draws: []ShaderDraw{{instanceGroups: []DrawInstanceGroup{group}}}}
	step := func() int { return len(f.step(f.a.damage(view, pass))) }
	check := func(phase string) {
		t.Helper()
		if step() != 1 || step() != 0 {
			t.Fatalf("%s should redraw the tile once", phase)
		}
	}
	check("pending mask")
	// D3D12 and WebGPU install a resource without a pixel-write revision.
	mask.native = new(countingBackendResource)
	check("initial upload")
	mask.native = new(countingBackendResource)
	check("replacement upload")
	mask.contentRevision++
	check("pixel write")
	if n := testing.AllocsPerRun(100, func() { step() }); n != 0 {
		t.Fatalf("warmed mask check allocated %g times", n)
	}
	mask.TextureId = TextureId{}
	check("release")
	mask.Image.Handle = unsafe.Pointer(new(byte))
	mask.View.Handle = unsafe.Pointer(new(byte))
	mask.Sampler.Handle = unsafe.Pointer(new(byte))
	check("Vulkan mask ready")
	mask.View.Handle = unsafe.Pointer(new(byte))
	check("Vulkan view replacement")
}

func TestLocalShadowDepthAllocationRecovery(t *testing.T) {
	f := newLocalShadowFixture(1, LightTypePoint)
	view := newRenderViewFrame(newRenderView(RenderViewOptions{}, 0))
	if len(f.step(localShadowDamage{view: view.Key()})) != 6 {
		t.Fatal("failed to prime cached depth")
	}
	cam := gridTestCamera(false)
	u := globalShaderDataForCamera(cam, nil, f.grid.Legacy(cam, f.lights), 0, matrix.Vec2{16, 8})
	u.LightInfos[0].FarPlane = -24
	attempts := 0
	allocate := func() error {
		attempts++
		if attempts <= 2 {
			return errors.New("out of device memory")
		}
		return nil
	}
	for attempt := 1; attempt <= 2; attempt++ {
		for frame := 0; frame <= localShadowRetryFrames; frame++ {
			f.grid.Build(&u, cam, f.lights)
			f.grid.SyncLegacy(&u)
			if f.a.allocateDepth(view, allocate) || attempts != attempt || !f.a.allocationWarned {
				t.Fatalf("unexpected retry at frame %d, attempt %d", frame, attempts)
			}
			r := f.grid.Record(0)
			if f.grid.Words[0] != 1 || r[3] == 0 || r[22] != floatWord(-24) || r[27] != 0 {
				t.Fatalf("fallback lost direct light, ray marker or retained a tile: %v", r)
			}
			if view.Key().LocalShadowStats() != (LocalShadowStats{}) || len(f.a.faces) != 0 {
				t.Fatal("allocation failure retained cached shadow state")
			}
		}
	}
	if !f.a.allocateDepth(view, allocate) || attempts != 3 || f.a.allocationWarned {
		t.Fatal("atlas allocation did not recover")
	}
	if len(f.step(localShadowDamage{view: view.Key()})) != 6 || f.grid.Record(0)[27] == 0 {
		t.Fatal("new atlas must redraw all faces")
	}
}
