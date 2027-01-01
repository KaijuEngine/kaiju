//go:build linux && !android && (editor || filedrop)

package windowing

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"kaijuengine.com/platform/dynlib"
)

func TestParseTextURIList(t *testing.T) {
	hostname, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	data := "# comment\r\n" +
		"\r\n" +
		"file:///home/user/plain.txt\r\n" +
		"file://localhost/home/user/with%20space-%E4%B8%96%E7%95%8C.txt\n" +
		"file://" + hostname + "/home/user/plus+sign.txt\r\n" +
		"file://other.invalid/home/user/remote.txt\r\n" +
		"https://example.invalid/page\r\n" +
		"file:relative.txt\r\n" +
		"file:///home/user/nul%00name.txt\r\n" +
		"/home/user/bare\x00name.txt\r\n" +
		"/home/user/bare%20path.txt\r\n" +
		"FILE:///home/user/upper.txt\r\n" +
		"file:///home/user/%zz-%25.txt"
	want := []string{
		"/home/user/plain.txt",
		"/home/user/with space-\u4e16\u754c.txt",
		"/home/user/plus+sign.txt",
		"/home/user/bare path.txt",
		"/home/user/upper.txt",
		"/home/user/%zz-%.txt",
	}
	if got := parseTextURIList(data); !slices.Equal(got, want) {
		t.Fatalf("parseTextURIList =\n%q\nwant\n%q", got, want)
	}
}

func TestXdndPointPacking(t *testing.T) {
	for _, p := range [][2]int32{{0, 0}, {100, 200}, {-10, -20}, {32767, -32768}} {
		v := packXdndPoint(p[0], p[1])
		if x, y := unpackXdndPoint(v); x != p[0] || y != p[1] {
			t.Errorf("unpack(pack(%v)) = (%d, %d)", p, x, y)
		}
	}
}

func encodeTestURIPath(path string) string {
	var b strings.Builder
	for i := 0; i < len(path); i++ {
		c := path[i]
		switch {
		case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9':
			b.WriteByte(c)
		case c == '/' || c == '+' || c == '.' || c == '-' || c == '_' || c == '~':
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func TestWaylandFileDrop(t *testing.T) {
	wl := &waylandWindow{sx: 1.5, sy: 1.5}
	w := NewHeadless(800, 600)
	var got []FileDropEvent
	w.OnFileDrop().Add(func(e FileDropEvent) { got = append(got, e) })
	send := func(path string) {
		// SDL may reuse the UTF-8 storage on the next pump.
		buf := append([]byte(path), 0)
		e := sdlEvent{kind: sdlDropFile}
		*(*unsafe.Pointer)(unsafe.Pointer(&e.data[5])) = unsafe.Pointer(&buf[0])
		wl.event(w, &e)
		clear(buf)
		runtime.KeepAlive(buf)
	}
	send("ignored")
	wl.dropEnabled = true
	wl.event(w, &sdlEvent{kind: sdlDropBegin})
	send("scene one.gltf")
	send("港.png")
	wl.event(w, &sdlEvent{kind: sdlDropComplete, data: [27]uint32{math.Float32bits(20), math.Float32bits(40)}})
	w.Poll()
	if len(got) != 1 || got[0].X != 30 || got[0].Y != 60 || !slices.Equal(got[0].Paths, []string{"scene one.gltf", "港.png"}) {
		t.Fatal(got)
	}
}

// TestX11FileDrop acts as an XDND source on a second connection and
// drops files on the target window, mirroring a file manager drag.
func TestX11FileDrop(t *testing.T) {
	requireX11(t)
	target := &Window{width: 200, height: 200}
	target.createWindow("drop-target", 0, 0, nil)
	if target.fatalFromNativeAPI {
		t.Fatal("cannot open test display")
	}
	defer destroyWindow(target.handle)
	ts := target.x11()

	if got := ts.words(ts.id, "XdndAware", xaAtom); len(got) != 0 {
		t.Fatalf("XdndAware set before enabling file drop: %v", got)
	}
	target.SetFileDropEnabled(true)
	if got := ts.words(ts.id, "XdndAware", xaAtom); len(got) != 1 || got[0] != xdndVersion {
		t.Fatalf("XdndAware = %v, want [%d]", got, xdndVersion)
	}
	dropCh := make(chan FileDropEvent, 1)
	target.OnFileDrop().Add(func(evt FileDropEvent) { dropCh <- evt })

	source := &Window{width: 100, height: 100}
	source.createWindow("drop-source", 0, 250, nil)
	if source.fatalFromNativeAPI {
		t.Fatal("cannot open source display")
	}
	defer destroyWindow(source.handle)
	ss := source.x11()

	dir := t.TempDir()
	want := []string{
		filepath.Join(dir, "plain.txt"),
		filepath.Join(dir, "with space-\u4e16\u754c.txt"),
		filepath.Join(dir, "plus+sign.txt"),
	}
	var uriData strings.Builder
	uriData.WriteString("# dropped by the test\r\n")
	for _, p := range want {
		uriData.WriteString("file://" + encodeTestURIPath(p) + "\r\n")
	}
	uriData.WriteString("https://example.invalid/ignored\r\n")
	data := uriData.String()

	enter := ss.atom("XdndEnter")
	position := ss.atom("XdndPosition")
	statusAtom := ss.atom("XdndStatus")
	dropAtom := ss.atom("XdndDrop")
	leave := ss.atom("XdndLeave")
	finishedAtom := ss.atom("XdndFinished")
	selectionAtom := ss.atom("XdndSelection")
	uriListAtom := ss.atom("text/uri-list")
	plainAtom := ss.atom("text/plain")
	actionCopy := ss.atom("XdndActionCopy")

	type reply struct{ flags, action uintptr }
	statusCh := make(chan reply, 4)
	finishedCh := make(chan reply, 4)
	var stopped atomic.Bool
	sourceDone := make(chan struct{})
	go func() {
		defer close(sourceDone)
		var e xEvent
		for !stopped.Load() {
			if dynlib.Call1(xlib["XPending"], ss.d) == 0 {
				time.Sleep(time.Millisecond)
				continue
			}
			dynlib.Call2(xlib["XNextEvent"], ss.d,
				uintptr(unsafe.Pointer(&e)))
			switch uint32(e[0]) {
			case 33: // ClientMessage
				if e[4] != ss.id {
					continue
				}
				switch e[5] {
				case statusAtom:
					statusCh <- reply{e[8], e[11]}
				case finishedAtom:
					finishedCh <- reply{e[8], e[9]}
				}
			case 30: // SelectionRequest
				prop := e[8]
				if e[6] != selectionAtom || e[7] != uriListAtom {
					prop = 0
				} else {
					dynlib.Call8(xlib["XChangeProperty"], ss.d, e[5],
						prop, uriListAtom, 8, 0,
						uintptr(unsafe.Pointer(unsafe.StringData(data))),
						uintptr(len(data)))
				}
				answer := xEvent{0: 31, 3: ss.d, 4: e[5], 5: e[6],
					6: e[7], 7: prop, 8: e[9]}
				dynlib.Call5(xlib["XSendEvent"], ss.d, e[5], 0, 0,
					uintptr(unsafe.Pointer(&answer)))
				ss.flush()
			}
		}
	}()
	defer func() {
		stopped.Store(true)
		<-sourceDone
	}()

	send := func(typ, l0, l1, l2, l3, l4 uintptr) {
		e := xEvent{0: 33, 3: ss.d, 4: ts.id, 5: typ, 6: 32,
			7: l0, 8: l1, 9: l2, 10: l3, 11: l4}
		dynlib.Call5(xlib["XSendEvent"], ss.d, ts.id, 0, 0,
			uintptr(unsafe.Pointer(&e)))
		ss.flush()
	}
	nextStatus := func() reply {
		t.Helper()
		for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
			select {
			case r := <-statusCh:
				return r
			default:
				// The target only answers while its window is polled,
				// like the editor main loop polls it every frame.
				target.poll()
				time.Sleep(time.Millisecond)
			}
		}
		t.Fatal("timed out waiting for XdndStatus")
		return reply{}
	}
	center := packXdndPoint(100, 100)

	dynlib.Call4(xlib["XSetSelectionOwner"], ss.d, selectionAtom, ss.id, 0)
	ss.flush()

	// A drag offering files is accepted with the copy action.
	send(enter, ss.id, xdndVersion<<24, uriListAtom, 0, 0)
	send(position, ss.id, 0, center, 0, actionCopy)
	if st := nextStatus(); st.flags&1 == 0 || st.action != actionCopy {
		t.Fatalf("XdndStatus flags=%d action=%d, want accept copy", st.flags, st.action)
	}

	send(dropAtom, ss.id, 0, 0, 0, 0)
	gotDrop := false
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline) && !gotDrop; {
		target.poll()
		target.fileDrop.processQueuedFileDrops()
		select {
		case evt := <-dropCh:
			gotDrop = true
			if evt.X != 100 || evt.Y != 100 {
				t.Errorf("drop position = (%d, %d), want (100, 100)", evt.X, evt.Y)
			}
			if !slices.Equal(evt.Paths, want) {
				t.Fatalf("drop paths =\n%q\nwant\n%q", evt.Paths, want)
			}
		default:
			time.Sleep(time.Millisecond)
		}
	}
	if !gotDrop {
		t.Fatal("timed out waiting for the file drop event")
	}
	select {
	case f := <-finishedCh:
		if f.flags&1 == 0 || f.action != actionCopy {
			t.Fatalf("XdndFinished flags=%d action=%d, want accepted copy", f.flags, f.action)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for XdndFinished")
	}

	// A drag that only offers text is refused.
	send(enter, ss.id, xdndVersion<<24, plainAtom, 0, 0)
	send(position, ss.id, 0, center, 0, actionCopy)
	if st := nextStatus(); st.flags&1 != 0 || st.action != 0 {
		t.Fatalf("XdndStatus for text flags=%d action=%d, want refuse", st.flags, st.action)
	}
	send(leave, ss.id, 0, 0, 0, 0)

	nextFinished := func() reply {
		t.Helper()
		for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
			target.poll()
			target.fileDrop.processQueuedFileDrops()
			select {
			case f := <-finishedCh:
				return f
			default:
				time.Sleep(time.Millisecond)
			}
		}
		t.Fatal("timed out waiting for XdndFinished")
		return reply{}
	}

	// A source negotiating a newer XDND version is refused on
	// position instead of being left waiting for a status.
	send(enter, ss.id, (xdndVersion+1)<<24, uriListAtom, 0, 0)
	send(position, ss.id, 0, center, 0, actionCopy)
	if st := nextStatus(); st.flags&1 != 0 || st.action != 0 {
		t.Fatalf("XdndStatus for newer version flags=%d action=%d, want refuse", st.flags, st.action)
	}
	send(dropAtom, ss.id, 0, 0, 0, 0)
	if f := nextFinished(); f.flags&1 != 0 || f.action != 0 {
		t.Fatalf("XdndFinished for newer version flags=%d action=%d, want refuse", f.flags, f.action)
	}

	// A drop with no preceding position is refused and queues nothing.
	send(enter, ss.id, xdndVersion<<24, uriListAtom, 0, 0)
	send(dropAtom, ss.id, 0, 0, 0, 0)
	if f := nextFinished(); f.flags&1 != 0 || f.action != 0 {
		t.Fatalf("XdndFinished without position flags=%d action=%d, want refuse", f.flags, f.action)
	}
	select {
	case evt := <-dropCh:
		t.Fatalf("drop without position queued %+v", evt)
	default:
	}

	target.SetFileDropEnabled(false)
	if got := ts.words(ts.id, "XdndAware", xaAtom); len(got) != 0 {
		t.Fatalf("XdndAware still set after disabling: %v", got)
	}
}

// Drive the source one request at a time, so a stalled transfer, a
// disappearing source and interleaved clipboard traffic are deterministic.
func TestX11FileDropTransfers(t *testing.T) {
	requireX11(t)
	open := func(t *testing.T) *Window {
		w := &Window{width: 200, height: 200}
		w.createWindow("xdnd", 0, 0, nil)
		if w.fatalFromNativeAPI {
			t.Fatal("cannot open test display")
		}
		t.Cleanup(func() {
			if w.handle != nil {
				destroyWindow(w.handle)
			}
		})
		return w
	}
	for _, test := range []string{"gone", "goneWithTypeList", "timeout", "clipboard"} {
		t.Run(test, func(t *testing.T) {
			target, source := open(t), open(t)
			target.SetFileDropEnabled(true)
			ts, ss := target.x11(), source.x11()
			d := &ts.drop
			// A round trip on the sender orders requests before the other
			// connection polls, without sleeps or a second event loop.
			syncDisplay := func(s *xWindow) {
				dynlib.Call2(xlib["XGetSelectionOwner"], s.d, d.selection)
			}
			send := func(typ, flags, value, action uintptr) {
				e := xEvent{0: 33, 3: ss.d, 4: ts.id, 5: typ, 6: 32,
					7: ss.id, 8: flags, 9: value, 11: action}
				dynlib.Call5(xlib["XSendEvent"], ss.d, ts.id, 0, 0, uintptr(unsafe.Pointer(&e)))
			}
			dynlib.Call4(xlib["XSetSelectionOwner"], ss.d, d.selection, ss.id, 0)
			flags := uintptr(xdndVersion << 24)
			if test == "goneWithTypeList" {
				flags |= 1
			}
			send(d.enter, flags, d.uriList, 0)
			send(d.position, 0, packXdndPoint(25, 40), d.actionCopy)
			if test == "gone" || test == "goneWithTypeList" {
				destroyWindow(source.handle)
				source.handle = nil
				target.poll()
				syncDisplay(ts) // Surface any asynchronous BadWindow.
				if d.source != 0 {
					t.Fatal("kept a destroyed drag source")
				}
				return
			}
			send(d.dropMsg, 0, 0, 0)
			syncDisplay(ss)
			start := time.Now()
			target.poll()
			if elapsed := time.Since(start); elapsed > time.Second || d.deadline.IsZero() {
				t.Fatalf("poll took %v, expected a pending selection request", elapsed)
			}
			if test == "timeout" {
				d.deadline = time.Now().Add(-time.Second)
				target.poll()
				if d.source != 0 || !d.deadline.IsZero() || len(target.fileDrop.pending) != 0 {
					t.Fatal("timed out drop was not discarded")
				}
				return
			}

			// Start a real outgoing clipboard INCR while the drop is pending.
			target.CopyToClipboard(strings.Repeat("a", xChunk+1))
			syncDisplay(ts)
			c := &ts.clipboard
			dynlib.Call6(xlib["XConvertSelection"], ss.d, c.selection, c.utf8, c.property, ss.id, 0)
			syncDisplay(ss)
			target.poll()
			syncDisplay(ts)
			if len(c.outgoing) != 1 {
				t.Fatal("clipboard did not start an incremental transfer")
			}
			// Start the incoming INCR and acknowledge the clipboard header.
			const payload = "file:///tmp/with%20space.txt\r\n"
			size := uintptr(len(payload))
			dynlib.Call8(xlib["XChangeProperty"], ss.d, ts.id, d.property, c.incr, 32, 0,
				uintptr(unsafe.Pointer(&size)), 1)
			notify := xEvent{0: 31, 3: ss.d, 4: ts.id, 5: d.selection, 6: d.uriList, 7: d.property}
			dynlib.Call5(xlib["XSendEvent"], ss.d, ts.id, 0, 0, uintptr(unsafe.Pointer(&notify)))
			dynlib.Call3(xlib["XDeleteProperty"], ss.d, ss.id, c.property)
			syncDisplay(ss)
			target.poll()
			syncDisplay(ts)
			if got := ss.property(ss.id, c.property, c.utf8, 8); len(got) != xChunk {
				t.Fatalf("clipboard acknowledgement lost, got %d bytes", len(got))
			}
			for _, chunk := range []string{payload[:17], payload[17:], ""} {
				ss.putText(ts.id, d.property, d.uriList, chunk)
				syncDisplay(ss)
				target.poll()
				syncDisplay(ts)
			}
			drops := target.fileDrop.pending
			if len(drops) != 1 || !slices.Equal(drops[0].Paths, []string{"/tmp/with space.txt"}) {
				t.Fatalf("incremental drop = %+v", drops)
			}
		})
	}
}
