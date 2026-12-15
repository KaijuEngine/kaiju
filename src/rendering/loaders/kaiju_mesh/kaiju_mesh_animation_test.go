/******************************************************************************/
/* kaiju_mesh_animation_test.go                                               */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package kaiju_mesh

import (
	"encoding/binary"
	"math"
	"reflect"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func cubicMesh() KaijuMesh {
	key := func(path int, value, in, out matrix.Vec4) AnimBone {
		return AnimBone{PathType: path, Interpolation: AnimInterpolateCubicSpline, Data: value, Tangents: &AnimTangents{In: in, Out: out}}
	}
	return KaijuMesh{
		Name: "spline",
		Verts: []rendering.Vertex{
			{Position: matrix.Vec3{0, 0, 0}, JointWeights: matrix.Vec4{1}},
			{Position: matrix.Vec3{1, 0, 0}, JointWeights: matrix.Vec4{1}},
			{Position: matrix.Vec3{0, 1, 0}, JointWeights: matrix.Vec4{1}},
		},
		Indexes: []uint32{0, 1, 2},
		Joints:  []KaijuMeshJoint{{Id: 0, Parent: -1, Skin: matrix.Mat4Identity(), Scale: matrix.Vec3One()}},
		Animations: []KaijuMeshAnimation{{Name: "move", Frames: []AnimKeyFrame{
			{Time: .25},
			{Time: .5, Bones: []AnimBone{
				key(AnimPathTranslation, matrix.Vec4{1}, matrix.Vec4{}, matrix.Vec4{4}),
				key(AnimPathRotation, matrix.Vec4{1}, matrix.Vec4{}, matrix.Vec4{1, 2, 3, 4}),
			}},
			{Time: 1.5, Bones: []AnimBone{
				{PathType: AnimPathScale, Interpolation: AnimInterpolateStep, Data: matrix.Vec4{1, 2, 1}},
			}},
			{Bones: []AnimBone{
				key(AnimPathTranslation, matrix.Vec4{1}, matrix.Vec4{-2}, matrix.Vec4{}),
				key(AnimPathRotation, matrix.Vec4{-1}, matrix.Vec4{1, 2, 3, 0}, matrix.Vec4{}),
			}},
		}}},
	}
}

func TestCubicMeshRoundTrip(t *testing.T) {
	mesh := cubicMesh()
	for _, format := range []string{"glb", "native"} {
		t.Run(format, func(t *testing.T) {
			var data []byte
			var err error
			if format == "glb" {
				data, err = mesh.Serialize()
			} else {
				data, err = serializeNative(mesh)
			}
			if err != nil {
				t.Fatal(err)
			}
			if format == "glb" {
				_, doc, bin, err := decodeGLB(data)
				if err != nil {
					t.Fatal(err)
				}
				s := doc.Animations[0].Samplers[1]
				input, output := doc.Accessors[s.Input], doc.Accessors[s.Output]
				if s.Interpolation != "CUBICSPLINE" || output.Count != 6 || input.Count != 2 || input.Min[0] != .25 || input.Max[0] != 2.25 {
					t.Fatalf("invalid cubic channel: %+v %+v %+v", s, input, output)
				}
				// Check raw glTF ordering, independently of our reader.
				offset := doc.BufferViews[output.BufferView].ByteOffset + output.ByteOffset
				for i, want := range []float32{0, 0, 0, 0, 0, 0, 0, 1, 2, 3, 4, 1, 2, 3, 0, 1, 0, 0, 0, -1, 0, 0, 0, 0} {
					if got := math.Float32frombits(binary.LittleEndian.Uint32(bin[offset+4*i:])); got != want {
						t.Fatalf("output component %d = %g, want %g", i, got, want)
					}
				}
			}
			got, err := Deserialize(data)
			if err != nil {
				t.Fatal(err)
			}
			tracks := got.Animations[0].Tracks()
			if !reflect.DeepEqual(tracks, mesh.Animations[0].Tracks()) {
				t.Fatal("animation times, values or derivatives changed during round trip")
			}
			// At t=0.5 with dt=2, the midpoint is 1 + 2*(4-(-2))/8.
			if pos := tracks[0].Sample(1.25); pos != (matrix.Vec4{2.5}) {
				t.Fatalf("translation midpoint = %v", pos)
			}
			if rot := tracks[1].Sample(1.25); rot != (matrix.Vec4{0, 0, 0, 1}) {
				t.Fatalf("normalized quaternion midpoint = %v", rot)
			}
			if scale := tracks[2].Sample(0); scale != (matrix.Vec4{1, 2, 1}) {
				t.Fatalf("single-key scale before channel start = %v", scale)
			}
		})
	}
}

func TestAnimationLegacyNativeAndMissingTangents(t *testing.T) {
	mesh := cubicMesh()
	for _, f := range mesh.Animations[0].Frames {
		for i := range f.Bones {
			f.Bones[i].Interpolation = AnimInterpolateLinear
			f.Bones[i].Tangents = nil
		}
	}
	data, err := serializeNative(mesh)
	if err != nil {
		t.Fatal(err)
	}
	// Linear keys have identical binary layouts in versions 1 and 2.
	binary.LittleEndian.PutUint16(data[len(nativeMeshMagic):], 1)
	legacy, err := Deserialize(data)
	if err != nil || !reflect.DeepEqual(legacy.Animations[0].Tracks(), mesh.Animations[0].Tracks()) {
		t.Fatalf("v1 read failed: %v", err)
	}
	mesh = cubicMesh()
	mesh.Animations[0].Frames[1].Bones[0].Tangents = nil
	if _, err := mesh.Serialize(); err == nil {
		t.Fatal("wrote a cubic GLB key without tangents")
	}
	if _, err := serializeNative(mesh); err == nil {
		t.Fatal("wrote a cubic native key without tangents")
	}
}
