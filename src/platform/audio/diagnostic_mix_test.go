package audio

import "testing"

func TestDiagnosticMix(t *testing.T) {
	a := newTestAudio()
	p := &gainTestPlatform{levels: map[VoiceHandle]float32{}}
	a.platform = p
	sound := &AudioClip{isSFX: true}
	music := &AudioClip{}
	playing := a.PlayWithGain(sound, .8)
	loop := a.PlayWithGain(music, .6)
	if !a.SetDiagnosticMix(DiagnosticMix{Master: .5, Music: 0, Sound: .5}) || p.levels[playing] != .1 || p.levels[loop] != 0 {
		t.Fatal("trims ignored on live handles", p.levels)
	}
	if a.SoundVolume() != .5 || a.IsMusicMuted() {
		t.Fatal("game settings overwritten")
	}
	if a.SetDiagnosticMix(DiagnosticMix{Master: 2}) || a.DiagnosticMix().Master != .5 {
		t.Fatal("invalid mix applied")
	}
	next := a.PlayWithGain(sound, .4)
	if p.levels[next] != .05 {
		t.Fatal("trim lost on new voice")
	}
	if p.levels[a.Play(sound)] != .125 {
		t.Fatal("uncached voice ignored diagnostic mix")
	}
	if m, s := a.ActiveVoices(); m != 1 || s != 3 {
		t.Fatal(m, s)
	}
	a.MuteSounds()
	a.SetMusicVolume(.75)
	if p.levels[next] != 0 || p.levels[loop] != 0 {
		t.Fatal("trim or mute overridden")
	}
	a.SetDiagnosticMix(DiagnosticMix{1, 1, 1})
	if p.levels[playing] != 0 || p.levels[loop] < .449 || p.levels[loop] > .451 {
		t.Fatal("reset clobbered game mix", p.levels)
	}
	a.UnmuteSounds()
	if p.levels[playing] != .4 {
		t.Fatal("mute cache changed")
	}
}
