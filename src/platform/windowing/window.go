/******************************************************************************/
/* window.go                                                                  */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package windowing

import (
	"errors"
	"image"
	"log/slog"
	"math"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"kaijuengine.com/debug"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/display"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/klib"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/filesystem"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering"
)

var (
	activeWindows []*Window
	windowLookup  sync.Map
	nextLookupId  atomic.Uint64
)

type Window struct {
	game displayState
	// OnCloseRequest lets the application defer a normal user exit. It is
	// responsible for closing the host if it accepts the request.
	OnCloseRequest        func()
	cssCursors            map[string]uintptr
	lookupId              uint64
	nativeSurfaceRevision uint64
	handle                unsafe.Pointer
	instance              unsafe.Pointer
	Navigation            Navigation
	Touchpad              hid.Touchpad
	Mouse                 hid.Mouse
	Keyboard              hid.Keyboard
	Touch                 hid.Touch
	Stylus                hid.Stylus
	Gamepad               hid.Gamepad
	Cursor                hid.Cursor
	GpuHost               rendering.GPUApplication
	GpuInstance           *rendering.GPUApplicationInstance
	// OnSaveState runs synchronously before Android acknowledges a save-state request.
	OnSaveState              events.Event
	mobileMotion             mobileMotion
	touchDrag                atomic.Bool
	OnResize                 events.Event
	OnDisplayScaleChanged    events.Event
	OnMove                   events.Event
	OnActivate               events.Event
	OnDeactivate             events.Event
	fileDrop                 fileDropModule
	title                    string
	x, y                     int
	width, height            int
	left, top, right, bottom int // Full window including title and borders
	resetDragDataInFrames    int
	cursorChangeCount        int
	cursorLocked             bool // Native fixed-position capture is active.
	lockRequested            bool // Survives focus loss and modal dialogs.
	cursorDrag               *CursorDrag
	lockX, lockY             int
	rawMouseEnabled          bool
	isFocused                bool
	waitForMouseEntry        bool // X11 would warp an outside pointer on grab.
	scriptedInput            bool
	dialogOpen               bool
	cachedScreenSizeWidthMM  int
	cacheScreenSizeHeightMM  int
	dpmmCache                atomic.Uint64 // cached DotsPerMillimeter (float bits); 0 = recompute
	windowSync               chan struct{}
	titleBarMode             TitleBarMode
	syncRequest              bool
	isClosed                 bool
	isDestroyed              bool
	isCrashed                bool
	fatalFromNativeAPI       bool
	resizedFromNativeAPI     bool
	isFullScreen             bool
	displayScale             float32
	uiScaleOverride          float32
	automaticScaling         bool
	hidden                   bool
	surfaceLocal             bool // Wayland surfaces have no global origin.
	lastResize               atomic.Pointer[time.Time]
}

type FileSearch struct {
	Title     string
	Extension string
}

// MonitorResolution is the current pixel resolution of an active monitor.
type MonitorResolution struct {
	Width  int
	Height int
}

type TitleBarMode uint8

const (
	TitleBarModeSystem TitleBarMode = iota
	TitleBarModeLight
	TitleBarModeDark
)

func (m TitleBarMode) String() string {
	switch m {
	case TitleBarModeSystem:
		return "system"
	case TitleBarModeLight:
		return "light"
	case TitleBarModeDark:
		return "dark"
	default:
		return "unknown"
	}
}

func New(windowName string, width, height, x, y int, adb assets.Database, platformState any) (*Window, error) {
	return NewWithOptions(windowName, width, height, x, y, adb, platformState, Options{})
}

type Options struct {
	Display          *GameDisplay
	Hidden           bool
	AutomaticScaling bool
}

func NewWithOptions(windowName string, width, height, x, y int, adb assets.Database, platformState any, options Options) (*Window, error) {
	defer tracing.NewRegion("windowing.New").End()
	debug.Assert(width > 0, "window width must be greater than zero")
	debug.Assert(height > 0, "window height must be greater than zero")
	debug.Assert(adb != nil, "asset database cannot be nil")
	w := &Window{
		Keyboard:   hid.NewKeyboard(),
		Mouse:      hid.NewMouse(),
		Touch:      hid.NewTouch(),
		Stylus:     hid.NewStylus(),
		Gamepad:    hid.NewGamepad(),
		width:      width,
		height:     height,
		x:          x,
		y:          y,
		left:       x,
		top:        y,
		right:      x + width,
		bottom:     y + height,
		title:      windowName,
		windowSync: make(chan struct{}),

		automaticScaling: options.AutomaticScaling && (runtime.GOOS == "android" || runtime.GOOS == "linux" || runtime.GOOS == "windows"),
		hidden:           options.Hidden,
		rawMouseEnabled:  true,
	}
	if options.Display != nil && !options.Hidden {
		w.game.GameDisplay = *options.Display
		w.game.configured = true
	}
	activeWindows = slices.Insert(activeWindows, 0, w)
	w.Cursor = hid.NewCursor(&w.Mouse, &w.Touch, &w.Stylus)
	w.createWindow(windowName+"\x00\x00", x, y, platformState)
	if w.fatalFromNativeAPI {
		return nil, errors.New("failed to create the window " + windowName)
	}
	for key, pressed := range w.checkToggleKeyState() {
		if pressed {
			w.Keyboard.SetToggleKeyState(key, hid.KeyStateToggled)
		}
	}
	w.SetTitleBarMode(TitleBarModeSystem)
	createWindowContext(w.handle)
	if w.fatalFromNativeAPI {
		return nil, errors.New("failed to create the window context for " + windowName)
	}
	if !options.Hidden {
		w.showWindow()
	}
	if w.fatalFromNativeAPI {
		return nil, errors.New("failed to present the window " + windowName)
	}
	if err := adb.PostWindowCreate(w); err != nil {
		w.Destroy()
		return nil, err
	}
	if runtime.GOOS == "android" && options.Display == nil {
		if err := w.loadAndroidRenderScale(adb); err != nil {
			w.Destroy()
			return nil, err
		}
	}
	w.x, w.y = w.position()
	return w, nil
}

func (w *Window) InitializeGPU(adb assets.Database) error {
	defer tracing.NewRegion("Window.InitializeGPU").End()
	if w.GpuInstance != nil && w.GpuInstance.IsValid() {
		return nil
	}
	inst, err := w.GpuHost.CreateInstance(w, adb)
	if err != nil {
		return err
	}
	w.GpuInstance = inst
	return nil
}

func FindWindowAtPoint(x, y int) (*Window, bool) {
	defer tracing.NewRegion("windowing.FindWindowAtPoint").End()
	for i := range activeWindows {
		w := activeWindows[i]
		if w.hidden || w.surfaceLocal {
			continue
		}
		if x >= w.left && x <= w.right && y >= w.top && y <= w.bottom {
			return w, true
		}
	}
	return nil, false
}

func (w *Window) IsMinimized() bool {
	// TODO:  Is this accurate for X11?
	return w.width == 0 || w.height == 0
}

func (w *Window) ToScreenPosition(x, y int) (int, int) {
	leftBorder := (w.right - w.left - w.width) / 2
	topBorder := (w.bottom - w.top - w.height) - leftBorder // Borders are same?
	return x + (w.x + leftBorder), y + (w.y + topBorder)
}

func (w *Window) ToLocalPosition(x, y int) (int, int) {
	leftBorder := (w.right - w.left - w.width) / 2
	topBorder := (w.bottom - w.top - w.height) - leftBorder // Borders are same?
	return x - (w.x + leftBorder), y - (w.y + topBorder)
}

func (w *Window) PlatformWindow() unsafe.Pointer   { return w.cHandle() }
func (w *Window) PlatformInstance() unsafe.Pointer { return w.cInstance() }

func (w *Window) RequestClose() {
	if w.OnCloseRequest != nil {
		w.OnCloseRequest()
		return
	}
	w.isClosed = true
}

func (w *Window) IsClosed() bool  { return w.isClosed }
func (w *Window) IsCrashed() bool { return w.isCrashed }
func (w *Window) X() int          { return w.x }
func (w *Window) Y() int          { return w.y }
func (w *Window) XY() (int, int)  { return w.x, w.y }
func (w *Window) Width() int      { return w.width }
func (w *Window) Height() int     { return w.height }

func (w *Window) Viewport() matrix.Vec4 {
	return matrix.NewVec4(0, 0, w.width, w.height)
}

// EnableScriptedInput reserves input for a dedicated automation process.
// Native window events (including close and focus) still reach the game.
// Call once on the host thread before running the first simulation frame.
func (w *Window) EnableScriptedInput() {
	w.resetInput()
	w.scriptedInput = true
}

func (w *Window) Poll() {
	defer tracing.NewRegion("Window.Poll").End()
	if w.syncRequest {
		w.windowSync <- struct{}{}
		<-w.windowSync
		w.syncRequest = false
	}
	if w.hasNative() {
		w.poll()
	}
	w.fileDrop.processQueuedFileDrops()
	if w.resizedFromNativeAPI {
		slog.Debug("window resize has been requested")
		w.resizedFromNativeAPI = false
		w.OnResize.Execute()
	}
	w.isCrashed = w.isCrashed || w.fatalFromNativeAPI
	if runtime.GOOS == "windows" || runtime.GOOS == "linux" || runtime.GOOS == "darwin" {
		w.mobileMotion.flush(w)
	}
	w.Cursor.Poll()
	if w.touchDrag.Load() && w.Touch.Moved() && HasDragData() {
		DragData().DragUpdate()
	}
}

func (w *Window) EndUpdate() {
	defer tracing.NewRegion("Window.EndUpdate").End()
	// A modal or a workspace change may have skipped the drag owner's update.
	if d := w.cursorDrag; d != nil && !w.Mouse.Down(d.button) {
		d.End()
	}
	w.Keyboard.EndUpdate()
	w.Mouse.EndUpdate()
	w.Touchpad.EndUpdate()
	if w.Touch.Released() || w.Touch.Cancelled() {
		// Finish the drag before retiring the contact. Drop callbacks need
		// its last position and must distinguish cancellation from release.
		if w.touchDrag.Load() && HasDragData() {
			SetDragData(nil)
		}
		w.touchDrag.Store(false)
		w.Cursor.EndTouchPress()
		w.Navigation.direct.wait = true
	}
	w.Touch.EndUpdate()
	if len(w.Touch.Pointers) == 0 {
		w.Cursor.ResetTouch()
		w.Navigation.direct = directNavigation{}
	}
	w.Stylus.EndUpdate()
	w.Gamepad.EndUpdate()
	if w.resetDragDataInFrames > 0 {
		// We wait a number of frames to allow for cross-window communication
		w.resetDragDataInFrames--
		if w.resetDragDataInFrames == 0 {
			SetDragData(nil)
		}
	}
}

func (w *Window) SwapBuffers() {
	defer tracing.NewRegion("Window.SwapBuffers").End()
	inst := w.GpuInstance
	if inst == nil || !inst.IsValid() {
		return
	}
	if inst.PrimaryDevice().SwapFrame(w, inst, int32(w.Width()), int32(w.Height())) {
		swapBuffers(w.handle)
	}
}

func (w *Window) SwapBuffersWithContainer(container rendering.RenderingContainer, width, height int32) bool {
	defer tracing.NewRegion("Window.SwapBuffersWithContainer").End()
	inst := w.GpuInstance
	if inst == nil || !inst.IsValid() {
		return false
	}
	if inst.PrimaryDevice().SwapFrame(container, inst, width, height) {
		swapBuffers(w.handle)
		return true
	}
	return false
}

// DotsPerMillimeter returns the window's DPI scaled to dots/mm. The underlying
// platform query may require a round trip to the AppKit main thread
// and was being invoked for every CSS length resolution during layout, which
// dominated CPU. The value only changes on resize / display change, so it is
// cached here and invalidated by the resize/move handlers. Cache is lock-free
func (w *Window) DotsPerMillimeter() float64 {
	if !w.hasNative() {
		return headlessDotsPerMillimeter
	}
	if bits := w.dpmmCache.Load(); bits != 0 {
		return math.Float64frombits(bits)
	}
	v := w.dotsPerMillimeter()
	if v > 0 {
		w.dpmmCache.Store(math.Float64bits(v))
	}
	return v
}

func (w *Window) MonitorCount() int {
	if !w.hasNative() {
		return 1
	}
	count := w.monitorCount()
	if count < 1 {
		return 1
	}
	return count
}

// MonitorResolutions returns the current pixel resolution of each active
// monitor. The number of connected, active monitors is len(result).
func (w *Window) MonitorResolutions() []MonitorResolution {
	if w == nil {
		return nil
	}
	if !w.hasNative() {
		return []MonitorResolution{{w.width, w.height}}
	}
	return w.monitorResolutions()
}

func (w *Window) SizeMM() (int, int, error) {
	if !w.hasNative() {
		return w.headlessSizeMM()
	}
	return w.sizeMM()
}

func (w *Window) ScreenSizeMM() (int, int, error) {
	if !w.hasNative() {
		return w.headlessSizeMM()
	}
	var err error
	if w.cachedScreenSizeWidthMM == 0 {
		w.cachedScreenSizeWidthMM, w.cacheScreenSizeHeightMM, err = w.screenSizeMM()
	}
	return w.cachedScreenSizeWidthMM, w.cacheScreenSizeHeightMM, err
}

func (w *Window) IsPhoneSize() bool {
	wmm, hmm, _ := w.SizeMM()
	return wmm < 178 || hmm < 170
}

func (w *Window) IsPCSize() bool {
	wmm, hmm, _ := w.SizeMM()
	return wmm > 254 || hmm > 254
}

func (w *Window) IsTabletSize() bool {
	return !w.IsPhoneSize() && !w.IsPCSize()
}

func DPI2PX(pixels, mm, targetMM int) int {
	debug.Assert(mm != 0, "DPI2PX mm cannot be zero")
	return targetMM * (pixels / mm)
}

func DPI2PXF(pixels, mm, targetMM float64) float64 {
	debug.Assert(mm != 0, "DPI2PXF mm cannot be zero")
	return targetMM * (pixels / mm)
}

func (w *Window) CursorStandard() { w.CursorStandardN(1) }

// CursorStandardN has the effect of n calls to CursorStandard: it undoes n
// cursor changes, and shows the standard cursor once none is left.
func (w *Window) CursorStandardN(n int) {
	if n <= 0 {
		return
	}
	w.cursorChangeCount = max(0, w.cursorChangeCount-n)
	if w.cursorChangeCount == 0 && w.hasNative() {
		w.cursorStandard()
	}
}

// CursorChanges returns how many cursor changes, such as CursorIbeam, are
// in effect: how many CursorStandard calls it takes to show the standard
// cursor again.
func (w *Window) CursorChanges() int { return w.cursorChangeCount }

func (w *Window) CursorHand() {
	if w.canChangeCursor() {
		w.cursorHand()
	}
	w.cursorChangeCount++
}

func (w *Window) CursorIbeam() {
	if w.canChangeCursor() {
		w.cursorIbeam()
	}
	w.cursorChangeCount++
}

func (w *Window) CursorSizeAll() {
	if w.canChangeCursor() {
		w.cursorSizeAll()
	}
	w.cursorChangeCount++
}

func (w *Window) CursorSizeNS() {
	if w.canChangeCursor() {
		w.cursorSizeNS()
	}
	w.cursorChangeCount++
}

func (w *Window) CursorSizeWE() {
	if w.canChangeCursor() {
		w.cursorSizeWE()
	}
	w.cursorChangeCount++
}

func (w *Window) CopyToClipboard(text string) { w.copyToClipboard(text) }
func (w *Window) ClipboardContents() string   { return w.clipboardContents() }

func (w *Window) Destroy() {
	w.Touchpad.Reset()
	w.Navigation.Cancel()
	defer tracing.NewRegion("Window.Destroy").End()
	if w.isDestroyed {
		return
	}
	w.isDestroyed = true
	w.isClosed = true
	w.ReleaseCursor()
	w.suspendMouse()
	w.removeFromActiveWindows()
	w.DestroyGPU()
	// TODO:  Pass both to not have this if statement
	if runtime.GOOS == "darwin" {
		destroyWindow(w.instance)
	} else {
		destroyWindow(w.handle)
	}
	if releaseCSSCursors != nil {
		releaseCSSCursors(w)
	}
	close(w.windowSync)
}

func (w *Window) DestroyGPU() {
	defer tracing.NewRegion("Window.DestroyGPU").End()
	if w.GpuInstance == nil {
		return
	}
	w.GpuHost.Destroy()
	w.GpuInstance = nil
	w.GpuHost = rendering.GPUApplication{}
}

func (w *Window) Focus() {
	defer tracing.NewRegion("Window.Focus").End()
	w.focus()
	w.cursorStandard()
}

func (w *Window) Position() (x int, y int) {
	x, y = w.position()
	w.x = x
	w.y = y
	return x, y
}

func (w *Window) SetPosition(x, y int) {
	w.setPosition(x, y)
	w.x = x
	w.y = y
}

func (w *Window) SetSize(width, height int) {
	debug.Assert(width >= 0, "window width cannot be negative")
	debug.Assert(height >= 0, "window height cannot be negative")
	if w.game.constrain != nil {
		w.game.constrain(width, height)
	}
	w.setSize(width, height)
	w.updateClientSize(width, height)
}

func (w *Window) updateClientSize(width, height int) {
	if w.width == width && w.height == height {
		return
	}
	w.width, w.height = width, height
	w.applyCursorLock()
}

func (w *Window) RemoveBorder()      { w.removeBorder() }
func (w *Window) AddBorder()         { w.addBorder() }
func (w *Window) ShowCursor()        { w.showCursor() }
func (w *Window) HideCursor()        { w.hideCursor() }
func (w *Window) IsFullScreen() bool { return w.isFullScreen }

func (w *Window) IsFocused() bool { return w.isFocused }

// ConfineCursor keeps the pointer inside the Linux window without pinning it
// to a pixel or changing its visibility. A fixed-position lock takes priority.
// Confinement ends on focus loss or a native file dialog. Other platforms
// currently ignore this request.
func (w *Window) ConfineCursor() {
	if !w.isClosed && !w.IsMinimized() && !w.dialogOpen && !w.lockRequested {
		w.confineCursor()
	}
}

// ConfineCursorIfInside requests confinement only while the window has
// focus. On X11 it also waits until the latest events place the pointer
// inside. Call it after Poll while confinement is wanted. Use ReleaseCursor
// to end an active grab.
func (w *Window) ConfineCursorIfInside() {
	if w.IsFocused() && !w.waitForMouseEntry {
		w.ConfineCursor()
	}
}

// ReleaseCursor ends confinement without disturbing a LockCursor request.
func (w *Window) ReleaseCursor() { w.releaseCursor() }

// IsCursorLocked reports the requested lock, even while capture is suspended.
func (w *Window) IsCursorLocked() bool { return w.lockRequested }

// CursorDrag owns a hidden cursor lock for one mouse gesture. Unlike a
// persistent lock, it ends on button release or interruption and never resumes.
type CursorDrag struct {
	window *Window
	button int
}

// BeginCursorDrag locks at the current client position. It returns nil if
// capture is unavailable or another lock already owns the cursor.
func (w *Window) BeginCursorDrag(button int) *CursorDrag {
	if !w.Mouse.Down(button) ||
		w.lockRequested || w.isClosed || w.IsMinimized() || w.dialogOpen || w.scriptedInput ||
		(w.hasNative() && !w.isFocused) {
		return nil
	}
	w.LockCursorHere()
	if w.hasNative() {
		if !w.cursorLocked {
			// The window system can refuse a grab. Leave the pointer visible.
			w.UnlockCursor()
			return nil
		}
		w.HideCursor()
	}
	w.cursorDrag = &CursorDrag{window: w, button: button}
	return w.cursorDrag
}

func (d *CursorDrag) Active() bool { return d != nil && d.window != nil }

func (d *CursorDrag) End() {
	if d.Active() {
		d.window.UnlockCursor()
	}
}

func (w *Window) UnlockCursor() {
	if !w.lockRequested {
		return
	}
	w.lockRequested = false
	if w.cursorLocked {
		w.unlockCursor()
		// The physical cursor can drift inside the clip rect during raw input.
		w.SetCursorPosition(w.lockX, w.lockY)
	}
	if d := w.cursorDrag; d != nil {
		d.window = nil
		w.cursorDrag = nil
		if w.hasNative() {
			w.ShowCursor()
		}
	}
	w.Mouse.ClearMotion()
}

func (w *Window) LockCursorHere() { w.LockCursor(int(w.Mouse.SX), int(w.Mouse.SY)) }

func (w *Window) LockCursorCenter() { w.LockCursor(w.width/2, w.height/2) }

// LockCursor pins the logical cursor to client coordinates in either input mode.
func (w *Window) LockCursor(x, y int) {
	debug.Assert(w.width > 0, "cannot lock cursor: window width must be greater than zero")
	debug.Assert(w.height > 0, "cannot lock cursor: window height must be greater than zero")
	w.lockRequested = true
	w.lockX, w.lockY = x, y
	w.applyCursorLock()
}

func (w *Window) applyCursorLock() {
	if !w.lockRequested || w.isClosed {
		return
	}
	if w.IsMinimized() {
		if w.cursorLocked {
			w.unlockCursor()
		}
		w.cursorDrag.End()
		w.Mouse.ClearMotion()
		return
	}
	w.lockX = min(max(0, w.lockX), w.width-1)
	w.lockY = min(max(0, w.lockY), w.height-1)
	if w.isFocused && !w.dialogOpen {
		w.lockCursor(w.lockX, w.lockY)
	}
	w.Mouse.TeleportTo(float32(w.lockX), float32(w.lockY), float32(w.width), float32(w.height))
	w.Mouse.ClearMotion()
}

func (w *Window) SetFullscreen() {
	if w.isFullScreen {
		return
	}
	w.setFullscreen()
	w.isFullScreen = true
}

func (w *Window) SetWindowed(width, height int) {
	debug.Assert(width > 0, "windowed mode width must be greater than zero")
	debug.Assert(height > 0, "windowed mode height must be greater than zero")
	if w.game.configured {
		_, work := w.displayLimits()
		if work.Valid() {
			requested := display.Size{Width: width, Height: height}
			size := w.game.Config.Launch(work, requested, requested)
			width, height = size.Width, size.Height
		}
	}
	if w.game.constrain != nil {
		w.game.constrain(width, height)
	}
	w.setWindowed(width, height)
	w.isFullScreen = false
}

func (w *Window) Center() (x int, y int) {
	x, y = w.Position()
	return x + w.Width()/2, y + w.Height()/2
}

// OpenDialog shows a modal native picker. Cancel returns (nil, nil).
func (w *Window) OpenDialog(options filesystem.DialogOptions) ([]string, error) {
	var paths []string
	err := w.withMouseSuspended(func() error {
		var err error
		paths, err = filesystem.OpenDialogWindow(options, w.handle)
		return err
	})
	return paths, err
}

func (w *Window) OpenFileDialog(startPath string, extensions []filesystem.DialogExtension, ok func(path string), cancel func()) error {
	debug.Assert(ok != nil, "OpenFileDialog requires a non-nil ok callback")
	return w.withMouseSuspended(func() error {
		return filesystem.OpenFileDialogWindow(startPath, extensions, ok, cancel, w.handle)
	})
}

func (w *Window) SaveFileDialog(startPath string, fileName string, extensions []filesystem.DialogExtension, ok func(path string), cancel func()) error {
	debug.Assert(ok != nil, "SaveFileDialog requires a non-nil ok callback")
	return w.withMouseSuspended(func() error {
		return filesystem.OpenSaveFileDialogWindow(startPath, fileName, extensions, ok, cancel, w.handle)
	})
}

// Native file dialogs are synchronous and may pump focus events before returning.
func (w *Window) withMouseSuspended(dialog func() error) error {
	if w.dialogOpen {
		return dialog()
	}
	w.dialogOpen = true
	w.ReleaseCursor()
	w.suspendMouse()
	defer func() {
		w.dialogOpen = false
		w.resumeMouse()
	}()
	return dialog()
}

func (w *Window) suspendMouse() {
	if w.cursorLocked {
		w.unlockCursor()
	}
	// End after releasing native capture so we don't warp an unfocused pointer.
	w.cursorDrag.End()
	w.disableRawMouse()
	w.Mouse.ClearMotion()
}

func (w *Window) resumeMouse() {
	if !w.isFocused || w.dialogOpen || w.isClosed {
		return
	}
	if w.rawMouseEnabled {
		w.enableRawMouse()
	}
	w.applyCursorLock()
}

// IsRawMouseEnabled reports the preference. Backends without raw input use
// their normal relative motion fallback while locked.
func (w *Window) IsRawMouseEnabled() bool { return w.rawMouseEnabled }
func (w *Window) EnableRawMouseInput()    { w.setRawMouseInput(true) }
func (w *Window) DisableRawMouseInput()   { w.setRawMouseInput(false) }

func (w *Window) setRawMouseInput(enabled bool) {
	if enabled == w.rawMouseEnabled {
		return
	}
	w.rawMouseEnabled = enabled
	if !w.isFocused || w.dialogOpen {
		return
	}
	if enabled {
		w.enableRawMouse()
	} else {
		w.disableRawMouse()
	}
	// Reset the native sampling baseline, including the legacy warp point.
	w.applyCursorLock()
}

func (w *Window) SetTitle(name string) { w.setTitle(name) }

func (w *Window) SetTitleBarMode(mode TitleBarMode) {
	debug.Assert(mode <= TitleBarModeDark, "Invalid TitleBarMode")
	w.titleBarMode = mode
	w.setTitleBarMode(mode)
}
func (w *Window) TitleBarMode() TitleBarMode { return w.getTitleBarMode() }

func (w *Window) SetIcon(img image.Image) {
	if img == nil {
		slog.Error("failed to set the window icon, a nil image was supplied")
		return
	}
	w.setIcon(img)
}

func (w *Window) SetCursorPosition(x, y int) {
	if w.lockRequested {
		w.LockCursor(x, y)
		return
	}
	w.setCursorPosition(x, y)
	w.Mouse.TeleportTo(float32(x), float32(y), float32(w.width), float32(w.height))
}

// ReadApplicationAsset will read an asset bound to the application. This is
// typically only useful on mobile platforms like Android. Platforms like Linux,
// Windows, and Mac will return an error, use #ReadFile instead
func (w *Window) ReadApplicationAsset(path string) ([]byte, error) {
	return w.readApplicationAsset(path)
}

func (w *Window) requestSync() {
	w.syncRequest = true
}

// canChangeCursor reports whether a cursor change should reach the platform:
// w has a native window and no earlier change is in effect.
func (w *Window) canChangeCursor() bool {
	return w.cursorChangeCount == 0 && w.hasNative()
}

// hasNative reports whether a platform window is behind w. A window from
// NewHeadless, or a bare &Window{}, has none (see NewHeadless).
func (w *Window) hasNative() bool { return w.handle != nil }

func (w *Window) processWindowResizeEvent(evt *WindowResizeEvent) {
	width, height := int(evt.width), int(evt.height)
	if w.width != width || w.height != height {
		now := time.Now()
		w.lastResize.Store(&now)
		w.updateClientSize(width, height)
	}
	w.left = int(evt.left)
	w.top = int(evt.top)
	w.right = int(evt.right)
	w.bottom = int(evt.bottom)
	w.cachedScreenSizeWidthMM, w.cacheScreenSizeHeightMM = 0, 0
	w.dpmmCache.Store(0)
}

func (w *Window) processWindowMoveEvent(evt *WindowMoveEvent) {
	ww := w.right - w.left
	wh := w.bottom - w.top
	w.x = int(evt.x)
	w.y = int(evt.y)
	w.left = w.x
	w.top = w.y
	w.right = w.x + ww
	w.bottom = w.y + wh
	w.cachedScreenSizeWidthMM, w.cacheScreenSizeHeightMM = 0, 0
	w.dpmmCache.Store(0)
	w.invalidateMonitorCache()
	w.OnMove.Execute()
}

func (w *Window) processWindowActivityEvent(evt *WindowActivityEvent) {
	defer tracing.NewRegion("Window.processWindowActivityEvent").End()
	switch evt.activityType {
	case windowEventActivityTypeMinimize:
		// TODO:  Not implemented yet
	case windowEventActivityTypeMaximize:
		// TODO:  Not implemented yet
	case windowEventActivityTypeClose:
		w.RequestClose()
	case windowEventActivityTypeFocus:
		w.becameActive()
	case windowEventActivityTypeBlur:
		w.becameInactive()
	}
}

func (w *Window) processMouseMoveEvent(evt *MouseMoveWindowEvent) {
	if w.scriptedInput {
		return
	}
	defer tracing.NewRegion("Window.processMouseMoveEvent").End()
	w.Mouse.MoveTo(float32(evt.x), float32(evt.y), float32(w.width), float32(w.height))
	UpdateDragData(w, int(evt.x), int(evt.y))
}

func (w *Window) processMouseButtonEvent(evt *MouseButtonWindowEvent) {
	if w.scriptedInput {
		return
	}
	defer tracing.NewRegion("Window.processMouseButtonEvent").End()
	var targetButton int
	switch evt.buttonId {
	case nativeMouseButtonLeft:
		targetButton = hid.MouseButtonLeft
	case nativeMouseButtonMiddle:
		targetButton = hid.MouseButtonMiddle
	case nativeMouseButtonRight:
		targetButton = hid.MouseButtonRight
	case nativeMouseButtonX1:
		targetButton = hid.MouseButtonX1
	case nativeMouseButtonX2:
		targetButton = hid.MouseButtonX2
	}
	switch evt.action {
	case windowEventButtonTypeDown:
		// A click can be the first sample after focus, or arrive ahead of
		// the next move. Use its client coordinates as the drag anchor.
		if !w.cursorLocked {
			w.Mouse.MoveTo(float32(evt.x), float32(evt.y), float32(w.width), float32(w.height))
			// Keep releases outside the game so an active drag can always end.
			if w.game.Config.Locked {
				if _, inside := w.GamePoint(int(evt.x), int(evt.y)); !inside {
					return
				}
			}
		}
		w.Mouse.SetDown(targetButton)
	case windowEventButtonTypeUp:
		w.Mouse.SetUp(targetButton)
		if targetButton == hid.MouseButtonLeft {
			w.resetDragDataInFrames = 2
			UpdateDragDrop(w, int(w.Mouse.SX), int(w.Mouse.SY))
		}
	}
}

func (w *Window) nativeGesture(e hid.GestureEvent, wheel matrix.Vec2) {
	if w.scriptedInput {
		return
	}
	k := &w.Keyboard
	e.Modifiers = hid.GestureModifiers{Alt: k.HasAlt(), Shift: k.HasShift(), Ctrl: k.HasCtrl(), Meta: k.HasMeta()}
	if e.Fields&hid.GesturePosition == 0 {
		e.Position = matrix.NewVec2(w.Mouse.SX, w.Mouse.SY)
		e.Fields |= hid.GesturePosition
	}
	if w.Touchpad.Push(e, wheel) {
		w.Mouse.SetScroll(w.Mouse.ScrollX+float32(wheel[0]), w.Mouse.ScrollY+float32(wheel[1]))
	}
}

func (w *Window) processMouseScrollEvent(evt *MouseScrollWindowEvent) {
	w.processScroll(float32(evt.deltaX), float32(evt.deltaY))
}

func (w *Window) processScroll(dx, dy float32) {
	if w.scriptedInput {
		return
	}
	defer tracing.NewRegion("Window.processMouseScrollEvent").End()
	s := w.Mouse.Scroll()
	w.Mouse.SetScroll(float32(s.X())+dx, float32(s.Y())+dy)
}

func (w *Window) nativeKeyboardButton(evt *KeyboardButtonWindowEvent) {
	if evt.action == windowEventButtonTypeDown && !w.scriptedInput {
		key := hid.ToKeyboardKey(int(evt.buttonId))
		if !w.Keyboard.IsToggleKey(key) {
			w.Keyboard.NativeKeyDown(key)
		}
		return
	}
	w.processKeyboardButtonEvent(evt)
}

func (w *Window) processKeyboardButtonEvent(evt *KeyboardButtonWindowEvent) {
	w.processKey(hid.ToKeyboardKey(int(evt.buttonId)), evt.action)
}

func (w *Window) processKey(key hid.KeyboardKey, action WindowEventButtonType) {
	if w.scriptedInput {
		return
	}
	defer tracing.NewRegion("Window.processKeyboardButtonEvent").End()
	switch action {
	case windowEventButtonTypeDown:
		if !w.Keyboard.IsToggleKey(key) {
			w.Keyboard.SetKeyDown(key)
		}
	case windowEventButtonTypeUp:
		if w.Keyboard.IsToggleKey(key) {
			w.Keyboard.ToggleKey(key)
		} else {
			w.Keyboard.SetKeyUp(key)
		}
	}
}

func (w *Window) processGamepadStateEvent(evt *GamepadStateWindowEvent) {
	if w.scriptedInput {
		return
	}
	defer tracing.NewRegion("Window.processGamepadStateEvent").End()
	if evt.connectionType == windowEventGamepadConnectionTypeDisconnected {
		w.Gamepad.Disconnected(int(evt.gamepadId))
	} else {
		w.Gamepad.Connected(int(evt.gamepadId))
	}
	for i := 0; i < int(unsafe.Sizeof(evt.buttons)*8); i++ {
		buttonId := evt.buttons & (1 << i)
		btn, err := hid.ToGamepadButton(i)
		if err != nil {
			continue
		}
		if buttonId != 0 {
			w.Gamepad.SetButtonDown(int(evt.gamepadId), btn)
		} else {
			w.Gamepad.SetButtonUp(int(evt.gamepadId), btn)
		}
	}
	id := int(evt.gamepadId)
	w.Gamepad.SetAxis(id, hid.GamepadAxisLeftHorizontal, float32(evt.thumbLX)/math.MaxInt16)
	w.Gamepad.SetAxis(id, hid.GamepadAxisLeftVertical, float32(evt.thumbLY)/math.MaxInt16)
	w.Gamepad.SetAxis(id, hid.GamepadAxisRightHorizontal, float32(evt.thumbRX)/math.MaxInt16)
	w.Gamepad.SetAxis(id, hid.GamepadAxisRightVertical, float32(evt.thumbRY)/math.MaxInt16)
	w.Gamepad.SetAxis(id, hid.GamepadAxisLeftTrigger, float32(evt.leftTrigger)/math.MaxUint8)
	w.Gamepad.SetAxis(id, hid.GamepadAxisRightTrigger, float32(evt.rightTrigger)/math.MaxUint8)
}

func (w *Window) processTouchStateEvent(evt *TouchStateWindowEvent) {
	if w.scriptedInput {
		return
	}
	defer tracing.NewRegion("Window.processTouchStateEvent").End()
	switch evt.actionState {
	case touchActionStateUp:
		w.Touch.SetUp(int64(evt.index), evt.x, evt.y, float32(w.height))
	case touchActionStateMove:
		w.Touch.SetMoved(int64(evt.index), evt.x, evt.y, float32(w.height))
	case touchActionStateCancel:
		w.Touch.Cancel()
	}
}

func (w *Window) processStylusStateEvent(evt *StylusStateWindowEvent) {
	if w.scriptedInput {
		return
	}
	defer tracing.NewRegion("Window.processStylusStateEvent").End()
	switch evt.actionState {
	case stylusActionStateHoverEnter:
		w.Stylus.SetActionState(hid.StylusActionHoverEnter)
	case stylusActionStateHoverMove:
		w.Stylus.SetActionState(hid.StylusActionHoverMove)
	case stylusActionStateHoverExit:
		w.Stylus.SetActionState(hid.StylusActionHoverExit)
	case stylusActionStateDown:
		w.Stylus.SetActionState(hid.StylusActionDown)
	case stylusActionStateMove:
		w.Stylus.SetActionState(hid.StylusActionMove)
	case stylusActionStateUp:
		w.Stylus.SetActionState(hid.StylusActionUp)
	case stylusActionStateNone:
	default:
		w.Stylus.SetActionState(hid.StylusActionNone)
	}
	w.Stylus.Set(evt.x, evt.y, evt.pressure, evt.distance, float32(w.height))
}

func (w *Window) removeFromActiveWindows() {
	defer tracing.NewRegion("Window.removeFromActiveWindows").End()
	for i := range activeWindows {
		if activeWindows[i] == w {
			activeWindows = slices.Delete(activeWindows, i, i+1)
			break
		}
	}
	windowLookup.Delete(w.lookupId)
}

func (w *Window) becameInactive() {
	defer tracing.NewRegion("Window.becameInactive").End()
	w.isFocused = false
	w.suspendMouse()
	if !w.scriptedInput {
		w.resetInput()
	}
	w.OnDeactivate.Execute()
}

func (w *Window) resetInput() {
	w.Keyboard.Reset()
	w.Mouse.Reset()
	w.Touchpad.Reset()
	w.Navigation.Cancel()
	w.mobileMotion.queue = w.mobileMotion.queue[:0]
	w.Touch.Cancel()
	w.Stylus.Reset()
	w.Gamepad.Reset()
}

func (w *Window) becameActive() {
	defer tracing.NewRegion("Window.becameActive").End()
	w.cursorStandard()
	idx := -1
	for i := range activeWindows {
		if activeWindows[i] == w {
			idx = i
			break
		}
	}
	if idx >= 0 {
		klib.SliceMove(activeWindows, idx, 0)
	}
	w.isFocused = true
	w.resumeMouse()
	w.OnActivate.Execute()
}

func goProcessEventsCommon(goWindow uint64, events unsafe.Pointer, eventCount uint32) {
	defer tracing.NewRegion("windowing.goProcessEventsCommon").End()
	gw, ok := windowLookup.Load(goWindow)
	if !ok || gw == nil {
		return
	}
	win := gw.(*Window)
	for range eventCount {
		eType, body := readType(events)
		switch eType {
		case windowEventTypeSetHandle:
			evt := asSetHandleEvent(body)
			win.handle = evt.hwnd
			win.instance = evt.instance
			win.nativeSurfaceRevision++
		case windowEventTypeActivity:
			win.processWindowActivityEvent(asWindowActivityEvent(body))
		case windowEventTypeMove:
			win.processWindowMoveEvent(asWindowMoveEvent(body))
		case windowEventTypeResize:
			win.processWindowResizeEvent(asWindowResizeEvent(body))
			win.resizedFromNativeAPI = true
		case windowEventTypeMouseMove:
			win.processMouseMoveEvent(asMouseMoveWindowEvent(body))
		case windowEventTypeMouseScroll:
			win.processMouseScrollEvent(asMouseScrollWindowEvent(body))
		case windowEventTypeMouseButton:
			win.processMouseButtonEvent(asMouseButtonWindowEvent(body))
		case windowEventTypeKeyboardButton:
			win.processKeyboardButtonEvent(asKeyboardButtonWindowEvent(body))
		case windowEventTypeGamepadState:
			win.processGamepadStateEvent(asGamepadStateWindowEvent(body))
		case windowEventTypeTouchState:
			win.processTouchStateEvent(asTouchStateWindowEvent(body))
		case windowEventTypeStylusState:
			win.processStylusStateEvent(asStylusStateWindowEvent(body))
		case windowEventTypeFatal:
			events = body
			win.fatalFromNativeAPI = true
		}
		events = unsafe.Pointer(uintptr(body) + evtUnionSize)
	}
}
