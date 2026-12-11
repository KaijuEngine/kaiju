package audio

import (
	"encoding/binary"
	"math"
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
)

// A mono tone of exactly one second. Each test drives the mixer directly.
func toneDatabase() assets.Database {
	const rate = 8000
	data := make([]byte, 44+rate*2)
	copy(data, "RIFF")
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
	copy(data[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(data[16:], 16)
	binary.LittleEndian.PutUint16(data[20:], 1)
	binary.LittleEndian.PutUint16(data[22:], 1)
	binary.LittleEndian.PutUint32(data[24:], rate)
	binary.LittleEndian.PutUint32(data[28:], rate*2)
	binary.LittleEndian.PutUint16(data[32:], 2)
	binary.LittleEndian.PutUint16(data[34:], 16)
	copy(data[36:], "data")
	binary.LittleEndian.PutUint32(data[40:], rate*2)
	for i := range rate {
		v := int16(10000 * math.Sin(2*math.Pi*250*float64(i)/rate))
		binary.LittleEndian.PutUint16(data[44+i*2:], uint16(v))
	}
	return assets.NewMockDB(map[string][]byte{"tone": data, "empty": {}, "bad": []byte("invalid audio")})
}

func stereoEnergy(t *testing.T, a *Audio, frames int) (left, right int64) {
	t.Helper()
	pcm, ok := a.PullMix(frames)
	if !ok || len(pcm) != frames*2 {
		t.Fatalf("capture returned %d samples for %d frames", len(pcm), frames)
	}
	for i := 0; i < len(pcm); i += 2 {
		left += int64(pcm[i]) * int64(pcm[i])
		right += int64(pcm[i+1]) * int64(pcm[i+1])
	}
	return
}

func TestCapturePlayback(t *testing.T) {
	a, err := NewCapture(8000, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	db := toneDatabase()
	for _, key := range []string{"", "absent", "empty", "bad"} {
		if _, err := a.LoadSound(db, key); err == nil {
			t.Fatalf("accepted %q", key)
		}
		if _, ok := a.SoundById(key); ok {
			t.Fatalf("cached invalid clip %q", key)
		}
	}
	clip, err := a.LoadMusic(db, "tone")
	if err != nil {
		t.Fatal(err)
	}
	if cached, err := a.LoadMusic(db, "tone"); cached != clip || err != nil || clip.Length() != 1 {
		t.Fatal("music cache or duration mismatch")
	}
	_, h := a.PlayMusic("tone")
	if !a.IsValidVoiceHandle(h) || a.StreamTime(h) != 0 {
		t.Fatal("capture advanced before first pull")
	}
	l, r := stereoEnergy(t, a, 12000)
	if l == 0 || l != r || !a.IsValidVoiceHandle(h) {
		t.Fatal("looping music failed", l, r)
	}
	if !a.Seek(h, .25) || a.PlaybackPosition(h) != .25 {
		t.Fatal("backward seek failed")
	}
	if !a.Seek(h, .5) || a.PlaybackPosition(h) != .5 {
		t.Fatal("forward seek failed")
	}
	a.SetPitch(h, 2)
	stereoEnergy(t, a, 400)
	if math.Abs(a.PlaybackPosition(h)-.6) > .001 {
		t.Fatal("pitch did not advance source time", a.PlaybackPosition(h))
	}
	a.SetMusicVoiceGain(h, .25)
	a.PullMix(512) // Let the volume ramp settle.
	quiet, _ := stereoEnergy(t, a, 256)
	a.SetMusicVoiceGain(h, 1)
	a.PullMix(512)
	loud, _ := stereoEnergy(t, a, 256)
	if quiet == 0 || loud < quiet*8 {
		t.Fatal("relative voice gain did not affect the mix", quiet, loud)
	}
	a.Stop(h)
	if a.Seek(h, .25) || a.IsValidVoiceHandle(h) {
		t.Fatal("stopped voice is still usable")
	}
	a.UnloadClip(clip)
	if _, ok := a.MusicById("tone"); ok {
		t.Fatal("unloaded music still cached")
	}
	a.Close()
	a.Close()
	if _, ok := a.PullMix(32); ok {
		t.Fatal("closed capture returned samples")
	}
}

func TestCaptureSpatial(t *testing.T) {
	a, err := NewCapture(8000, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	clip, err := a.LoadSound(toneDatabase(), "tone")
	if err != nil {
		t.Fatal(err)
	}
	a.SetListener(matrix.Vec3Zero(), matrix.Vec3Forward(), matrix.Vec3Up())
	h := a.Play3D(clip, matrix.Vec3{-2, 0, 0}, 1, 10, 1, true)
	a.Update3D()
	l1, r1 := stereoEnergy(t, a, 1024)
	a.Move3D(h, matrix.Vec3{2, 0, 0}, 1, 10, 1)
	a.Update3D()
	a.PullMix(512)
	l2, r2 := stereoEnergy(t, a, 1024)
	if l1 <= r1 || l2 >= r2 {
		t.Fatalf("left/right energy before and after move: %d/%d, %d/%d", l1, r1, l2, r2)
	}
	a.StopSource(clip)
	if a.IsValidVoiceHandle(h) {
		t.Fatal("StopSource left a spatial voice playing")
	}
}
