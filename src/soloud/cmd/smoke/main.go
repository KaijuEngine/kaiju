// Command smoke plays a tone and synthesized speech and reports device progress.
// Run from the Go module, for example:
//
//	go run ./soloud/cmd/smoke wasapi 2 -strict
//	go run -tags soloud_openal ./soloud/cmd/smoke openal 2 -strict
package main

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"time"

	"kaijuengine.com/soloud"
	_ "kaijuengine.com/soloud/backend" // registers the build-tag-gated device backends
)

func main() {
	backendName := "auto"
	if len(os.Args) > 1 {
		backendName = os.Args[1]
	}
	duration := 3 * time.Second
	if len(os.Args) > 2 {
		if d, err := strconv.Atoi(os.Args[2]); err == nil && d > 0 {
			duration = time.Duration(d) * time.Second
		}
	}
	strict := len(os.Args) > 3 && os.Args[3] == "-strict"

	backendID, ok := map[string]uint{
		"auto":    soloud.AUTO,
		"winmm":   soloud.WINMM,
		"wasapi":  soloud.WASAPI,
		"openal":  soloud.OPENAL,
		"oss":     soloud.OSS,
		"nosound": soloud.NOSOUND,
		"null":    soloud.NULLDRIVER,
	}[backendName]
	if !ok {
		fmt.Printf("unknown backend %q (want auto|winmm|wasapi|oss|openal|nosound|null)\n", backendName)
		os.Exit(2)
	}

	s := soloud.NewSoloud()
	// Flags: CLIP_ROUNDOFF, like the C++ demos. AUTO samplerate/buffersize
	// (the device backends negotiate the device rate; WASAPI's AUTO default
	// is 48000/4096, WINMM's 4096).
	res := s.Init(soloud.CLIP_ROUNDOFF, backendID, soloud.AUTO, soloud.AUTO, 2)
	if res != soloud.SO_NO_ERROR {
		fmt.Printf("init failed: %s\n", s.GetErrorString(res))
		os.Exit(1)
	}
	defer s.Deinit()

	fmt.Printf("backend:        %s (id %d)\n", s.GetBackendString(), s.GetBackendId())
	fmt.Printf("samplerate:     %d Hz\n", s.GetBackendSamplerate())
	fmt.Printf("buffer size:    %d samples\n", s.GetBackendBufferSize())
	fmt.Printf("channels:       %d\n", s.GetBackendChannels())

	deviceBackend := s.GetBackendId() == soloud.WINMM || s.GetBackendId() == soloud.WASAPI ||
		s.GetBackendId() == soloud.OPENAL || s.GetBackendId() == soloud.OSS
	if strict && !deviceBackend {
		fmt.Println("FAIL: -strict requested a device backend but got", s.GetBackendString())
		os.Exit(1)
	}

	start := time.Now()
	skipPlay := len(os.Args) > 3 && os.Args[3] == "-noplay"
	if !skipPlay {
		// 1) A 440 Hz sine tone, 1 second, generated like demos/common's
		// generateSample: 16-bit raw wave through Wav.
		const toneRate = 44100
		tone := make([]int16, toneRate)
		for i := range tone {
			tone[i] = int16(math.Sin(float64(i)*math.Pi*2*440/float64(toneRate)) * 12000)
		}
		wav := soloud.NewWav()
		if res := wav.LoadRawWave16(tone, uint(len(tone)), toneRate, 1); res != soloud.SO_NO_ERROR {
			fmt.Printf("tone load failed: %s\n", s.GetErrorString(res))
			os.Exit(1)
		}
		toneHandle := s.Play(&wav.AudioSource, 0.5, 0, false, 0)

		// 2) Speech "Hello!" (the demos/null smoke line).
		speech := soloud.NewSpeech()
		if res := speech.SetText("Hello!"); res != soloud.SO_NO_ERROR {
			fmt.Printf("speech settext failed: %s\n", s.GetErrorString(res))
			os.Exit(1)
		}
		speechHandle := s.Play(&speech.AudioSource, 1.0, 0, false, 0)

		var peakStreamTime float64
		for time.Since(start) < duration {
			time.Sleep(250 * time.Millisecond)
			peakStreamTime = max(peakStreamTime, s.GetStreamTime(toneHandle), s.GetStreamTime(speechHandle))
			fmt.Printf("t=%4.1fs voices=%d active=%d toneAlive=%v speechAlive=%v\n",
				time.Since(start).Seconds(),
				s.GetVoiceCount(), s.GetActiveVoiceCount(),
				s.IsValidVoiceHandle(toneHandle), s.IsValidVoiceHandle(speechHandle))
		}
		fmt.Printf("rendered voice time: %.3fs\n", peakStreamTime)
		if strict && peakStreamTime <= 0 {
			fmt.Println("FAIL: device did not advance the voices")
			os.Exit(1)
		}
	}

	s.StopAll()
	fmt.Println("smoke OK")
}
