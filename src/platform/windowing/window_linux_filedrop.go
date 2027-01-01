//go:build linux && !android && (editor || filedrop)

package windowing

import (
	"os"
	"slices"
	"strings"
	"time"
	"unsafe"

	"kaijuengine.com/platform/dynlib"
)

// xDrop holds the XDND atoms and the state of one drag session on an
// X11 window. XDND version 5 is the last revision of the protocol and
// the version full file managers negotiate when XdndAware advertises it.
type xDrop struct {
	enabled bool
	ready   bool

	enter, position, status, dropMsg, leave, finished uintptr
	selection, aware, uriList                         uintptr
	actionCopy, actionAsk, actionPrivate              uintptr
	property                                          uintptr

	source       uintptr // Source window XID, zero when no drag is active.
	accepts      bool    // Source offered text/uri-list in XdndEnter.
	action       uintptr // Action promised in the last XdndStatus.
	rootX, rootY int32   // Last XdndPosition coordinates, relative to root.

	// A nonzero deadline means a conversion is pending across polls.
	deadline    time.Time
	timestamp   uintptr
	incremental bool
	data        strings.Builder
}

const (
	xdndVersion = 5
	xaAtom      = 4 // Predefined X atom: XA_ATOM.
)

// reset forgets the current drag session but keeps the interned atoms.
func (d *xDrop) reset() {
	d.source = 0
	d.accepts = false
	d.action = 0
	d.rootX, d.rootY = 0, 0
	d.deadline = time.Time{}
	d.timestamp = 0
	d.incremental = false
	d.data.Reset()
}

func (wl *waylandWindow) drop(w *Window, e *sdlEvent) {
	if !wl.dropEnabled {
		return
	}
	switch e.kind {
	case sdlDropBegin:
		wl.paths = wl.paths[:0]
	case sdlDropFile:
		// Copy SDL_DropEvent.data before the next event pump.
		p := *(*unsafe.Pointer)(unsafe.Pointer(&e.data[5]))
		if path := dynlib.String(p); path != "" {
			wl.paths = append(wl.paths, path)
		}
	case sdlDropComplete:
		if len(wl.paths) > 0 {
			x, y := wl.point(e.data[0], e.data[1])
			w.fileDrop.addFileDropToQueue(FileDropEvent{X: int(x), Y: int(y), Paths: wl.paths})
		}
		wl.paths = nil
	}
}

func (w *Window) setFileDropEnabled(enabled bool) {
	if wl := w.wayland(); wl != nil {
		wl.dropEnabled = enabled
		if !enabled {
			wl.paths = nil
		}
		return
	}
	s := w.x11()
	if s == nil || s.d == 0 || s.id == 0 {
		return
	}
	d := &s.drop
	if !d.ready {
		d.enter = s.atom("XdndEnter")
		d.position = s.atom("XdndPosition")
		d.status = s.atom("XdndStatus")
		d.dropMsg = s.atom("XdndDrop")
		d.leave = s.atom("XdndLeave")
		d.finished = s.atom("XdndFinished")
		d.selection = s.atom("XdndSelection")
		d.aware = s.atom("XdndAware")
		d.uriList = s.atom("text/uri-list")
		d.actionCopy = s.atom("XdndActionCopy")
		d.actionAsk = s.atom("XdndActionAsk")
		d.actionPrivate = s.atom("XdndActionPrivate")
		// The property the source writes the uri-list to. It is kept
		// separate from the clipboard property so a drop cannot
		// disturb a clipboard transfer in progress.
		d.property = s.atom("KAIJU_XDND_DROP")
		d.ready = true
	}
	d.enabled = enabled
	if enabled {
		// Sources only start a drag towards windows carrying
		// XdndAware, with the highest protocol version supported.
		version := uintptr(xdndVersion)
		dynlib.Call8(xlib["XChangeProperty"], s.d, s.id, d.aware, xaAtom,
			32, 0, uintptr(unsafe.Pointer(&version)), 1)
	} else {
		d.reset()
		dynlib.Call3(xlib["XDeleteProperty"], s.d, s.id, d.aware)
	}
	s.flush()
}

// Guard requests to another client's window just as readScale guards
// the XSettings owner. The selection owner must still be the drag source.
// Keep the server grab only across the lookup and the associated request:
// a separate check would race destruction and Xlib exits on BadWindow.
func (s *xWindow) withDropSource(request func()) bool {
	d := &s.drop
	dynlib.Call1(xlib["XGrabServer"], s.d)
	defer func() {
		dynlib.Call1(xlib["XUngrabServer"], s.d)
		s.flush()
	}()
	if d.source == 0 || dynlib.Call2(xlib["XGetSelectionOwner"], s.d, d.selection) != d.source {
		return false
	}
	request()
	return true
}

func (s *xWindow) sendXdnd(typ, flags, action uintptr) bool {
	e := xEvent{0: 33, 3: s.d, 4: s.drop.source, 5: typ, 6: 32, 7: s.id, 8: flags}
	if typ == s.drop.status {
		e[11] = action
	} else {
		e[9] = action
	}
	return s.withDropSource(func() {
		dynlib.Call5(xlib["XSendEvent"], s.d, s.drop.source, 0, 0, uintptr(unsafe.Pointer(&e)))
	})
}

// sendXdndStatus tells the source whether the drop will be accepted
// and which action will be performed. An empty suppression rectangle
// asks the source to keep reporting the mouse position as it moves.
func (s *xWindow) sendXdndStatus() {
	d := &s.drop
	flags := uintptr(0)
	if d.accepts {
		flags = 1
	}
	if !s.sendXdnd(d.status, flags, d.action) {
		d.reset()
	}
}

// Leave unrelated events for the other handlers in poll.
func (w *Window) dropEvent(e *xEvent) bool {
	s := w.x11()
	if s == nil {
		return false
	}
	d := &s.drop
	if uint32(e[0]) == 17 { // DestroyNotify: a destroyed source ends the drag.
		if d.enabled && d.source != 0 && e[5] == d.source {
			d.reset()
		}
		return false
	}
	if !d.enabled {
		return false
	}
	if uint32(e[0]) != 33 {
		return s.dropSelectionEvent(w, e)
	}
	if e[4] != s.id || uint32(e[6]) != 32 {
		return false
	}
	switch e[5] {
	case d.enter:
		source := e[7]
		if source == 0 {
			return true
		}
		if version := (e[8] >> 24) & 0xff; version > xdndVersion {
			// The source negotiates a newer protocol than we
			// support. Keep it recorded so its Position and Drop
			// messages get a refusal instead of silence.
			d.reset()
			d.source = source
			return true
		}
		d.reset()
		d.source = source
		types := e[9:12]
		if e[8]&1 != 0 {
			// More than three types: the full list is kept on the
			// source window.
			if !s.withDropSource(func() {
				types = s.words(source, "XdndTypeList", xaAtom)
			}) {
				d.reset()
				return true
			}
		}
		d.accepts = slices.Contains(types, d.uriList)
	case d.position:
		if e[7] == 0 || e[7] != d.source || !d.deadline.IsZero() {
			return true
		}
		d.rootX, d.rootY = unpackXdndPoint(e[9])
		d.action = 0
		if d.accepts {
			// Importing a dropped file copies it into the project,
			// so move and link requests are answered with copy.
			// Ask and private requests stay private.
			if e[11] == d.actionAsk || e[11] == d.actionPrivate {
				d.action = d.actionPrivate
			} else {
				d.action = d.actionCopy
			}
		}
		s.sendXdndStatus()
	case d.leave:
		if e[7] == d.source {
			d.reset()
		}
	case d.dropMsg:
		if e[7] == 0 || e[7] != d.source || !d.deadline.IsZero() {
			return true
		}
		// Only an accepting XdndPosition sets action, so a drop
		// with no preceding position in this session is refused.
		if !d.accepts || d.action == 0 {
			s.finishDrop(w, nil)
			return true
		}
		// Xlib can sign-extend ClientMessage longs, but Time is unsigned.
		d.timestamp = uintptr(uint32(e[9]))
		d.deadline = time.Now().Add(2 * time.Second)
		if !s.withDropSource(func() {
			dynlib.Call6(xlib["XConvertSelection"], s.d, d.selection, d.uriList,
				d.property, s.id, d.timestamp)
		}) {
			d.reset()
		}
	default:
		return false
	}
	return true
}

// Only consume notifications for this request. Clipboard transfers and
// display settings share the same X event queue, including during INCR.
func (s *xWindow) dropSelectionEvent(w *Window, e *xEvent) bool {
	d := &s.drop
	if d.deadline.IsZero() || e[4] != s.id {
		return false
	}
	switch uint32(e[0]) {
	case 31: // SelectionNotify
		if d.incremental || e[5] != d.selection || e[6] != d.uriList || e[8] != d.timestamp {
			return false
		}
		if e[7] != d.property {
			s.finishDrop(w, nil)
			return true
		}
	case 28: // PropertyNotify, PropertyNewValue
		if !d.incremental || e[5] != d.property || uint32(e[7]) != 0 {
			return false
		}
	default:
		return false
	}

	typ, count, ok := s.readSelectionProperty(d.property, &d.data)
	switch {
	case !ok:
		s.finishDrop(w, nil)
	case typ == s.clipboard.incr && !d.incremental:
		d.incremental = true
	case typ == 0 && d.incremental:
		// A synchronous clipboard read can pick up SelectionNotify
		// before the initial PropertyNotify for the INCR header.
		return true
	case typ != d.uriList:
		s.finishDrop(w, nil)
	case !d.incremental || count == 0:
		s.finishDrop(w, parseTextURIList(d.data.String()))
	}
	return true
}

func (s *xWindow) finishDrop(w *Window, paths []string) {
	d := &s.drop
	if len(paths) > 0 {
		wx, wy := w.position()
		w.fileDrop.addFileDropToQueue(FileDropEvent{
			X:     int(d.rootX) - wx,
			Y:     int(d.rootY) - wy,
			Paths: paths,
		})
		s.sendXdnd(d.finished, 1, d.action)
	} else {
		s.sendXdnd(d.finished, 0, 0)
	}
	d.reset()
}

func (w *Window) expireDrop() {
	s := w.x11()
	d := &s.drop
	if !d.deadline.IsZero() && time.Now().After(d.deadline) {
		s.finishDrop(w, nil)
	}
}

// XdndPosition packs root coordinates into one long as (x << 16) | y,
// with each coordinate held in a signed 16-bit field.
func packXdndPoint(x, y int32) uintptr {
	return uintptr(uint16(x))<<16 | uintptr(uint16(y))
}

func unpackXdndPoint(v uintptr) (int32, int32) {
	return int32(int16(v >> 16)), int32(int16(v))
}

// parseTextURIList decodes text/uri-list data into local file paths.
// Blank lines and comments are skipped, only file URIs naming this
// machine are kept, and percent escapes are decoded. A plus sign is
// a literal plus, not a space, in a URI path. Paths containing a NUL
// byte after decoding are rejected, since no OS API can open them.
func parseTextURIList(data string) []string {
	var paths []string
	for line := range strings.Lines(data) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if path, ok := uriListPath(line); ok {
			paths = append(paths, path)
		}
	}
	return paths
}

func uriListPath(line string) (string, bool) {
	if strings.HasPrefix(line, "/") {
		// A few sources send bare paths instead of URIs.
		path := percentDecodePath(line)
		if strings.ContainsRune(path, '\x00') {
			return "", false
		}
		return path, true
	}
	if len(line) < len("file:") || !strings.EqualFold(line[:len("file:")], "file:") {
		return "", false
	}
	rest := line[len("file:"):]
	path := rest
	if strings.HasPrefix(rest, "//") {
		host, tail, hasSlash := strings.Cut(rest[2:], "/")
		if !hasSlash {
			return "", false
		}
		if host != "" && !strings.EqualFold(host, "localhost") {
			local, err := os.Hostname()
			if err != nil || !strings.EqualFold(host, local) {
				return "", false
			}
		}
		path = "/" + tail
	}
	if path == "" || path[0] != '/' {
		return "", false
	}
	path = percentDecodePath(path)
	if strings.ContainsRune(path, '\x00') {
		return "", false
	}
	return path, true
}

func percentDecodePath(s string) string {
	if !strings.Contains(s, "%") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			if hi, ok1 := hexDigit(s[i+1]); ok1 {
				if lo, ok2 := hexDigit(s[i+2]); ok2 {
					b.WriteByte(hi<<4 | lo)
					i += 2
					continue
				}
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func hexDigit(c byte) (byte, bool) {
	switch {
	case '0' <= c && c <= '9':
		return c - '0', true
	case 'a' <= c && c <= 'f':
		return c - 'a' + 10, true
	case 'A' <= c && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}
