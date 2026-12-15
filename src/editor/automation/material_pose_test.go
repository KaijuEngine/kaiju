// Copyright (c) 2015-present Brent Farris. MIT License.

package automation

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	km "kaijuengine.com/rendering/loaders/kaiju_mesh"
)

// Exercise the source importer, session and isolated Vulkan worker with the
// same mesh. Translating the whole quad gives an exact world-space Z at every
// covered pixel, independently of framebuffer size and texture filtering.
func studioMovingQuad(t *testing.T) *Offline {
	t.Helper()
	root, _ := contentProject(t)
	verts, indices := rendering.MeshQuadData()
	for i := range verts {
		verts[i].JointWeights = matrix.Vec4{1, 0, 0, 0}
	}
	mesh := km.KaijuMesh{Name: "Walking", Verts: verts, Indexes: indices,
		Joints: []km.KaijuMeshJoint{{Id: 1, Parent: -1, Scale: matrix.Vec3One(), Skin: matrix.Mat4Identity()}},
		Animations: []km.KaijuMeshAnimation{{Name: "Walk", Frames: []km.AnimKeyFrame{
			{Time: 1, Bones: []km.AnimBone{{NodeIndex: 1, PathType: km.AnimPathTranslation,
				Interpolation: km.AnimInterpolateCubicSpline, Tangents: &km.AnimTangents{}}}},
			{Bones: []km.AnimBone{{NodeIndex: 1, PathType: km.AnimPathTranslation, Data: [4]matrix.Float{.8, 0, .5},
				Interpolation: km.AnimInterpolateCubicSpline, Tangents: &km.AnimTangents{}}}},
		}}},
	}
	raw, err := mesh.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{".kaiju.json": []byte(`{"id":"root","files":{"Walking.glb":{"id":"walking"}}}`), "Walking.glb": raw} {
		if err := os.WriteFile(filepath.Join(root, "Content", name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	d, err := authoring.Open(root, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	return &Offline{Current: d}
}

func TestStudioPoseMCP(t *testing.T) {
	o := studioMovingQuad(t)
	h := Session("headless", o, Permissions{}).Handler()
	run(t, h, `local m=kaiju.material
 local c=m.clips{mesh="walking"}
 assert(#c.clips==1 and c.clips[1].name=="Walk" and c.clips[1].duration==1)
 m.create{preset="pbr"}
 m.preview{mesh="walking",pose={clip="Walk",time=1.5,loop=true,rootMotion=true}}`)
	for _, tc := range []struct{ pose, msg string }{
		{`{clip="Walk",time=-1}`, "time"},
		{`{clip="Missing"}`, "Missing"},
		{`{stage=true}`, "Stage"},
	} {
		studioMustFail(t, h, `local m=kaiju.material; m.current(); m.preview{mesh="walking",pose=`+tc.pose+`}`, tc.msg)
	}
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		return
	}
	studioSDK(t)
	run(t, h, `local m=kaiju.material
 m.current()
 local p=m.probe{width=128,height=128,eye={0,0,3.85}}
 assert(p.hit and math.abs(p.position[3]-.25)<.0001 and p.pose.clip=="Walk")
 p=m.probe{width=128,height=128,eye={0,0,3.85},pose={clip="Walk",time=.5}}
 assert(p.hit and math.abs(p.position[3])<.0001)
 local q=m.overdraw{width=128,height=128}
 assert(q.coveredPixels>0 and q.pose.clip=="Walk")
 local cost=m.gpu_profile{width=128,height=128,frames=3,shadows=true,ground=true}
 assert(cost.shadows and cost.ground and cost.clip=="Walk" and cost.poseTime==1.5 and cost.pose.rootMotion)`)
	r, err := h(t.Context(), "capture", json.RawMessage(`{"target":"studio","width":256,"height":128,"columns":2,"shots":[{},{"pose":{"clip":"Walk","time":0}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	frames := r.Data.(Args)["frames"].([]Args)
	if len(frames) != 2 || frames[1]["rmse"].(float64) < .01 {
		t.Fatal(frames)
	}
}
