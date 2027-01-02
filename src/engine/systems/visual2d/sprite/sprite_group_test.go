package sprite

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

func TestSpriteGroupPreservesIdentity(t *testing.T) {
	var g SpriteGroup
	first := g.Add(&Sprite{})
	s := &Sprite{}
	s.Entity.Init(nil)
	s.drawings = []rendering.Drawing{{Transform: &s.Entity.Transform}}
	id := g.Add(s)
	blank := g.AddBlank()
	blankID := blank.id
	g.Add(&Sprite{})
	g.Remove(first)
	g.Reserve(32)

	if g.Find(first) != nil || g.Find(id) != s {
		t.Fatal("group lost sprite identity during removal or growth")
	}
	if blank.id != blankID || g.Find(blankID) != blank.sprite {
		t.Fatal("blank handle no longer identifies its original sprite")
	}
	g.Find(id).SetPosition(7, 9)
	if got := s.drawings[0].Transform.WorldPosition(); got != (matrix.Vec3{7, 9, 0}) {
		t.Fatalf("drawing did not follow the grouped sprite: %v", got)
	}
}

func TestSpriteGroupTransfersUpdate(t *testing.T) {
	for _, tc := range []struct {
		name string
		late bool
	}{{"UV", false}, {"flipbook", true}} {
		t.Run(tc.name, func(t *testing.T) {
			host := &engine.Host{}
			s := &Sprite{frameCount: 2, fps: 1}
			s.Entity.Init(nil)
			s.drawings = []rendering.Drawing{{ShaderData: &shader_data_registry.ShaderDataUnlit{}}}
			var g SpriteGroup
			if tc.late {
				g.Init(host)
				s.drawings = append(s.drawings, rendering.Drawing{ShaderData: &shader_data_registry.ShaderDataUnlit{}})
				s.registerUpdate(&host.UILateUpdater)
			} else {
				s.uvAnimation = []AnimatedUV{{seconds: 1}, {seconds: 1}}
				s.registerUpdate(&host.Updater)
			}
			id := g.Add(s)
			if !tc.late {
				g.Init(host)
			}
			if s.updateId.IsValid() {
				t.Fatal("individual update still registered")
			}
			host.UILateUpdater.Update(1)
			if s.currentFrame != 0 {
				t.Fatal("individual callback advanced grouped sprite")
			}
			host.Updater.Update(1)
			if s.currentFrame != 1 {
				t.Fatal("expected exactly one frame advance")
			}
			g.Remove(id)
			host.UILateUpdater.Update(1)
			host.Updater.Update(1)
			if s.currentFrame != 1 {
				t.Fatal("removed sprite still updates")
			}
		})
	}
}
