package audio

import (
	"math"
	"testing"

	"kaijuengine.com/build"
	"kaijuengine.com/matrix"
)

func TestDirectVoiceHistory(t *testing.T) {
	a, err := NewCapture(8000, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	db := toneDatabase()
	clip, err := a.LoadSound(db, "tone")
	if err != nil {
		t.Fatal(err)
	}
	music, err := a.LoadMusic(db, "tone")
	if err != nil {
		t.Fatal(err)
	}
	a.PollDirectVoices(7)
	sfx := a.PlaySoundWithGain("tone", .5)
	_, bgm := a.PlayMusic("tone")
	a.PullMix(512)
	voices, events, cursor := a.DirectInspection()
	if !build.Ai_driver {
		if a.direct != nil || len(voices)+len(events) != 0 || cursor != 0 {
			t.Fatal("diagnostics enabled in ordinary build")
		}
		return
	}
	if cursor != 2 || len(events) != 2 || len(voices) != 2 || events[0].Event != "started" || events[0].Tick != 7 ||
		events[0].Voice != sfx || events[0].Clip != "tone" || events[0].Kind != "sound" || events[0].Gain != .25 ||
		events[1].Voice != bgm || !events[1].Loop || events[1].Kind != "music" {
		t.Fatal(voices, events)
	}
	a.SetMusicVoiceGain(bgm, .25)
	a.SetDiagnosticMix(DiagnosticMix{Master: .5, Sound: 1, Music: 1})
	a.PullMix(10000)
	a.PollDirectVoices(8)
	voices, events, cursor = a.DirectInspection()
	if len(voices) != 1 || voices[0].Voice != bgm || voices[0].Volume != .25 || voices[0].Gain != .0625 ||
		voices[0].StreamTime <= 0 || voices[0].PlaybackPosition <= 0 || cursor != 3 ||
		events[2].Event != "finished" || events[2].Tick != 8 || events[2].Voice != sfx {
		t.Fatal(voices, events)
	}
	a.Stop(sfx)
	a.UnloadClip(music)
	voices, events, cursor = a.DirectInspection()
	if len(voices) != 0 || cursor != 4 || events[3].Event != "stopped" || events[3].Voice != bgm || events[3].StreamTime <= 0 {
		t.Fatal(voices, events)
	}
	// A Stage voice sharing the same clip must not enter direct history.
	a.StagePlayback().PlayWithGain(clip, 1)
	a.StagePlayback().Play3D(nil, matrix.Vec3{}, 1, 10, 1, false)
	a.SetListener(matrix.Vec3Zero(), matrix.Vec3Forward(), matrix.Vec3Up())
	h := a.ForSource("id", "Source").Play3D(clip, matrix.Vec3{1, 0, 0}, 1, 10, .5, true)
	a.Move3D(h, matrix.Vec3{2, 0, 0}, 1, 10, .75)
	a.Update3D()
	a.SetLooping(h, false)
	voices, events, cursor = a.DirectInspection()
	if len(voices) != 1 || cursor != 5 || voices[0].Loop || !voices[0].Spatial || voices[0].Position[0] != 2 ||
		voices[0].ID != "id" || voices[0].Name != "Source" || voices[0].Gain != .1875 ||
		!events[4].Loop || events[4].Position[0] != 1 {
		t.Fatal(voices, events)
	}
	a.StopSource(clip)
	a.Stop(h)
	voices, events, cursor = a.DirectInspection()
	if len(voices) != 0 || cursor != 6 || events[5].Event != "stopped" || events[5].Voice != h {
		t.Fatal(voices, events)
	}
}

func TestDirectVoiceFailuresAndHistoryBound(t *testing.T) {
	if !build.Ai_driver {
		t.Skip("instrumented builds only")
	}
	a, err := NewCapture(8000, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	clip, err := a.LoadSound(toneDatabase(), "tone")
	if err != nil {
		t.Fatal(err)
	}
	if a.PlayWithGain(clip, float32(math.NaN())) != 0 ||
		a.Play3D(clip, matrix.Vec3{matrix.Float(math.Inf(1)), 0, 0}, 1, 5, 1, false) != 0 {
		t.Fatal("non-finite voice data entered mixer")
	}
	for range 127 {
		a.PlaySound("missing")
	}
	a.PlayMusic("unknown")
	a.ForSource("id", "Source").PlayWithGain(nil, .5)
	voices, events, cursor := a.DirectInspection()
	if len(voices) != 0 || cursor != 131 || len(events) != 128 ||
		events[0].Sequence != 4 || events[0].Clip != "missing" || events[0].Kind != "sound" ||
		events[126].Kind != "music" || events[126].Clip != "unknown" ||
		events[127].ID != "id" || events[127].Event != "failed" || events[127].Error == "" {
		t.Fatal(voices, events)
	}
}
