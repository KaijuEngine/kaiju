//go:build !android

package windowing

import (
	"errors"
	"fmt"
	"image"
	"image/draw"
	"log/slog"
	"math"
	"strings"
	"sync"
	"unsafe"

	"kaijuengine.com/engine/display"
	"kaijuengine.com/platform/dynlib"
	"kaijuengine.com/platform/hid"
)

// SDL3 owns the Wayland protocol objects and event queue. Kaiju uses its
// own Vulkan loader and keeps the window alive until after GPU teardown.
// X11 and offscreen rendering never need to load this library.
var sdl = map[string]uintptr{}
var loadWayland = sync.OnceValue(func() error {
	lib, err := dynlib.Open("libSDL3.so.0")
	if err != nil {
		return err
	}
	const names = `SDL_InitSubSystem SDL_QuitSubSystem SDL_GetVersion SDL_GetError SDL_SetHintWithPriority
        SDL_CreateWindow SDL_DestroyWindow SDL_ShowWindow SDL_RaiseWindow
        SDL_GetWindowProperties SDL_GetPointerProperty SDL_GetWindowID SDL_SetWindowTitle
        SDL_GetWindowSize SDL_GetWindowSizeInPixels SDL_SetWindowSize SDL_SetWindowMinimumSize
        SDL_SetWindowMaximumSize SDL_SetWindowAspectRatio SDL_SetWindowFullscreen SDL_SetWindowBordered
        SDL_GetDisplays SDL_GetDisplayForWindow SDL_GetDesktopDisplayMode SDL_GetDisplayUsableBounds
        SDL_PollEvent SDL_GetModState SDL_GetMouseFocus SDL_SetWindowMouseGrab SDL_SetWindowRelativeMouseMode
        SDL_WarpMouseInWindow SDL_CreateSystemCursor SDL_SetCursor SDL_DestroyCursor
        SDL_HideCursor SDL_ShowCursor SDL_SetClipboardText SDL_GetClipboardText
        SDL_SetWindowIcon SDL_CreateSurfaceFrom SDL_DestroySurface SDL_malloc SDL_free`
	for _, name := range strings.Fields(names) {
		sym, err := lib.Lookup(name)
		if err != nil {
			lib.Close()
			return err
		}
		sdl[name] = sym
	}
	return nil
})

type waylandWindow struct {
	id, display, surface uintptr
	number               uint32
	sx, sy               float32
	monitors             []xMonitor
	grabbed              bool
	dropEnabled          bool
	paths                []string
	// UI workers only request cursor changes. The video thread applies them.
	cursorMu                sync.Mutex
	requestedCursor, cursor string
	requestedHidden, hidden bool
	cursors                 map[string]uintptr
	eventBuffer             sdlEvent
}

func videoError(op string) error {
	return fmt.Errorf("%s: %s", op, dynlib.String(nativePointer(dynlib.Call0(sdl["SDL_GetError"]))))
}

const sdlVideo = 0x20

func (w *Window) createWayland(name string) error {
	if err := loadWayland(); err != nil {
		return err
	}
	// Leave signals and cancellable last-window close requests with Kaiju.
	// Never let SDL silently pick its X11 driver for an explicit Wayland run.
	hint := func(key, value string) {
		k, v := append([]byte(key), 0), append([]byte(value), 0)
		dynlib.Call3(sdl["SDL_SetHintWithPriority"], uintptr(unsafe.Pointer(&k[0])), uintptr(unsafe.Pointer(&v[0])), 2)
	}
	hint("SDL_VIDEO_DRIVER", "wayland")
	hint("SDL_NO_SIGNAL_HANDLERS", "1")
	hint("SDL_QUIT_ON_LAST_WINDOW_CLOSE", "0")
	// Direct touch already drives Kaiju's cursor.
	hint("SDL_TOUCH_MOUSE_EVENTS", "0")
	if uint8(dynlib.Call1(sdl["SDL_InitSubSystem"], sdlVideo)) == 0 {
		return videoError("SDL_InitSubSystem")
	}
	const hidden, resizable, highDensity, vulkan = 0x8, 0x20, 0x2000, 0x10000000
	title := append([]byte(name), 0)
	id := dynlib.Call4(sdl["SDL_CreateWindow"], uintptr(unsafe.Pointer(&title[0])),
		uintptr(w.width), uintptr(w.height), hidden|resizable|highDensity|vulkan)
	if id == 0 {
		err := videoError("SDL_CreateWindow")
		dynlib.Call1(sdl["SDL_QuitSubSystem"], sdlVideo)
		return err
	}
	props := uint32(dynlib.Call1(sdl["SDL_GetWindowProperties"], id))
	get := func(key string) uintptr {
		buf := append([]byte(key), 0)
		return dynlib.Call3(sdl["SDL_GetPointerProperty"], dynlib.Uint32(props), uintptr(unsafe.Pointer(&buf[0])), 0)
	}
	wl := &waylandWindow{
		id: id, number: uint32(dynlib.Call1(sdl["SDL_GetWindowID"], id)),
		display: get("SDL.window.wayland.display"), surface: get("SDL.window.wayland.surface"),
		sx: 1, sy: 1, requestedCursor: "arrow", cursors: make(map[string]uintptr),
	}
	if wl.display == 0 || wl.surface == 0 || wl.number == 0 {
		wl.destroy()
		return errors.New("SDL did not supply a Wayland display and surface")
	}
	w.handle = unsafe.Pointer(&linuxWindow{wl: wl})
	w.x, w.y, w.left, w.top, w.right, w.bottom = 0, 0, 0, 0, w.width, w.height
	w.game.limits = wl.limits
	if dynlib.Call0(sdl["SDL_GetVersion"]) >= 3_004_000 {
		w.Touchpad.SetCapabilities(hid.GestureCapabilities{Available: hid.GesturePinch})
	}
	if w.hidden {
		wl.refreshSize(w, true)
	}
	slog.Debug("Wayland window created", "driver", "SDL3")
	return nil
}

func (wl *waylandWindow) show(w *Window) {
	if uint8(dynlib.Call1(sdl["SDL_ShowWindow"], wl.id)) == 0 {
		slog.Error("Wayland window presentation failed", "error", videoError("SDL_ShowWindow"))
		w.fatalFromNativeAPI = true
		w.Destroy()
		return
	}
	width, height := w.width, w.height
	wl.refreshSize(w, true)
	_, work := wl.limits()
	if w.game.configured {
		size := w.game.Config.Launch(work, w.game.Code, display.Size{Width: width, Height: height})
		width, height = size.Width, size.Height
	} else if w.automaticScaling {
		width = min(work.Width, int(math.Round(float64(width)*float64(w.UIScale()))))
		height = min(work.Height, int(math.Round(float64(height)*float64(w.UIScale()))))
	}
	if w.game.Config.Restricted || w.game.Config.Locked {
		w.game.constrain = func(width, height int) {
			wl.constrain(w, width, height)
		}
	}
	wl.constrain(w, width, height)
	if width != w.width || height != w.height {
		wl.requestSize(width, height)
	}
	w.logScale("Wayland", image.Pt(w.width, w.height))
}

func (wl *waylandWindow) destroy() {
	for _, c := range wl.cursors {
		if c != 0 {
			dynlib.Call1(sdl["SDL_DestroyCursor"], c)
		}
	}
	dynlib.Call1(sdl["SDL_DestroyWindow"], wl.id)
	wl.id = 0
	dynlib.Call1(sdl["SDL_QuitSubSystem"], sdlVideo)
}

func (wl *waylandWindow) toggleKeys() map[hid.KeyboardKey]bool {
	mask := dynlib.Call0(sdl["SDL_GetModState"])
	return map[hid.KeyboardKey]bool{
		hid.KeyboardKeyCapsLock:   mask&0x2000 != 0,
		hid.KeyboardKeyNumLock:    mask&0x1000 != 0,
		hid.KeyboardKeyScrollLock: mask&0x8000 != 0,
	}
}

func (wl *waylandWindow) setTitle(text string) {
	buf := append([]byte(text), 0)
	dynlib.Call2(sdl["SDL_SetWindowTitle"], wl.id, uintptr(unsafe.Pointer(&buf[0])))
}

// SDL_CreateSurfaceFrom retains the pixel buffer until the surface is freed.
func (wl *waylandWindow) setIcon(img image.Image) {
	if img == nil || img.Bounds().Empty() {
		return
	}
	b := img.Bounds()
	const rgba32 = 0x16762004 // SDL_PIXELFORMAT_ABGR8888 on little endian
	stride := b.Dx() * 4
	size := stride * b.Dy()
	p := dynlib.Call1(sdl["SDL_malloc"], uintptr(size))
	if p == 0 {
		return
	}
	defer dynlib.Call1(sdl["SDL_free"], p)
	pixels := &image.NRGBA{Pix: unsafe.Slice((*byte)(nativePointer(p)), size), Stride: stride, Rect: b}
	draw.Draw(pixels, b, img, b.Min, draw.Src)
	surface := dynlib.Call5(sdl["SDL_CreateSurfaceFrom"], uintptr(b.Dx()), uintptr(b.Dy()), rgba32, p, uintptr(stride))
	if surface != 0 {
		defer dynlib.Call1(sdl["SDL_DestroySurface"], surface)
		dynlib.Call2(sdl["SDL_SetWindowIcon"], wl.id, surface)
	}
}
