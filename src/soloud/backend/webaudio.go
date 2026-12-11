//go:build js

/******************************************************************************/
/* webaudio.go                                                                */
/******************************************************************************/
/* Pure-Go WebAudio backend for js/wasm — Phase 13 of the SoLoud port plan.   */
/*                                                                            */
/* The C++ 20200207 snapshot has no WebAudio backend (its emscripten builds   */
/* drove SDL2 audio); this file is therefore a Go-native backend, not a 1:1   */
/* port, written against the same xxx_init/cleanup contract as the other      */
/* device backends (wasapi.go, winmm.go, alsa.go, oss.go). It registers under */
/* a new WEBAUDIO BACKENDS id (Go-port extension appended after the C++ enum) */
/* and is AUTO-capable: on js/wasm builds Soloud::AUTO resolves to WebAudio.  */
/*                                                                            */
/* Mechanism (plan Phase 13): an AudioContext + ScriptProcessorNode feeds     */
/* soloud.Mix() on the audio callback thread. Every buffer is preallocated    */
/* at init (mix buffer + deinterleave scratch); the per-callback path does    */
/* no Go heap allocation beyond the unavoidable small js.Value wrappers the   */
/* syscall/js bridge creates, keeping wasm memory flat over long runs. The    */
/* plan's single documented alignment-free buffer helper lives here too       */
/* (copyChannelToJS: []float32 → []byte reinterpretation computed once).      */
/*                                                                            */
/* Device-reported sample rate: the AudioContext rate is authoritative        */
/* (WebAudio cannot renegotiate it), so postinit always receives              */
/* ctx.sampleRate regardless of the requested rate — mixing at any other      */
/* rate would shift playback pitch, since the ScriptProcessor consumes at     */
/* the context rate. This mirrors the C++ SDL2 backend, which mixes at the    */
/* device-obtained freq.                                                      */
/*                                                                            */
/* Buffer size: ScriptProcessorNode requires a power-of-two callback size in  */
/* [256, 16384]; the resolved aBufferSize is rounded up to the next power of  */
/* two and clamped.                                                           */
/*                                                                            */
/* Autoplay policy: browsers start the context suspended until a user         */
/* gesture. The backend wires one-time pointerdown/keydown/touchstart         */
/* listeners that resume() the context (fire-and-forget), and the mix         */
/* callback also resumes a suspended context when it observes one. The        */
/* webdev test harness additionally launches Brave with                       */
/* --autoplay-policy=no-user-gesture-required so automated runs play.         */
/*                                                                            */
/* Mix health hook: a persistent window.__kaijuSoloudStatus object (created   */
/* once at init, fields updated in-place from the callback — no per-callback  */
/* JS object allocation) exposes {backend, state, sampleRate, bufferSize,     */
/* channels, mixes, peak} for the __kaijuTestStatus-style smoke harness.      */
/*                                                                            */
/* Failure paths release every JS resource they created before returning an   */
/* error (unlike the raw-fd backends, a leaked AudioContext cannot be         */
/* closed by a later Deinit), so mBackendData/mBackendCleanupFunc are only    */
/* installed once init is guaranteed to succeed.                             */
/******************************************************************************/

package backend

import (
	"fmt"
	"math"
	"sync/atomic"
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
	// node is the ScriptProcessorNode.
	node js.Value
	// mixBuffer is the preallocated interleaved mix target
	// (samples*channels floats), the counterpart of the C++ backends'
	// `float *buffer` / AlignedFloatBuffer. Allocated once; the callback
	// path must not allocate.
	mixBuffer []float32
	// channelBuffer is the preallocated per-channel deinterleave scratch.
	channelBuffer []float32
	// channelBytes reinterprets channelBuffer as bytes (computed once at
	// init; see copyChannelToJS) so the callback path performs no unsafe
	// reinterpretation and no allocation.
	channelBytes []byte
	// jsU8 is a preallocated Uint8Array (samples*4) receiving the channel
	// bytes; jsF32 is a Float32Array view over the same ArrayBuffer.
	// Float32Array.set(jsF32) then bulk-copies into the output channel.
	jsU8  js.Value
	jsF32 js.Value
	// samples is the per-callback sample count (the ScriptProcessor
	// buffer size).
	samples int
	// channels is the output channel count (1 or 2).
	channels int
	// onaudio is the onaudioprocess handler (released on cleanup).
	onaudio js.Func
	// gestureFuncs are the autoplay-policy resume listeners (released and
	// removed on cleanup).
	gestureFuncs []js.Func
	// noopCatch swallows promise rejections from fire-and-forget resume()
	// calls (browsers surface unhandled rejections as console errors).
	noopCatch js.Func
	// mixes counts onaudioprocess invocations (health hook).
	mixes atomic.Uint64
	// peak is the max |sample| of the most recent mix (callback-thread
	// only; published to the status object throttled).
	peak float64
	// status is the persistent window.__kaijuSoloudStatus object.
	status js.Value
}

// webaudioRoundBufferSize clamps aBufferSize into the ScriptProcessorNode
// range and rounds up to the next power of two (the node rejects other
// sizes). 256..16384 are the spec's valid AudioBuffer sizes for
// createScriptProcessor.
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

// copyChannelToJS bulk-copies one deinterleaved channel into the
// ScriptProcessor's output Float32Array for that channel.
//
// This is the plan §1's one documented alignment-free buffer helper: the
// Go float32 scratch is reinterpreted as bytes (computed ONCE at init into
// webAudioData.channelBytes — the callback path performs no unsafe
// reinterpretation), bounced through a preallocated Uint8Array with
// CopyBytesToJS, and handed to Float32Array.set via a preallocated
// Float32Array view of the same ArrayBuffer. No per-callback allocation.
func copyChannelToJS(data *webAudioData, outBuffer js.Value, channel int) {
	js.CopyBytesToJS(data.jsU8, data.channelBytes)
	outBuffer.Call("getChannelData", channel).Call("set", data.jsF32)
}

// webaudioOnAudioProcess is the ScriptProcessorNode callback: mix one buffer
// on the audio thread and hand it to the output channels. This runs on the
// browser's audio path — no allocation, no blocking calls.
func webaudioOnAudioProcess(data *webAudioData) js.Func {
	return js.FuncOf(func(this js.Value, args []js.Value) any {
		event := args[0]
		out := event.Get("outputBuffer")

		data.soloud.Mix(data.mixBuffer, uint(data.samples))

		// Deinterleave 1212.. into 1111./2222. per channel and track the
		// peak magnitude for the health hook, in the same pass.
		peak := 0.0
		for ch := 0; ch < data.channels; ch++ {
			for i := 0; i < data.samples; i++ {
				s := data.mixBuffer[i*data.channels+ch]
				data.channelBuffer[i] = s
				a := math.Abs(float64(s))
				if a > peak {
					peak = a
				}
			}
			copyChannelToJS(data, out, ch)
		}
		data.peak = peak
		mixes := data.mixes.Add(1)

		// A suspended context stops scheduling callbacks; if we ever see
		// one (policy change, tab restore), ask for a resume.
		webaudioResume(data)

		// Publish health throttled (every 8 mixes) — the status object is
		// updated in place, so this allocates nothing on the JS heap.
		if mixes%8 == 0 {
			data.status.Set("mixes", int(mixes))
			data.status.Set("peak", peak)
			state := data.ctx.Get("state")
			if state.Type() == js.TypeString {
				data.status.Set("state", state.String())
			}
		}
		return nil
	})
}

// webaudioCleanup mirrors the C++ xxxCleanup(Soloud*) contract.
func webaudioCleanup(aSoloud *soloud.Soloud) {
	if aSoloud.BackendData() == nil {
		return
	}
	data := aSoloud.BackendData().(*webAudioData)

	// Stop scheduling callbacks first, then release the handler.
	func() {
		defer func() { _ = recover() }() // disconnect throws if already gone
		data.node.Call("disconnect")
	}()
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
			p.Call("catch", js.FuncOf(func(this js.Value, args []js.Value) any { return nil }))
		}
	}()

	// delete data — GC no-op; drop the references 1:1 with the C++ delete
	// order (the slices die with the backend data).
	data.mixBuffer = nil
	data.channelBuffer = nil
	aSoloud.SetBackendData(nil)
}

// webaudioInit mirrors the xxx_init(Soloud*, aFlags, aSamplerate, aBuffer,
// aChannels) entry point contract.
//
// aSamplerate is intentionally ignored: the AudioContext's device-reported
// rate is authoritative (see the file header). aChannels accepts AUTO (0 →
// 2), 1 or 2; anything else is INVALID_PARAMETER (the ScriptProcessor
// destination is stereo, and the null driver's guard style is kept).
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

	// Create the ScriptProcessorNode and preallocate every buffer.
	node := ctx.Call("createScriptProcessor", samples, 0, channels)
	data.node = node
	data.mixBuffer = make([]float32, samples*channels)
	data.channelBuffer = make([]float32, samples)
	// The one documented alignment-free reinterpretation (see
	// copyChannelToJS): channelBuffer viewed as bytes, computed once.
	data.channelBytes = unsafe.Slice((*byte)(unsafe.Pointer(&data.channelBuffer[0])), len(data.channelBuffer)*4)
	data.jsU8 = js.Global().Get("Uint8Array").New(len(data.channelBytes))
	data.jsF32 = js.Global().Get("Float32Array").New(data.jsU8.Get("buffer"), 0, samples)

	// Persistent mix-health status object (window.__kaijuSoloudStatus).
	status := js.Global().Get("Object").New()
	status.Set("backend", "webaudio")
	state := ctx.Get("state")
	if state.Type() == js.TypeString {
		status.Set("state", state.String())
	}
	status.Set("sampleRate", deviceRate)
	status.Set("bufferSize", samples)
	status.Set("channels", channels)
	status.Set("mixes", 0)
	status.Set("peak", 0)
	data.status = status
	js.Global().Set("__kaijuSoloudStatus", status)

	// Init is now guaranteed to succeed: install the backend contract and
	// run postinit BEFORE wiring the callback — once the node is connected
	// the audio callback can fire immediately, and it needs the scratch
	// buffers postinit allocates.
	aSoloud.SetBackendData(data)
	aSoloud.SetBackendCleanupFunc(webaudioCleanup)
	// postinit with the device-reported sample rate; the buffer size is
	// per-callback samples (the SDL2 convention, not OSS's *channels quirk).
	aSoloud.BackendPostInit(uint(deviceRate), uint(samples), aFlags, uint(channels))
	aSoloud.SetBackendString("WebAudio")

	// Wire the callback, connect to the destination, and start mixing.
	data.onaudio = webaudioOnAudioProcess(data)
	node.Set("onaudioprocess", data.onaudio)
	node.Call("connect", ctx.Get("destination"))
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
