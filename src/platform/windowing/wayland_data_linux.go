//go:build !android

package windowing

import (
	"io"
	"os"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
	"kaijuengine.com/platform/dynlib"
)

type wlOffer struct {
	mime  string
	files bool
}

type wlClipboard struct {
	device, source, selection, drag uintptr
	offers                          map[uintptr]*wlOffer
	dropEnabled                     bool
	dropX, dropY                    int32
	inputSerial                     uintptr
	mu                              sync.Mutex
	text                            string
	pending, owned                  bool
}

// Worker callbacks can request a copy. Only the event pump creates sources,
// using a serial from an actual key, touch or button event.
func (wl *waylandWindow) copyText(text string) {
	wl.mu.Lock()
	defer wl.mu.Unlock()
	wl.text, wl.pending = text, true
}
func (wl *waylandWindow) serial(s uintptr) { wl.inputSerial = s }

func (wl *waylandWindow) flushClipboard() {
	wl.mu.Lock()
	defer wl.mu.Unlock()
	if !wl.pending || wl.inputSerial == 0 || wl.device == 0 {
		return
	}
	wl.release(wl.source, 1)
	wl.source = wl.makeProxy(wl.globals["wl_data_device_manager"], 0, "wl_data_source")
	if wl.source == 0 {
		return
	}
	for _, mime := range []string{"text/plain;charset=utf-8", "text/plain", "UTF8_STRING"} {
		wlString(wl.source, 0, mime)
	}
	wlSend(wl.device, 1, wl.source, wl.inputSerial)
	wl.owned, wl.pending = true, false
}

func (wl *waylandWindow) readText() string {
	wl.mu.Lock()
	defer wl.mu.Unlock()
	if wl.pending || wl.owned {
		return wl.text
	}
	if o := wl.offers[wl.selection]; o != nil && o.mime != "" {
		return wl.receive(wl.selection, o.mime)
	}
	return ""
}

func (wl *waylandWindow) receive(offer uintptr, mime string) string {
	r, w, err := os.Pipe()
	if err != nil {
		return ""
	}
	defer r.Close()
	buf := append([]byte(mime), 0)
	wlSend(offer, 1, uintptr(unsafe.Pointer(&buf[0])), w.Fd())
	w.Close()
	dynlib.Call1(waylandAPI["wl_display_flush"], wl.display)
	// Bound an unresponsive source and never accept a partial payload.
	if r.SetReadDeadline(time.Now().Add(time.Second)) != nil {
		return ""
	}
	const maxSize = 16 << 20
	data, err := io.ReadAll(io.LimitReader(r, maxSize+1))
	if err != nil || len(data) > maxSize {
		return ""
	}
	return string(data)
}

func sendWaylandText(fd int, text string) {
	if unix.SetNonblock(fd, true) != nil {
		unix.Close(fd)
		return
	}
	file := os.NewFile(uintptr(fd), "Wayland selection")
	defer file.Close()
	if file.SetWriteDeadline(time.Now().Add(2*time.Second)) == nil {
		file.WriteString(text)
	}
}

func (wl *waylandWindow) discardOffer(p uintptr) {
	if p == 0 {
		return
	}
	delete(wl.offers, p)
	wl.release(p, 2)
}

func (wl *waylandWindow) dataEvent(w *Window, e wlEvent) {
	a := e.args
	switch e.name {
	case "data_offer":
		if wl.offers == nil {
			wl.offers = make(map[uintptr]*wlOffer)
		}
		wl.offers[a[0]] = &wlOffer{}
	case "offer":
		o := wl.offers[e.target]
		switch e.text {
		case "text/plain;charset=utf-8":
			o.mime = e.text
		case "text/plain", "UTF8_STRING":
			if o.mime == "" {
				o.mime = e.text
			}
		case "text/uri-list":
			o.files = true
		}
	case "selection":
		wl.mu.Lock()
		if wl.selection != a[0] {
			wl.discardOffer(wl.selection)
			wl.selection = a[0]
		}
		wl.mu.Unlock()
	case "send":
		wl.mu.Lock()
		data := wl.text
		wl.mu.Unlock()
		go sendWaylandText(int(a[1]), data)
	case "cancelled":
		wl.mu.Lock()
		wl.owned = false
		wl.release(wl.source, 1)
		wl.source = 0
		wl.mu.Unlock()
	case "enter":
		wl.drag = a[4]
		wl.dropX, wl.dropY = wl.point(a[2], a[3])
		if o := wl.offers[wl.drag]; wl.dropEnabled && o != nil && o.files {
			if wlVersion(wl.drag) >= 3 {
				wlSend(wl.drag, 4, 1, 1)
			}
			mime := []byte("text/uri-list\x00")
			wlSend(wl.drag, 0, a[0], uintptr(unsafe.Pointer(&mime[0])))
		} else {
			wlSend(wl.drag, 0, a[0], 0)
		}
	case "motion":
		wl.dropX, wl.dropY = wl.point(a[1], a[2])
	case "drop":
		if o := wl.offers[wl.drag]; wl.dropEnabled && o != nil && o.files {
			wl.drop(w, wl.receive(wl.drag, "text/uri-list"))
			if wlVersion(wl.drag) >= 3 {
				wlSend(wl.drag, 3)
			}
		}
		fallthrough
	case "leave":
		wl.discardOffer(wl.drag)
		wl.drag = 0
	}
}
