package mesh_terrain

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestTerrainCollisionLayout(t *testing.T) {
	p := BuildProfile{Collision: true, OutputChannels: ",Rock,,Snow", TextureChannels: "Sand, Ice, Mud, Snow, Water, Foam"}
	p.CollisionSurfaces = "Snow:1:0.6:0,Rock:2:0.9:0"
	if text, packed, err := p.CollisionLayout(); err != nil || text != "A:1:0.6:0,G:2:0.9:0" || packed != nil {
		t.Fatal(text, packed, err)
	}
	p.CollisionSurfaces += ",Foam:3:0.3:0,Water:4:0.1:0"
	if text, packed, err := p.CollisionLayout(); err != nil || text != "R:1:0.6:0,G:2:0.9:0,B:3:0.3:0,A:4:0.1:0" ||
		!slices.Equal(packed, []string{"Snow", "Rock", "Foam", "Water"}) {
		t.Fatal(text, packed, err)
	}
	m, err := Grid(1, 1, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	m.Weights = map[string][]matrix.Float{"Rock": {.5, .5, .5, .5}, "Snow": {.5, .5, .5, .5}}
	if id, err := p.CollisionSurface(&m, 1); err != nil || id != 1 {
		t.Fatal("mixed-channel tie", id, err)
	}
	for _, invalid := range []string{p.CollisionSurfaces + ",Mud:5:0.8:0", "Foam:3:0.3:0,Foam:4:0.2:0", "Unknown:3:0.3:0", "Ice:3:0.1:2", "Ice"} {
		p.CollisionSurfaces = invalid
		if _, err := p.MeshSurfaces(); err == nil {
			t.Fatal("accepted", invalid)
		}
	}
}
