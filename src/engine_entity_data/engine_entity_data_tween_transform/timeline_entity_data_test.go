package engine_entity_data_tween_transform

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
)

func TestTimelineEntityPlayback(t *testing.T) {
	const clip = `{"name":"Slide","autoplay":true,"mode":"once","speed":2,"keyframes":[{"time":0,"position":[2,0,0],"rotation":[0,0,0],"scale":[1,1,1],"interpolation":"linear"},{"time":1,"position":[10,0,0],"interpolation":"linear"}]}`
	host := &engine.Host{}
	e := engine.NewEntity(nil)
	TimelineEntityData{Clip: clip}.Init(e, host)
	p := TimelineFor(e)
	if p == nil || !p.Playing() || e.Transform.Position() != (matrix.Vec3{2, 0, 0}) {
		t.Fatal(p)
	}
	p.update(.125)
	if p.Time() != .25 || e.Transform.Position()[0] != 4 {
		t.Fatal(p)
	}
	e.Deactivate()
	p.update(.125)
	if p.Time() != .25 {
		t.Fatal("inactive entity advanced")
	}
	e.Activate()
	p.Pause()
	p.update(2)
	if p.Time() != .25 {
		t.Fatal("paused timeline advanced")
	}
	if err := p.Seek(.5); err != nil || p.Playing() || e.Transform.Position()[0] != 6 {
		t.Fatal(p, err)
	}
	if err := p.Seek(2); err == nil || p.Time() != .5 {
		t.Fatal("invalid seek changed the playhead")
	}
	p.Play()
	p.update(.5)
	if p.Time() != 1 || p.Playing() || e.Transform.Position()[0] != 10 {
		t.Fatal(p)
	}
	p.Play()
	if !p.Playing() || p.Time() != 0 {
		t.Fatal("completed clip did not restart")
	}
	e.OnDestroy.Execute()
	p.Play()
	if p.Playing() || p.entity != nil {
		t.Fatal("destroyed entity still active")
	}
}

func TestTimelineInvalidData(t *testing.T) {
	e := engine.NewEntity(nil)
	for _, clip := range []string{"{", "{}", `{"name":"bad","mode":"once","speed":1}`} {
		TimelineEntityData{Clip: clip}.Init(e, &engine.Host{})
		if TimelineFor(e) != nil {
			t.Fatal("started an invalid clip")
		}
	}
}
