package audio

import (
	"testing"

	"kaijuengine.com/engine/assets"
)

func TestAudioPreviewReloadAndMute(t *testing.T) {
	a, err := NewCapture(8000, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	db := toneDatabase()
	cached, err := a.LoadSound(db, "tone")
	if err != nil {
		t.Fatal(err)
	}
	bad := assets.NewMockDB(map[string][]byte{"tone": []byte("changed")})
	if _, err = a.LoadPreview(bad, "tone", true); err == nil {
		t.Fatal("preview reused stale data")
	}
	for _, sound := range []bool{true, false} {
		clip, err := a.LoadPreview(db, "tone", sound)
		if err != nil || clip == cached {
			t.Fatal("expected fresh clip", err)
		}
		if sound {
			a.MuteSounds()
		} else {
			a.MuteMusic()
		}
		h := a.PlayWithGain(clip, .5)
		a.SetLooping(h, true)
		if l, r := stereoEnergy(t, a, 9000); l != 0 || r != 0 || !a.IsValidVoiceHandle(h) {
			t.Fatal("muted loop", l, r)
		}
		if sound {
			a.UnmuteSounds()
		} else {
			a.UnmuteMusic()
		}
		a.PullMix(512)
		if l, r := stereoEnergy(t, a, 256); l == 0 || r == 0 {
			t.Fatal("silent after unmute")
		}
		a.Stop(h)
	}
	if c, _ := a.SoundById("tone"); c != cached {
		t.Fatal("preview changed shared cache")
	}
}
