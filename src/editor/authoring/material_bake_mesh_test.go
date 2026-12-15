// Copyright (c) 2015-present Brent Farris. MIT License.
package authoring

import (
	"context"
	"errors"
	"slices"
	"testing"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func TestBakeClipMatchesAudition(t *testing.T) {
	mesh := studioRigFixture()
	mesh.Verts, mesh.Indexes = rendering.MeshQuadData()
	for i := range mesh.Verts {
		mesh.Verts[i].JointWeights = matrix.Vec4{1}
		mesh.Verts[i].Normal = matrix.Vec3Right()
	}
	rig, err := NewStudioRig(&mesh)
	if err != nil {
		t.Fatal(err)
	}
	fields := []m.Field{{Type: m.ObjectPosition}, {Type: m.WorldNormal}, {Type: m.Vec4}}
	for _, frames := range []int{1, 5} {
		r := ms.BakeRecipe{Kind: "uv", Node: "wire", Mesh: "unit", Clip: "Move", Time: new(matrix.Float(.5)), Width: 5, Height: 3, Frames: frames}
		if frames > 1 {
			r.FPS, r.LoopClip, r.RootMotion = 2, true, true
		}
		if err := r.Normalize(); err != nil {
			t.Fatal(err)
		}
		got, cover, err := bakeClip(t.Context(), mesh.Verts, mesh.Indexes, rig, r, fields)
		if err != nil {
			t.Fatal(err)
		}
		w, h := r.AtlasSize()
		for cell := 0; cell < w*h/(r.Width*r.Height); cell++ {
			seconds := .5 + float64(min(cell, frames-1))*.5
			palette, err := rig.Sample("Move", seconds, r.LoopClip, r.RootMotion)
			if err != nil {
				t.Fatal(err)
			}
			pose, err := StudioSkin(nil, mesh.Verts, palette)
			if err != nil {
				t.Fatal(err)
			}
			want, mask, err := bakeGeometry(t.Context(), pose, mesh.Indexes, r, fields)
			if err != nil || !slices.Equal(mask, cover) {
				t.Fatalf("ownership changed on frame %d: %v", cell, err)
			}
			for field := range fields {
				for row := range r.Height {
					first := ((cell/max(1, r.Columns)*r.Height+row)*w + cell%max(1, r.Columns)*r.Width) * 4
					if !slices.Equal(got[field][first:first+r.Width*4], want[field][row*r.Width*4:(row+1)*r.Width*4]) {
						t.Fatalf("frame %d row %d field %v differs from posed mesh", cell, row, fields[field].Type)
					}
				}
			}
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, _, err := bakeClip(ctx, mesh.Verts, mesh.Indexes, rig, r, fields); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	}
}

func TestBakeAtlasFitAndTiming(t *testing.T) {
	for _, size := range [][2]int{{2048, 64}, {64, 2048}} {
		r := ms.BakeRecipe{Kind: "uv", Node: "wire", Width: size[0], Height: size[1], Frames: 16, FPS: 4, Time: new(matrix.Float(2))}
		if err := r.Normalize(); err != nil {
			t.Fatal(err)
		}
		w, h := r.AtlasSize()
		if w > 4096 || h > 4096 || w*h != 16*size[0]*size[1] {
			t.Fatal(w, h)
		}
		if r.FrameTime(r.PlaybackFrame(4.25)) != 2.25 || r.FrameTime(16) != 5.75 {
			t.Fatal(r)
		}
		r.Columns = 4
		if err := r.Normalize(); err == nil {
			t.Fatal("silently overrode explicit columns")
		}
	}
	for _, r := range []ms.BakeRecipe{
		{Kind: "uv", Node: "wire", Clip: "Walk"},
		{Kind: "uv", Node: "wire", Mesh: "mesh", LoopClip: true},
		{Kind: "uv", Node: "wire", Mesh: "mesh", RootMotion: true},
		{Kind: "uv", Node: "wire", Mesh: "mesh", Clip: "Walk", Frames: 2, Time: new(matrix.Float(86400))},
		{Kind: "uv", Node: "wire", Mesh: "mesh", Padding: new(33)},
		{Kind: "uv", Node: "wire", Mesh: "mesh", Padding: new(-1)},
		{Kind: "uv", Node: "wire", Padding: new(0)},
	} {
		if err := r.Normalize(); err == nil {
			t.Fatalf("accepted invalid bake %+v", r)
		}
	}
}
