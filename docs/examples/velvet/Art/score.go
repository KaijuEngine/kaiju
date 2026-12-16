// Run from src with go run ../Art/score.go. Requires ffmpeg for Ogg Vorbis encoding.
package main

import (
	"bytes"
	"encoding/binary"
	"kaijuengine.com/matrix"
	"os"
	"os/exec"
)

type scalar = matrix.Float

// Pizzicato bass, muted electric piano and bright mallet cues.
const rate = 22050

type track []scalar

func (t track) note(when, duration scalar, midi int, gain scalar) {
	start := int(when * rate)
	n := min(len(t)-start, int(duration*rate))
	freq := 440 * matrix.Pow(scalar(2), scalar(midi-69)/12)
	for i := 0; i < n; i++ {
		x := scalar(i) / scalar(n)
		phase := 6.2831853 * freq * scalar(i) / rate
		envelope := min(1, scalar(i)/90) * (1 - x) * (1 - x)
		t[start+i] += gain * envelope * (matrix.Sin(phase) + .30*matrix.Sin(phase*2.002) + .14*matrix.Sin(phase*3))
	}
}
func (t track) wav() []byte {
	b := make([]byte, 44+2*len(t))
	copy(b, "RIFF")
	put := func(i, v int) { binary.LittleEndian.PutUint32(b[i:], uint32(v)) }
	put(4, len(b)-8)
	copy(b[8:], "WAVEfmt ")
	put(16, 16)
	put(20, 0x10001)
	put(24, rate)
	put(28, 2*rate)
	put(32, 16<<16|2)
	copy(b[36:], "data")
	put(40, len(b)-44)
	for i, v := range t {
		binary.LittleEndian.PutUint16(b[44+i*2:], uint16(int16(matrix.Clamp(v, -1, 1)*32766)))
	}
	return b
}

func main() {
	cues := map[string][]int{"key": {76, 83, 88}, "ruby": {84, 91}, "smoke": {76, 72, 67, 64}, "alert": {61, 66}, "caught": {60, 57, 53, 48, 42}, "opal": {72, 76, 79, 83, 88}, "won": {67, 71, 74, 79, 83, 86, 91}}
	files := map[string][]byte{}
	for name, notes := range cues {
		t := make(track, rate*(len(notes)+4)/10)
		for i, n := range notes {
			t.note(scalar(i)*.089, .35, n, .15)
		}
		files[name] = t.wav()
	}
	music := make(track, 16*rate)
	for bar, root := range []int{38, 38, 31, 33, 38, 41, 35, 33} {
		at := scalar(bar * 2)
		for i, step := range []int{0, 7, 12, 7} {
			music.note(at+scalar(i)*.5, .43, root+step, .054)
		}
		for _, delay := range []scalar{.32, 1.23} {
			for _, tone := range []int{15, 22, 26} {
				music.note(at+delay, .39, root+tone, .013)
			}
		}
		if bar%2 == 0 {
			for i, n := range []int{26, 27, 31, 34, 39} {
				music.note(at+scalar(i)*.33, .5, root+n, .031)
			}
		}
	}

	const out = "../Content/Audio/"
	if err := os.MkdirAll(out, 0755); err != nil {
		panic(err)
	}
	for name, data := range files {
		if err := os.WriteFile(out+name+".wav", data, 0644); err != nil {
			panic(err)
		}
	}
	cmd := exec.Command("ffmpeg", "-loglevel", "error", "-y", "-f", "wav", "-i", "pipe:0", "-c:a", "libvorbis", "-q:a", "6", out+"velvet.ogg")
	cmd.Stdin = bytes.NewReader(music.wav())
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		panic(err)
	}
}
