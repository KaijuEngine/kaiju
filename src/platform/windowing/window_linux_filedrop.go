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
	property, incr                                    uintptr

	source       uintptr // Source window XID, zero when no drag is active.
	accepts      bool    // Source offered text/uri-list in XdndEnter.
	positioned   bool    // Source sent XdndPosition in this drag session.
	action       uintptr // Action promised in the last XdndStatus.
	rootX, rootY int32   // Last XdndPosition coordinates, relative to root.
}

const (
	xdndVersion = 5
	xaAtom      = 4 // Predefined X atom: XA_ATOM.
)

// reset forgets the current drag session but keeps the interned atoms.
func (d *xDrop) reset() {
	d.source = 0
	d.accepts = false
	d.positioned = false
	d.action = 0
	d.rootX, d.rootY = 0, 0
}

func (w *Window) setFileDropEnabled(enabled bool) {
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
		d.incr = s.atom("INCR")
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

// sendXdnd sends one format-32 XDND ClientMessage to a window.
func (s *xWindow) sendXdnd(to, typ, l0, l1, l2, l3, l4 uintptr) {
	e := xEvent{0: 33, 3: s.d, 4: to, 5: typ, 6: 32, 7: l0, 8: l1, 9: l2, 10: l3, 11: l4}
	dynlib.Call5(xlib["XSendEvent"], s.d, to, 0, 0, uintptr(unsafe.Pointer(&e)))
	s.flush()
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
	s.sendXdnd(d.source, d.status, s.id, flags, 0, 0, d.action)
}

// dropEvent handles XDND ClientMessages. It returns false for every
// other event so the remaining handlers in poll keep working.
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
	if !d.enabled || uint32(e[0]) != 33 || e[6] != 32 {
		return false
	}
	switch e[5] {
	case d.enter:
		source := e[7]
		if source == 0 {
			return true
		}
		d.source = source
		d.accepts = false
		d.action = 0
		d.positioned = false
		d.rootX, d.rootY = 0, 0
		if version := (e[8] >> 24) & 0xff; version > xdndVersion {
			// The source negotiates a newer protocol than we
			// support. Keep it recorded so its Position and Drop
			// messages get a refusal instead of silence.
			return true
		}
		types := make([]uintptr, 0, 3)
		for _, t := range [3]uintptr{e[9], e[10], e[11]} {
			if t != 0 {
				types = append(types, t)
			}
		}
		if e[8]&1 != 0 {
			// More than three types: the full list is kept on the
			// source window.
			types = append(types, s.words(source, "XdndTypeList", xaAtom)...)
		}
		d.accepts = slices.Contains(types, d.uriList)
	case d.position:
		if e[7] == 0 || e[7] != d.source {
			return true
		}
		d.rootX, d.rootY = unpackXdndPoint(e[9])
		d.positioned = true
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
		if e[7] == 0 || e[7] != d.source {
			return true
		}
		s.handleXdndDrop(w, e[9])
	default:
		return false
	}
	return true
}

// handleXdndDrop retrieves the uri-list for an accepted drop, queues
// it like the Windows and macOS backends, and answers XdndFinished.
func (s *xWindow) handleXdndDrop(w *Window, timestamp uintptr) {
	d := &s.drop
	source := d.source
	accepted := false
	var paths []string
	// A drop with no preceding position in this session has no
	// meaningful client coordinates, so refuse it like a source
	// that never offered text/uri-list.
	if d.accepts && d.positioned {
		if data, ok := s.convertDropSelection(timestamp); ok {
			paths = parseTextURIList(data)
			accepted = len(paths) > 0
		}
	}
	if accepted {
		// XdndPosition reports root coordinates; file drops are
		// queued in client-area coordinates.
		wx, wy := w.position()
		w.fileDrop.addFileDropToQueue(FileDropEvent{
			X:     int(d.rootX) - wx,
			Y:     int(d.rootY) - wy,
			Paths: paths,
		})
		s.sendXdnd(source, d.finished, s.id, 1, d.action, 0, 0)
	} else {
		s.sendXdnd(source, d.finished, s.id, 0, 0, 0, 0)
	}
	d.reset()
}

// convertDropSelection asks the source for its text/uri-list and waits
// for the answer, following the same SelectionNotify and INCR pattern
// as the clipboard reader. Other events stay queued for poll.
func (s *xWindow) convertDropSelection(timestamp uintptr) (string, bool) {
	d := &s.drop
	dynlib.Call6(xlib["XConvertSelection"], s.d, d.selection, d.uriList,
		d.property, s.id, timestamp)
	s.flush()
	var out strings.Builder
	var e xEvent
	kind := uintptr(31) // SelectionNotify, then PropertyNotify for INCR.
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
		if dynlib.Call3(xlib["XCheckTypedEvent"], s.d, kind,
			uintptr(unsafe.Pointer(&e))) == 0 {
			time.Sleep(time.Millisecond)
			continue
		}
		if kind == 31 {
			if e[4] != s.id || e[5] != d.selection || e[6] != d.uriList {
				continue
			}
			if timestamp != 0 && e[8] != timestamp {
				continue
			}
			if e[7] != d.property {
				return "", false // Property None: the source refused.
			}
		} else if e[4] != s.id || e[5] != d.property || uint32(e[7]) != 0 {
			continue
		}
		var typ, count, after uintptr
		var format int32
		var data unsafe.Pointer
		ret := dynlib.Call12(xlib["XGetWindowProperty"], s.d, s.id,
			d.property, 0, 1<<24, 1, 0,
			uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&format)),
			uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&after)),
			uintptr(unsafe.Pointer(&data)))
		if ret != 0 {
			return "", false
		}
		if data != nil {
			if format == 8 && count > 0 {
				out.Write(unsafe.Slice((*byte)(data), count))
			}
			dynlib.Call1(xlib["XFree"], uintptr(data))
		}
		if after != 0 {
			return "", false
		}
		if typ == d.incr {
			kind = 28
			continue
		}
		if typ == 0 {
			continue
		}
		if kind == 31 || count == 0 {
			return out.String(), true
		}
	}
	return "", false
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
