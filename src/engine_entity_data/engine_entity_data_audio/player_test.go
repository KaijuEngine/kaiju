package engine_entity_data_audio

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/audio"
)

func TestAudioNoDevice(t *testing.T) {
	h := &engine.Host{}
	e := engine.NewEntity(nil)
	PlayMusicEntityData{MusicId: "score", Loop: true, Volume: 1}.Init(e, h)
	PlaySoundEntityData{SoundId: "key", Trigger: "pickup", Volume: 1}.Init(e, h)
	if Trigger(e, "pickup") || Trigger(nil, "pickup") {
		t.Fatal("installed an unplayable source")
	}
}

func TestAudioTriggerDelayLoopAndMotion(t *testing.T) {
	a, err := audio.NewCapture(8000, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	// Eight mono samples at 8 kHz. Pulling a longer block tests actual looping.
	const wav = "RIFF\x2c\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00" +
		"\x40\x1f\x00\x00\x40\x1f\x00\x00\x01\x00\x08\x00data\x08\x00\x00\x00\x80\xb0\xf0\xb0\x80\x50\x10\x50"
	clip, err := a.LoadSound(assets.NewMockDB(map[string][]byte{"key": []byte(wav)}), "key")
	if err != nil {
		t.Fatal(err)
	}
	h := &engine.Host{}
	e := engine.NewEntity(nil)
	e.Transform.SetPosition(matrix.Vec3{-2, 0, 0})
	a.SetListener(matrix.Vec3Zero(), matrix.Vec3Forward(), matrix.Vec3Up())
	p := &Player{Clip: clip, trigger: "pickup", volume: 1, radius: 10, delay: .5, loop: true}
	p.attach(h, e, SoundBindingKey())
	if Trigger(e, "miss") || Trigger(e, "") || !Trigger(e, "pickup") {
		t.Fatal("unexpected trigger match")
	}
	p.tick(a, e, .25)
	if p.Handle != 0 {
		t.Fatal("delay ignored")
	}
	p.tick(a, e, .25)
	balance := func() int64 {
		a.Update3D()
		a.PullMix(512)
		pcm, ok := a.PullMix(512)
		if !ok || !a.IsValidVoiceHandle(p.Handle) {
			t.Fatal("loop failed")
		}
		var result int64
		for i := 0; i < len(pcm); i += 2 {
			result += int64(pcm[i])*int64(pcm[i]) - int64(pcm[i+1])*int64(pcm[i+1])
		}
		return result
	}
	left := balance()
	e.Transform.SetPosition(matrix.Vec3{2, 0, 0})
	p.tick(a, e, .1)
	if right := balance(); left <= 0 || right >= 0 {
		t.Fatal("voice did not follow source", left, right)
	}
	prev := p.Handle
	Trigger(e, "pickup")
	p.tick(a, e, .5)
	if a.IsValidVoiceHandle(prev) || !a.IsValidVoiceHandle(p.Handle) {
		t.Fatal("retrigger must replace the voice")
	}
	prev = p.Handle
	e.Deactivate()
	p.tick(a, e, .1)
	if a.IsValidVoiceHandle(prev) {
		t.Fatal("voice outlived active entity")
	}
}
