// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import "syscall/js"

// Each syscall/js Call converts arguments and dispatches across the WASM
// boundary. Send contiguous world draws as a single list instead. Older
// loaders have no replay function and use the direct path, as do UI and
// local shadow tiles whose draws interleave viewport and scissor changes.
// Opcodes match kaijuWebDrawsV1 in editor/project/web/main.js.
const (
	webCmdPipeline uint32 = iota + 1
	webCmdMesh
	webCmdBindings
	webCmdIndexed
	webCmdDraw
)

type webDrawList struct {
	replay, refs, words, bytes js.Value
	data                       []uint32
	frame                      uint64
	next                       int
}

// Each resource gets a JavaScript reference slot once per frame across all
// views. A mesh stores vertex and index buffers in consecutive slots.
type webDrawRef struct {
	frame uint64
	index uint32
}

func (l *webDrawList) begin() {
	if l.frame == 0 {
		l.replay = js.Global().Get("kaijuWebDrawsV1")
		if l.replay.Type() != js.TypeFunction {
			return
		}
		l.refs = js.Global().Get("Array").New()
		l.data = make([]uint32, 0, 16384)
		l.words = js.Global().Get("Uint32Array").New(cap(l.data))
		l.bytes = js.Global().Get("Uint8Array").New(l.words.Get("buffer"))
	}
	l.frame++
	l.refs.Set("length", 0)
	l.next = 0
}

func (l *webDrawList) ref(r *webDrawRef, handle js.Value) uint32 {
	if r.frame != l.frame {
		r.frame, r.index = l.frame, uint32(l.next)
		l.refs.SetIndex(l.next, handle)
		l.next++
	}
	return r.index
}

func (l *webDrawList) mesh(m *webMesh) {
	if m.ref.frame != l.frame {
		l.ref(&m.ref, m.vertices)
		l.refs.SetIndex(l.next, m.indices)
		l.next++
	}
	l.data = append(l.data, webCmdMesh, m.ref.index)
}

func (p *webPass) startBatch() {
	if p.b.draws.frame != 0 && len(p.localFaces) == 0 {
		p.batch = &p.b.draws
	}
}

func (p *webPass) finishBatch() {
	p.flushBatch()
	p.batch = nil
}

func (p *webPass) flushBatch() {
	if l := p.batch; l != nil && len(l.data) != 0 {
		// A partial replay cannot be replaced with a cached attachment.
		p.cache = nil
		js.CopyBytesToJS(l.bytes, webBytes(l.data))
		l.replay.Invoke(p.encoder, l.refs, l.words, len(l.data))
		l.data = l.data[:0]
	}
}

// The largest emission between draws is a pipeline (2), mesh (2),
// dynamic bindings (7) and indexed draw (5). Never split a command.
func (p *webPass) drawIndexed(count, instances, first, instance uint32) {
	if l := p.batch; l != nil {
		l.data = append(l.data, webCmdIndexed, count, instances, first, instance)
		if cap(l.data)-len(l.data) < 16 {
			p.flushBatch()
		}
	} else {
		p.encoder.Call("drawIndexed", count, instances, first, 0, instance)
	}
}

func (p *webPass) drawVertices(count, instances uint32) {
	if l := p.batch; l != nil {
		l.data = append(l.data, webCmdDraw, count, instances)
		if cap(l.data)-len(l.data) < 16 {
			p.flushBatch()
		}
	} else {
		p.encoder.Call("draw", count, instances)
	}
}
