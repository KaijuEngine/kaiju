package authoring

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"kaijuengine.com/engine/systems/tweening"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	km "kaijuengine.com/rendering/loaders/kaiju_mesh"
)

func animate(t *testing.T, d *Document, name string, a args) any {
	t.Helper()
	v, err := d.Animation("animation."+name, a)
	if err != nil {
		t.Fatalf("animation.%s(%v): %v", name, a, err)
	}
	return v
}

func TestTimelineEditAndRoundTrip(t *testing.T) {
	root := fixture(t)
	d := open(t, root, "")
	e := call(t, d, "stage.create", args{"name": "Door", "kind": "cube", "position": matrix.Vec3{0, 1, 0}}).(args)
	id := e["id"]
	info := animate(t, d, "create", args{"id": id, "name": "Open", "mode": "pingpong", "keyframes": []any{
		args{"time": 2, "position": []any{4, 1, 0}},
		args{"time": 1, "rotation": []any{0, 90, 0}},
	}}).(args)
	if info["duration"] != 2.0 || info["count"] != 3 {
		t.Fatal(info)
	}
	sample := func(doc *Document, time float64) tweening.TransformPose {
		return animate(t, doc, "sample", args{"id": id, "time": time}).(tweening.TransformPose)
	}
	before := d.Clone()
	p := sample(d, 1)
	if p.Position != (matrix.Vec3{2, 1, 0}) || p.Rotation[1] != 90 || !reflect.DeepEqual(before.Stage, d.Stage) {
		t.Fatal(p)
	}
	animate(t, d, "seek", args{"id": "Door", "time": .5})
	if v := call(t, d, "stage.get", args{"id": id}).(args); v["position"] != (matrix.Vec3{1, 1, 0}) {
		t.Fatal(v)
	}
	animate(t, d, "keyframe", args{"id": id, "time": int64(3)})
	animate(t, d, "keyframe", args{"id": id, "time": 1, "scale": matrix.Vec3{2, 2, 2}})
	if v := sample(d, 1); v.Scale[1] != 2 || v.Rotation[1] != 90 {
		t.Fatal(v)
	}
	animate(t, d, "set", args{"id": id, "duration": 6, "speed": 2, "autoplay": false})
	if v := sample(d, 6); v.Position[0] != 1 {
		t.Fatal(v)
	}
	if v := sample(before, 1); v.Scale[1] != 1 {
		t.Fatal("clone was changed")
	}
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	saved := open(t, root, "")
	if got := sample(saved, 2); got.Position[0] != 2 || got.Scale[1] != 2 {
		t.Fatal(got)
	}
	items := animate(t, saved, "list", args{"query": "Op*", "limit": 1}).([]args)
	if len(items) != 1 || items[0]["name"] != "Open" || items[0]["mode"] != "pingpong" || items[0]["autoplay"] != false || items[0]["speed"] != 2.0 {
		t.Fatal(items)
	}
	animate(t, saved, "remove_keyframe", args{"id": id, "time": 6})
	if got := animate(t, saved, "get", args{"id": id}).(args); got["duration"] != 4.0 || len(got["keyframes"].([]tweening.TransformKey)) != 3 {
		t.Fatal(got)
	}
	duplicate := call(t, saved, "stage.duplicate", args{"id": id}).(args)
	animate(t, saved, "delete", args{"id": id})
	items = animate(t, saved, "list", nil).([]args)
	if len(items) != 1 || items[0]["id"] != duplicate["id"] {
		t.Fatal(items)
	}
}

func TestTimelineRejectsInvalidEdits(t *testing.T) {
	d := &Document{}
	call(t, d, "stage.create", args{"name": "Box", "kind": "cube"})
	animate(t, d, "create", args{"id": "Box"})
	before := d.Clone()
	for _, tc := range []struct {
		op     string
		fields args
	}{
		{"create", args{}},
		{"set", args{"speed": math.Inf(1)}},
		{"set", args{"speed": "2"}},
		{"set", args{"mode": "invalid"}},
		{"set", args{"autoplay": "true"}},
		{"set", args{"keyframes": []any{args{"time": 1, "scale": matrix.Vec3One()}, args{"time": 1, "position": matrix.Vec3{}}}}},
		{"set", args{"keyframes": []any{args{"time": 1}}}},
		{"keyframe", args{"time": -1}},
		{"keyframe", args{"time": 1, "position": []any{1, 2}}},
		{"keyframe", args{"time": 1, "interpolation": "invalid"}},
		{"keyframe", args{"time": 1, "positon": []any{1, 2, 3}}},
		{"seek", args{"time": math.NaN()}},
		{"remove_keyframe", args{"time": 0}},
		{"remove_keyframe", args{"time": 2}},
	} {
		tc.fields["id"] = "Box"
		if _, err := d.Animation("animation."+tc.op, tc.fields); err == nil || !reflect.DeepEqual(before.Stage, d.Stage) {
			t.Fatalf("invalid edit changed stage %v: %v", tc, err)
		}
	}
	call(t, d, "stage.set", args{"id": "Box", "locked": true})
	for _, op := range []string{"keyframe", "set", "seek", "delete"} {
		if _, err := d.Animation("animation."+op, args{"id": "Box", "time": 1}); err == nil {
			t.Fatal("locked entity", op)
		}
	}
	animate(t, d, "sample", args{"id": "Box", "time": 1})
}

func TestDiscoverMorphsWithoutClips(t *testing.T) {
	root := fixture(t)
	write(t, root, "Content/.kaiju.json", `{"id":"root","files":{"Shape.glb":{"id":"shape"}}}`)
	v, i := rendering.MeshQuadData()
	m := km.KaijuMesh{Key: "part", Verts: v, Indexes: i, MorphTargets: []km.MorphTarget{{Name: "Smile", DefaultWeight: .5, Positions: make([]matrix.Vec3, len(v))}}}
	b, err := m.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, "Content/Shape.glb", string(b))
	d := open(t, root, "")
	got := animate(t, d, "morphs", args{"id": "shape"}).([]args)
	if len(got) != 1 || got[0]["name"] != "Smile" || got[0]["index"] != 1 || got[0]["weight"] != matrix.Float(.5) || !reflect.DeepEqual(got, animate(t, d, "morphs", args{"id": got[0]["mesh"]})) {
		t.Fatal(got)
	}
}

func TestTimelineMeshClipDiscovery(t *testing.T) {
	root := fixture(t)
	write(t, root, "Content/.kaiju.json", `{"id":"root","files":{"cube_animation.gltf":{"id":"rig"}}}`)
	for _, file := range []string{"cube_animation.gltf", "cube_animation.bin"} {
		b, err := os.ReadFile(filepath.Join("..", "editor_embedded_content", "editor_content", "editor", "meshes", file))
		if err != nil {
			t.Fatal(err)
		}
		write(t, root, "Content/"+file, string(b))
	}
	d := open(t, root, "")
	clips := animate(t, d, "clips", args{"id": "rig"}).([]args)
	if len(clips) != 1 || clips[0]["name"] != "ArmatureAction" || clips[0]["frames"].(int) < 2 || clips[0]["duration"].(float64) <= 0 || clips[0]["joints"].(int) < 1 {
		t.Fatal(clips)
	}
	if _, err := d.Animation("animation.clips", args{"id": "rig#mesh=missing"}); err == nil {
		t.Fatal("accepted missing submesh")
	}
}
