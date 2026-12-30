//go:build js

/******************************************************************************/
/* webaudio.go                                                                */
/******************************************************************************/
/* Pure-Go WebAudio backend for js/wasm â€” Phase 13 of the SoLoud port plan.   */
/*                                                                            */
/* The C++ 20200207 snapshot has no WebAudio backend (its emscripten builds   */
/* drove SDL2 audio); this file is therefore a Go-native backend, not a 1:1   */
/* port, written against the same xxx_init/cleanup contract as the other      */
/* device backends (wasapi.go, winmm.go, alsa.go, oss.go). It registers under */
/* a new WEBAUDIO BACKENDS id (Go-port extension appended after the C++ enum) */
/* and is AUTO-capable: on js/wasm builds Soloud::AUTO resolves to WebAudio.  */
/*                                                                            */
/* Mixing runs on the browser main thread alongside the WASM renderer.      */
/* Schedule short, contiguous, one-shot blocks on the AudioContext clock.     */
/* Already scheduled audio keeps playing while the renderer is busy.         */
/* The device sample rate drives both mixing and block timestamps.           */
/******************************************************************************/

package backend

import (
	"fmt"
	"math"
	"syscall/js"
	"unsafe"

	"kaijuengine.com/soloud"
)

// webAudioDefaultBufferSize is the AUTO default passed to RegisterBackend
// (mirrors the `if (aBufferSize == Soloud::AUTO) buffersize = N;` default of
// the other AUTO-capable backends; Init resolves it before webaudioInit).
const webAudioDefaultBufferSize = 2048

// webAudioData mirrors the per-backend data struct of the C++ backends
// (SoLoudWebAudioData, had the C++ had one).
type webAudioData struct {
	// soloud mirrors Soloud *soloud.
	soloud *soloud.Soloud
	// ctx is the AudioContext.
	ctx js.Value
	// The context owns each scheduled source until its block has played.
	timer     js.Value
	frame     js.Value
	rate      int
	next      float64
	underruns int
	// mixBuffer holds samples*channels interleaved floats.
	mixBuffer []float32
	// channelBuffer is the preallocated per-channel deinterleave scratch.
	channelBuffer []float32
	// channelBytes reinterprets channelBuffer as bytes (computed once at
	// init) so the channel copy needs no further conversion or allocation.
	channelBytes []byte
	// jsU8 is a preallocated Uint8Array (samples*4) receiving the channel
	// bytes; jsF32 is a Float32Array view over the same ArrayBuffer.
	// copyToChannel then bulk-copies into the output channel.
	jsU8  js.Value
	jsF32 js.Value
	// samples is the frame count in one scheduled block.
	samples int
	// channels is the output channel count (1 or 2).
	channels int
	// onaudio is the queue refill callback (released on cleanup).
	onaudio, onstate js.Func
	// gestureFuncs are the autoplay-policy resume listeners (released and
	// removed on cleanup).
	gestureFuncs []js.Func
	// noopCatch swallows promise rejections from fire-and-forget resume()
	// calls (browsers surface unhandled rejections as console errors).
	noopCatch js.Func
	// mixes counts scheduled blocks (health hook).
	mixes uint64
	// status is the persistent window.__kaijuSoloudStatus object.
	status js.Value
}

// Keep the same power-of-two mixing sizes as the legacy callback backend.
func webaudioRoundBufferSize(aBuffer uint) int {
	b := int(aBuffer)
	if b < 256 {
		b = 256
	}
	p := 256
	for p < b && p < 16384 {
		p *= 2
	}
	if p > 16384 {
		p = 16384
	}
	return p
}

// webaudioNewContext creates an AudioContext, recovering the syscall/js
// panic a constructor throw surfaces (same treatment as the engine's
// platform/audio web backend).
func webaudioNewContext() (ctx js.Value, err error) {
	defer func() {
		if r := recover(); r != nil {
			ctx = js.Undefined()
			err = jsPanicError(r)
		}
	}()
	ctor := js.Global().Get("AudioContext")
	if ctor.IsUndefined() || ctor.IsNull() {
		// Safari historically exposed the constructor as webkitAudioContext.
		ctor = js.Global().Get("webkitAudioContext")
	}
	if ctor.IsUndefined() || ctor.IsNull() {
		return js.Undefined(), jsPanicError("WebAudio: AudioContext is not available in this browser")
	}
	return ctor.New(), nil
}

// jsPanicError renders a recovered panic value (a js.Error, a *js.Error, or
// any other value) as an error.
func jsPanicError(r any) error {
	switch v := r.(type) {
	case js.Error:
		return v
	case *js.Error:
		return v
	default:
		return &js.Error{Value: js.ValueOf(fmt.Sprintf("%v", r))}
	}
}

// webaudioResume asks the AudioContext to resume when autoplay policy has it
// suspended. Fire-and-forget: the promise may stay pending until a user
// gesture, so it must not be awaited (and its rejection must be swallowed).
func webaudioResume(data *webAudioData) {
	state := data.ctx.Get("state")
	if state.Type() == js.TypeString && state.String() == "suspended" {
		p := data.ctx.Call("resume")
		if p.Type() == js.TypeObject {
			p.Call("catch", data.noopCatch)
		}
	}
}

// webaudioWireGestureListeners installs pointerdown/keydown/touchstart
// listeners that resume the context (autoplay policy). The funcs are kept
// for cleanup.
func webaudioWireGestureListeners(data *webAudioData) {
	doc := js.Global().Get("document")
	if doc.IsUndefined() || doc.IsNull() {
		return
	}
	for _, ev := range []string{"pointerdown", "keydown", "touchstart"} {
		f := js.FuncOf(func(this js.Value, args []js.Value) any {
			webaudioResume(data)
			return nil
		})
		doc.Call("addEventListener", ev, f)
		data.gestureFuncs = append(data.gestureFuncs, f)
	}
}

// Keep the channel scratch on both sides of the WASM boundary. Copy into
// fresh browser-owned audio so later mixes cannot alter a queued block.
func (data *webAudioData) schedule() {
	out := data.ctx.Call("createBuffer", data.channels, data.samples, data.rate)
	data.soloud.Mix(data.mixBuffer, uint(data.samples))
	peak := 0.0
	for ch := 0; ch < data.channels; ch++ {
		for i := 0; i < data.samples; i++ {
			s := data.mixBuffer[i*data.channels+ch]
			data.channelBuffer[i] = s
			peak = max(peak, math.Abs(float64(s)))
		}
		js.CopyBytesToJS(data.jsU8, data.channelBytes)
		out.Call("copyToChannel", data.jsF32, ch)
	}

	source := data.ctx.Call("createBufferSource")
	source.Set("buffer", out)
	source.Call("connect", data.ctx.Get("destination"))
	start, drained := data.blockStart(data.ctx.Get("currentTime").Float())
	if drained {
		data.underruns++
		data.status.Set("underruns", data.underruns)
	}
	source.Call("start", start)
	data.mixes++
	data.status.Set("mixes", int(data.mixes))
	data.status.Set("peak", peak)
}

func (data *webAudioData) blockStart(now float64) (float64, bool) {
	drained := data.next != 0 && data.next < now
	if data.next == 0 || data.next < now {
		// A long stall or a throttled background tab can drain the queue.
		// Restart at the current clock, never replay an expired block.
		data.next = now + 128/float64(data.rate)
	}
	start := data.next
	data.next += float64(data.samples) / float64(data.rate)
	return start, drained
}

// Service the queue before rendering, with a timer for missed animation
// frames. The audio clock alone determines whether work is due. Snapshot
// the deadline so a slow mixer cannot get caught in a catch-up loop.
func webaudioRefill(data *webAudioData) js.Func {
	return js.FuncOf(func(this js.Value, args []js.Value) any {
		if len(args) > 0 {
			data.frame = js.Global().Call("requestAnimationFrame", data.onaudio)
		}
		now := data.ctx.Get("currentTime").Float()
		seconds := float64(data.samples) / float64(data.rate)
		until := now + max(.115, seconds)
		for n := 0; n < 32 && data.next < until; n++ {
			data.schedule()
		}
		return nil
	})
}

// Autoplay and background tabs can leave the audio clock stopped indefinitely.
// Avoid two browser callbacks and JS string conversions every frame while idle.
func (data *webAudioData) updateClock() {
	state := data.ctx.Get("state")
	data.status.Set("state", state)
	if state.String() != "running" {
		data.stopClock()
		return
	}
	if data.timer.IsUndefined() {
		data.timer = js.Global().Call("setInterval", data.onaudio, 40)
		if js.Global().Get("requestAnimationFrame").Truthy() {
			data.frame = js.Global().Call("requestAnimationFrame", data.onaudio)
		}
	}
}

func (data *webAudioData) stopClock() {
	if !data.timer.IsUndefined() {
		js.Global().Call("clearInterval", data.timer)
		data.timer = js.Undefined()
	}
	if !data.frame.IsUndefined() {
		js.Global().Call("cancelAnimationFrame", data.frame)
		data.frame = js.Undefined()
	}
}

// webaudioCleanup mirrors the C++ xxxCleanup(Soloud*) contract.
func webaudioCleanup(aSoloud *soloud.Soloud) {
	if aSoloud.BackendData() == nil {
		return
	}
	data := aSoloud.BackendData().(*webAudioData)

	data.ctx.Call("removeEventListener", "statechange", data.onstate)
	data.onstate.Release()
	data.stopClock()
	data.onaudio.Release()

	// Remove and release the autoplay-policy gesture listeners.
	doc := js.Global().Get("document")
	if !doc.IsUndefined() && !doc.IsNull() {
		for _, f := range data.gestureFuncs {
			doc.Call("removeEventListener", "pointerdown", f)
			doc.Call("removeEventListener", "keydown", f)
			doc.Call("removeEventListener", "touchstart", f)
			f.Release()
		}
	}
	data.noopCatch.Release()

	// Close the AudioContext (returns a promise; fire-and-forget).
	func() {
		defer func() { _ = recover() }()
		p := data.ctx.Call("close")
		if p.Type() == js.TypeObject {
			p.Call("catch", js.Global().Get("Boolean"))
		}
	}()

	// delete data â€” GC no-op; drop the references 1:1 with the C++ delete
	// order (the slices die with the backend data).
	data.mixBuffer = nil
	data.channelBuffer = nil
	aSoloud.SetBackendData(nil)
}

// webaudioInit mirrors the xxx_init(Soloud*, aFlags, aSamplerate, aBuffer,
// aChannels) entry point contract.
//
// aSamplerate is intentionally ignored: the AudioContext's device-reported
// rate is authoritative (see the file header). aChannels accepts AUTO (0 â†’
// 2), 1 or 2.
func webaudioInit(aSoloud *soloud.Soloud, aFlags uint, aSamplerate uint, aBuffer uint, aChannels uint) soloud.Result {
	channels := int(aChannels)
	if channels == 0 { // AUTO
		channels = 2
	}
	if channels != 1 && channels != 2 {
		return soloud.INVALID_PARAMETER
	}
	samples := webaudioRoundBufferSize(aBuffer)

	data := &webAudioData{
		soloud:   aSoloud,
		samples:  samples,
		channels: channels,
	}
	data.noopCatch = js.FuncOf(func(this js.Value, args []js.Value) any { return nil })

	// Create the context and read the device-reported sample rate.
	ctx, err := webaudioNewContext()
	if err != nil {
		data.noopCatch.Release()
		return soloud.UNKNOWN_ERROR
	}
	data.ctx = ctx
	deviceRate := ctx.Get("sampleRate").Int()
	if deviceRate <= 0 {
		deviceRate = 44100
	}

	data.rate = deviceRate
	data.mixBuffer = make([]float32, samples*channels)
	data.channelBuffer = make([]float32, samples)
	// The one documented alignment-free reinterpretation (see
	// schedule): channelBuffer viewed as bytes, computed once.
	data.channelBytes = unsafe.Slice((*byte)(unsafe.Pointer(&data.channelBuffer[0])), len(data.channelBuffer)*4)
	data.jsU8 = js.Global().Get("Uint8Array").New(len(data.channelBytes))
	data.jsF32 = js.Global().Get("Float32Array").New(data.jsU8.Get("buffer"), 0, samples)

	// Persistent mix-health status object (window.__kaijuSoloudStatus).
	status := js.Global().Get("Object").New()
	status.Set("backend", "webaudio")
	status.Set("sampleRate", deviceRate)
	status.Set("bufferSize", samples)
	status.Set("channels", channels)
	status.Set("mixes", 0)
	status.Set("underruns", 0)
	status.Set("peak", 0)
	data.status = status
	js.Global().Set("__kaijuSoloudStatus", status)

	// Finish mixer initialization before starting the refill timer.
	aSoloud.SetBackendData(data)
	aSoloud.SetBackendCleanupFunc(webaudioCleanup)
	// postinit with the device-reported sample rate; the buffer size is
	// per-callback samples (the SDL2 convention, not OSS's *channels quirk).
	aSoloud.BackendPostInit(uint(deviceRate), uint(samples), aFlags, uint(channels))
	aSoloud.SetBackendString("WebAudio")

	data.onaudio = webaudioRefill(data)
	data.onstate = js.FuncOf(func(js.Value, []js.Value) any {
		data.updateClock()
		return nil
	})
	ctx.Call("addEventListener", "statechange", data.onstate)
	data.updateClock()
	webaudioWireGestureListeners(data)
	webaudioResume(data)
	return soloud.SO_NO_ERROR
}

// init registers the backend under its BACKENDS id. AUTO-capable with the
// 2048 AUTO buffer default; on js/wasm builds Soloud::AUTO resolves to
// WebAudio (the dispatch order in the core package consults WEBAUDIO before
// the always-compiled-in NOSOUND fallback).
func init() {
	soloud.RegisterBackend(soloud.WEBAUDIO, webaudioInit, true, webAudioDefaultBufferSize)
}
