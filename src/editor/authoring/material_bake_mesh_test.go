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

func TestBakeObjectNormal(t *testing.T) {
	s := animationFixture()
	s.Doc.Nodes = append(s.Doc.Nodes,
		m.Apply("p", "position"), m.Apply("n", "object_normal"), m.Apply("offset", "mul", "n", "u"),
		m.Apply("extruded", "add", "p", "offset"), m.Apply("x", "x", "n"), m.Apply("y", "y", "n"),
		m.Apply("angle", "atan2", "y", "x"))
	s.Doc.Outputs["position"], s.Doc.Outputs["opacity"] = "extruded", "angle"
	r := ms.BakeRecipe{Kind: "uv", Mesh: "unit", Width: 8, Height: 8, Format: "rgba16f"}
	for _, node := range []string{"angle", "n"} {
		r.Node = node
		p, _, err := ms.BakeCompute(s, r)
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Reflection.Fields) != 1 || p.Reflection.Fields[0].Type != m.ObjectNormal {
			t.Fatalf("unexpected mesh channels: %v", p.Reflection.Fields)
		}
		if _, err := p.Emit(m.BakeGLSL{Width: 8, Height: 8, AtlasWidth: 8}); err != nil {
			t.Fatal(err)
		}
	}
	if err := ms.InsertBake(&s, r, "normals", m.ObjectNormal); err != nil {
		t.Fatal(err)
	}
	d, err := m.Encode(s.Doc)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := m.Decode(d)
	if err != nil {
		t.Fatal(err)
	}
	p, err := m.Compile(doc)
	if err != nil {
		t.Fatal(err)
	}
	for _, mod := range p.Modules {
		if !slices.ContainsFunc(mod.Instructions, func(i m.Instruction) bool { return i.Op == "decode_object_normal" && i.Type == m.ObjectNormal }) {
			t.Fatalf("lost typed normal after bake in %s", mod.Stage)
		}
	}
}

func TestBakeRetainsUnskinnedNormal(t *testing.T) {
	verts, idx := rendering.MeshQuadData()
	posed := slices.Clone(verts)
	for i := range verts {
		verts[i].Normal = matrix.Vec3Right()
		posed[i].Normal = matrix.Vec3Up()
	}
	fields := []m.Field{{Type: m.ObjectNormal}, {Type: m.WorldNormal}}
	channels := meshChannels(fields, 1, 1)
	if err := interpolateBake(channels, fields, 0, verts, posed, idx, matrix.Vec3{.25, .5, .25}); err != nil {
		t.Fatal(err)
	}
	if channels[0][0] != 1 || channels[1][1] != 1 {
		t.Fatalf("unexpected object and world normals: %v", channels)
	}
}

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
