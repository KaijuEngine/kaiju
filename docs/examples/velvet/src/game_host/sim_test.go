package game_host

import (
	gameplay "kaijuengine.com/engine_entity_data/engine_entity_data_gameplay"
	"kaijuengine.com/matrix"
	"testing"
)

func testMuseum() layout {
	var t matrix.Transform
	t.SetupRawTransform()
	t.SetPosition(matrix.Vec3{0, 0, -3.86})
	door := gameplay.Cover{Size: point{3.46, .52}}
	return layout{keys: []pickup{{pos: point{-8, -2.62}, radius: .84}, {pos: point{8, -2.62}, radius: .84}},
		opal: pickup{pos: point{0, -5}, radius: .83}, exit: point{0, 5.63},
		hasDoor: true, walls: []gameplay.Box{door.Box(&t)},
		guards: [2]patrol{{pos: point{-2, .5}, dir: point{-1, 0}, settings: gameplay.Patrol{SightRange: 5.2, SightAngle: 74}}}}
}

func TestGuardAndVanish(t *testing.T) {
	museum := testMuseum()
	r := fresh(museum)
	r.state = playing
	r.player = point{-4, .5}
	for range 50 {
		r.tick(1.0/60, point{}, false, museum)
	}
	if r.state != caught {
		t.Fatal("continuous exposure should end the run")
	}
	r = fresh(museum)
	r.player = point{-4, .5}
	for range 50 {
		r.tick(1.0/60, point{}, true, museum)
	}
	if r.alarm != 0 || r.uses != 1 || r.state != playing {
		t.Fatal("vanish should protect once per cooldown")
	}
	r.state = paused
	before := r.elapsed
	r.tick(.1, point{1, 0}, false, museum)
	if r.elapsed != before {
		t.Fatal("paused timer advanced")
	}
}
func TestVaultAndExit(t *testing.T) {
	museum := testMuseum()
	r := fresh(museum)
	r.state = playing
	r.player = point{0, -3.24}
	r.move(point{0, -.12})
	if r.player[1] < -3.25 {
		t.Fatal("crossed locked door")
	}
	r.player = museum.keys[0].pos
	r.tick(.01, point{}, false, museum)
	if r.door > 0 {
		t.Fatal("unlocked with only one key")
	}
	r.player = museum.keys[1].pos
	for range 80 {
		r.tick(.01, point{}, false, museum)
	}
	if r.door != 1 {
		t.Fatal("door did not open")
	}
	r.player = point{0, -5}
	r.tick(.01, point{}, false, museum)
	if !r.treasure || r.state != playing {
		t.Fatal("picking up opal should start escape")
	}
	r.player = point{0, 5.2}
	r.tick(.01, point{}, false, museum)
	if r.state != escaped {
		t.Fatal("returning to the entrance should win")
	}
}
