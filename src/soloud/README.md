# SoLoud audio

This package is Adventure's Go port of SoLoud 20200207, adapted for Kaiju. It includes the mixer, spatial voices, filters, speech, and WAV, MP3, FLAC and Ogg Vorbis decoders. Ordinary game and editor code uses `host.Audio()`. For direct use of `soloud.NewSoloud()`, import `kaijuengine.com/soloud/backend` for device registration and call `Deinit()` when finished.

| Target | Default | Optional device output |
| --- | --- | --- |
| Windows (amd64 and arm64) | WASAPI | WinMM with `soloud_winmm`, OpenAL with `soloud_openal` |
| Linux and SteamOS | NoSound | OSS with `soloud_oss`, OpenAL on amd64 with `soloud_openal` |
| macOS (amd64 and arm64) | CoreAudio | None |
| iOS and Android | NoSound | Device support deferred |
| js/wasm (mixer package) | WebAudio | Requires a browser audio context |

`NoSound` runs the mixer in real time when no device initializes. `Audio.BackendName()` reports the selected output. Use `audio.NewCapture(sampleRate, channels)` and `PullMix(frames)` to render interleaved signed 16-bit samples offline. Release either kind of device with `Close()`. `Audio.Seek(handle, seconds)` returns true on success, reversing the old binding's boolean.

From `src`, run `go test ./soloud/... ./platform/audio` with `CGO_ENABLED=0`. On Windows, `go run ./soloud/cmd/smoke wasapi 2 -strict` exercises the device. Mixer and decoder regression fixtures live under `testdata`. The file `lastknown.wav` contains the upstream reference output.

The port is derived from the [SoLoud audio engine](https://soloud-audio.com/). See the [upstream license](../../licenses/third-party/SoLoud-LICENSE.txt) and [component notices](../../licenses/third-party/SoLoud-third-party.txt).
