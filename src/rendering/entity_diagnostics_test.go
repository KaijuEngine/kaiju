package rendering

import (
	"kaijuengine.com/matrix"
	"testing"
)

func TestOmitTransformCapturesOneFrameAndRespectsHiddenInstances(t *testing.T) {
	var key, other matrix.Transform
	key.SetupRawTransform()
	other.SetupRawTransform()
	mesh := NewMesh("shared", testVerts(), []uint32{0, 1})
	active := &ShaderDataCombine{ShaderDataBase: NewShaderDataBase()}
	disabled := &ShaderDataCombine{ShaderDataBase: NewShaderDataBase()}
	peer := &ShaderDataCombine{ShaderDataBase: NewShaderDataBase()}
	ignored := &ShaderDataCombine{ShaderDataBase: NewShaderDataBase()}
	active.setTransform(&key)
	disabled.setTransform(&key)
	ignored.setTransform(&key)
	peer.setTransform(&other)
	disabled.Deactivate()
	ignored.Destroy()
	group := NewDrawInstanceGroup(mesh, active.Size(), nil)
	group.MaterialInstance = &Material{Id: "enamel"}
	for _, inst := range []DrawInstance{active, disabled, ignored, peer} {
		group.AddInstance(inst)
	}
	d := NewDrawings()
	d.renderPassGroups = []RenderPassGroup{{layers: RenderLayerWorld, draws: []ShaderDraw{{instanceGroups: []DrawInstanceGroup{group}}}}}
	d.plan = []passStep{{group: 0, cascade: -1}}
	views := NewRenderViewManager()
	view, _ := views.Default()
	frames := views.AppendFrameViews(nil)
	g := &d.renderPassGroups[0].draws[0].instanceGroups[0]
	for i, want := range []int{2, 1, 2} {
		if i == 1 {
			d.OmitTransformOnce(&key)
		}
		d.CaptureFrameData(LightsForRender{}, frames)
		if g.visibleCount != want || active.deactivated || !disabled.deactivated || peer.deactivated {
			t.Fatalf("frame %d got %d visible, want %d, flags %v %v %v", i, g.visibleCount, want, active.deactivated, disabled.deactivated, peer.deactivated)
		}
		if i == 1 && g.viewStates[view].visible[0] != peer {
			t.Fatal("linked peer was omitted")
		}
		info := d.InspectTransform(&key, view)
		if len(info) != 2 || !info[0].Active || info[1].Active || info[0].Material != "enamel" || info[0].Mesh != "shared" || !info[0].CullingKnown {
			t.Fatal(info)
		}
	}
}
