/******************************************************************************/
/* window_windows.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

// Package win32 owns the native window and message pump. The host pins its
// frame goroutine to one OS thread for creation, polling and destruction.
package win32

import (
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
	"kaijuengine.com/platform/dynlib"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	dwmapi   = windows.NewLazySystemDLL("dwmapi.dll")
	advapi32 = windows.NewLazySystemDLL("advapi32.dll")
)

var (
	procAdjustWindowRectExForDpi      = user32.NewProc("AdjustWindowRectExForDpi")
	procSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
)

// Cached function pointers: resolved lazily exactly once, never per call.
var (
	procAdjustWindowRectEx         = user32.NewProc("AdjustWindowRectEx")
	procBringWindowToTop           = user32.NewProc("BringWindowToTop")
	procClipCursor                 = user32.NewProc("ClipCursor")
	procCreateWindowExW            = user32.NewProc("CreateWindowExW")
	procDefWindowProcW             = user32.NewProc("DefWindowProcW")
	procDestroyWindow              = user32.NewProc("DestroyWindow")
	procDispatchMessageW           = user32.NewProc("DispatchMessageW")
	procEnumDisplayMonitors        = user32.NewProc("EnumDisplayMonitors")
	procEnumDisplaySettingsW       = user32.NewProc("EnumDisplaySettingsW")
	procGetActiveWindow            = user32.NewProc("GetActiveWindow")
	procGetKeyState                = user32.NewProc("GetKeyState")
	procGetClientRect              = user32.NewProc("GetClientRect")
	procClientToScreen             = user32.NewProc("ClientToScreen")
	procGetCursorPos               = user32.NewProc("GetCursorPos")
	procGetDpiForWindow            = user32.NewProc("GetDpiForWindow")
	procGetForegroundWindow        = user32.NewProc("GetForegroundWindow")
	procGetMonitorInfoW            = user32.NewProc("GetMonitorInfoW")
	procGetModuleHandleW           = kernel32.NewProc("GetModuleHandleW")
	procGetRawInputData            = user32.NewProc("GetRawInputData")
	procGetSystemMetrics           = user32.NewProc("GetSystemMetrics")
	procGetWindowLongW             = user32.NewProc("GetWindowLongW")
	procGetWindowPlacement         = user32.NewProc("GetWindowPlacement")
	procGetWindowRect              = user32.NewProc("GetWindowRect")
	procGetWindowThreadProcessId   = user32.NewProc("GetWindowThreadProcessId")
	procLoadCursorW                = user32.NewProc("LoadCursorW")
	procLoadIconW                  = user32.NewProc("LoadIconW")
	procMapVirtualKeyW             = user32.NewProc("MapVirtualKeyW")
	procMonitorFromWindow          = user32.NewProc("MonitorFromWindow")
	procPeekMessageW               = user32.NewProc("PeekMessageW")
	procPostMessageW               = user32.NewProc("PostMessageW")
	procRegisterClassW             = user32.NewProc("RegisterClassW")
	procRegisterRawInputDevices    = user32.NewProc("RegisterRawInputDevices")
	procReleaseCapture             = user32.NewProc("ReleaseCapture")
	procReleaseDC                  = user32.NewProc("ReleaseDC")
	procSendMessageW               = user32.NewProc("SendMessageW")
	procSetCapture                 = user32.NewProc("SetCapture")
	procSetCursor                  = user32.NewProc("SetCursor")
	procSetCursorPos               = user32.NewProc("SetCursorPos")
	procScreenToClient             = user32.NewProc("ScreenToClient")
	procSetFocus                   = user32.NewProc("SetFocus")
	procSetWindowLongW             = user32.NewProc("SetWindowLongW")
	procSetWindowPos               = user32.NewProc("SetWindowPos")
	procSetWindowTextW             = user32.NewProc("SetWindowTextW")
	procShowCursor                 = user32.NewProc("ShowCursor")
	procShowWindow                 = user32.NewProc("ShowWindow")
	procTranslateMessage           = user32.NewProc("TranslateMessage")
	procDeleteObject               = gdi32.NewProc("DeleteObject")
	procCreateSolidBrush           = gdi32.NewProc("CreateSolidBrush")
	procGetDC                      = user32.NewProc("GetDC")
	procGetDeviceCaps              = gdi32.NewProc("GetDeviceCaps")
	procDwmSetWindowAttribute      = dwmapi.NewProc("DwmSetWindowAttribute")
	procGlobalSize                 = kernel32.NewProc("GlobalSize")
	procGlobalAlloc                = kernel32.NewProc("GlobalAlloc")
	procGlobalLock                 = kernel32.NewProc("GlobalLock")
	procGlobalUnlock               = kernel32.NewProc("GlobalUnlock")
	procGlobalFree                 = kernel32.NewProc("GlobalFree")
	procRegGetValueW               = advapi32.NewProc("RegGetValueW")
	procOpenClipboard              = user32.NewProc("OpenClipboard")
	procCloseClipboard             = user32.NewProc("CloseClipboard")
	procEmptyClipboard             = user32.NewProc("EmptyClipboard")
	procGetClipboardOwner          = user32.NewProc("GetClipboardOwner")
	procGetClipboardData           = user32.NewProc("GetClipboardData")
	procSetClipboardData           = user32.NewProc("SetClipboardData")
	procIsClipboardFormatAvailable = user32.NewProc("IsClipboardFormatAvailable")
)

const gmemMoveable = 0x0002

// Cache addresses for the allocation-free message pump.
var (
	addrPeekMessageW     = sync.OnceValue(func() uintptr { return procPeekMessageW.Addr() })
	addrTranslateMessage = sync.OnceValue(func() uintptr { return procTranslateMessage.Addr() })
	addrDispatchMessageW = sync.OnceValue(func() uintptr { return procDispatchMessageW.Addr() })
	addrGetRawInputData  = sync.OnceValue(func() uintptr { return procGetRawInputData.Addr() })
	addrDefWindowProcW   = sync.OnceValue(func() uintptr { return procDefWindowProcW.Addr() })
)

// Win32 constants.
const (
	// Window styles
	wsOverlappedWindow = 0x00CF0000
	wsPopup            = 0x80000000
	wsCaption          = 0x00C00000
	wsThickFrame       = 0x00040000
	wsMinimizeBox      = 0x00020000
	wsMaximizeBox      = 0x00010000
	wsSysMenu          = 0x00080000

	wsExDlgModalFrame = 0x00000080
	wsExWindowEdge    = 0x00000100
	wsExClientEdge    = 0x00000200
	wsExStaticEdge    = 0x00020000

	// ShowWindow / SetWindowPos
	swShow          = 5
	swpNoSize       = 0x0001
	swpNoMove       = 0x0002
	swpNoZOrder     = 0x0004
	swpNoActivate   = 0x0010
	swpFrameChanged = 0x0020

	// Messages
	wmDestroy       = 0x0002
	wmMove          = 0x0003
	wmSize          = 0x0005
	wmDpiChanged    = 0x02E0
	wmActivate      = 0x0006
	wmSetCursor     = 0x0020
	wmNcCreate      = 0x0081
	wmNcActivate    = 0x0086
	wmPaint         = 0x000F
	wmClose         = 0x0010
	wmSettingChange = 0x001A
	wmSysCommand    = 0x0112
	wmInput         = 0x00FF
	wmKeyDown       = 0x0100
	wmKeyUp         = 0x0101
	wmSysKeyDown    = 0x0104
	wmSysKeyUp      = 0x0105
	wmMouseMove     = 0x0200
	wmLButtonDown   = 0x0201
	wmLButtonUp     = 0x0202
	wmRButtonDown   = 0x0204
	wmRButtonUp     = 0x0205
	wmMButtonDown   = 0x0207
	wmMButtonUp     = 0x0208
	wmMouseWheel    = 0x020A
	wmXButtonDown   = 0x020B
	wmXButtonUp     = 0x020C
	wmMouseHWheel   = 0x020E
	wmThemeChanged  = 0x031A

	scKeyMenu = 0xF100

	waInactive    = 0
	waActive      = 1
	waClickActive = 2

	pmRemove = 1

	// Virtual keys
	vkShift    = 0x10
	vkControl  = 0x11
	vkMenu     = 0x12
	vkCapital  = 0x14
	vkNumLock  = 0x90
	vkScroll   = 0x91
	vkLControl = 0xA2
	vkRControl = 0xA3
	vkLMenu    = 0xA4
	vkRMenu    = 0xA5

	mapvkVscToVkEx = 3

	wheelDelta = 120

	// GetSystemMetrics
	smCxScreen        = 0
	smCyScreen        = 1
	smCxVirtualScreen = 78
	smCyVirtualScreen = 79

	// GetDeviceCaps
	horzSize = 4
	vertSize = 6

	gwlStyle   = int32(-16)
	gwlExStyle = int32(-20)

	// WM_USER private messages
	uwmSetCursor           = 0x0401 // WM_USER + 1
	uwmSetTitleBarMode     = 0x0402 // WM_USER + 2
	uwmSetFileDrop         = 0x0403 // WM_USER + 3 (filedrop builds only)
	uwmSetCursorVisibility = 0x0404 // WM_USER + 4
	uwmSetTitle            = 0x0405 // WM_USER + 5

	wmDropFiles = 0x0233

	// System cursor resources
	idcArrow   = 32512
	idcIbeam   = 32513
	idcSizeWe  = 32644
	idcSizeNs  = 32645
	idcSizeAll = 32646
	idcHand    = 32649

	// Raw input
	ridInput            = 0x10000003
	rimTypeMouse        = 0
	mouseMoveAbsolute   = 0x01
	mouseVirtualDesktop = 0x02
	ridevRemove         = 0x00000001

	// Monitors / display settings
	monitorDefaultToNearest = 2
	enumCurrentSettings     = 0xffffffff

	// XInput
	xuserMaxCount            = 4
	xinputLeftThumbDeadzone  = 7849
	xinputRightThumbDeadzone = 8689
	xinputTriggerThreshold   = 30

	// Clipboard
	cfUnicodeText = 13

	// Registry
	hkeyCurrentUser = windows.HKEY_CURRENT_USER
	rrfRtRegDword   = 0x00000010

	// Title bar modes
	windowTitleBarModeSystem = 0
	windowTitleBarModeLight  = 1
	windowTitleBarModeDark   = 2

	dwmwaUseImmersiveDarkMode         = 20
	dwmwaUseImmersiveDarkModeBefore20 = 19
)

type point struct{ x, y int32 }

type rect struct {
	left, top, right, bottom int32
}

// winMsg mirrors the Win32 MSG structure.
type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
	private uint32
}

type wndClassW struct {
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  uintptr
	lpszClassName *uint16
}

type windowPlacement struct {
	length           uint32
	flags            uint32
	showCmd          uint32
	ptMinPosition    point
	ptMaxPosition    point
	rcNormalPosition rect
}

type monitorInfo struct {
	cbSize    uint32
	rcMonitor rect
	rcWork    rect
	dwFlags   uint32
}

type monitorInfoExW struct {
	monitorInfo
	szDevice [32]uint16
}

type devModeW struct {
	dmDeviceName         [32]uint16
	dmSpecVersion        uint16
	dmDriverVersion      uint16
	dmSize               uint16
	dmDriverExtra        uint16
	dmFields             uint32
	dmPosition           point
	dmDisplayOrientation uint32
	dmDisplayFixedOutput uint32
	dmColor              int16
	dmDuplex             int16
	dmYResolution        int16
	dmTTOption           int16
	dmCollate            int16
	dmFormName           [32]uint16
	dmLogPixels          uint16
	dmBitsPerPel         uint32
	dmPelsWidth          uint32
	dmPelsHeight         uint32
	dmDisplayFlags       uint32
	dmDisplayFrequency   uint32
	dmICMMethod          uint32
	dmICMIntent          uint32
	dmMediaType          uint32
	dmDitherType         uint32
	dmReserved1          uint32
	dmReserved2          uint32
	dmPanningWidth       uint32
	dmPanningHeight      uint32
}

type rawInputDevice struct {
	usUsagePage uint16
	usUsage     uint16
	dwFlags     uint32
	hwndTarget  uintptr
}

type rawInputHeader struct {
	dwType  uint32
	dwSize  uint32
	hDevice uintptr
	wParam  uintptr
}

type xinputGamepad struct {
	wButtons      uint16
	bLeftTrigger  uint8
	bRightTrigger uint8
	sThumbLX      int16
	sThumbLY      int16
	sThumbRX      int16
	sThumbRY      int16
}

type xinputState struct {
	packetNumber uint32
	gamepad      xinputGamepad
}

type MonitorResolution struct{ Width, Height int }

type Window struct {
	pad manipulation
	// Client aspect constraint for interactive resizing. A fixed window can
	// still be resized by the game or maximized by the window manager.
	AspectWidth, AspectHeight int32
	FixedSize                 bool
	instance                  uintptr
	icon                      uintptr
	titleMu                   sync.Mutex
	gamepadLastPoll           time.Time
	gamepadState              xinputState
	gamepadCooldowns          [xuserMaxCount]float64
	onDrop                    func(x, y int, paths []string)
	dispatch                  func(Event)
	events                    []Event
	flushing                  bool
	touches                   map[uint16]bool
	requestedTrackSize        point
	activeCursor              uintptr
	hwnd                      uintptr
	left, top, right, bottom  int
	clientRect                rect
	mouseX, mouseY            int
	titleBarMode              int
	pendingTitle              []uint16
	cursorHidden              bool
	rawInputRegistered        bool
	lockCursor                struct {
		x, y, dx, dy int
		active       bool
		absolute     rawAbsolutePointer
	}
	savedState struct {
		style   uint32
		exStyle uint32
		rect    rect
	}
}

var (
	nextID       atomic.Uintptr
	creating     sync.Map // creation ID to *Window during CreateWindowExW
	byHandle     sync.Map // HWND to *Window
	wndProc      = syscall.NewCallback(windowProc)
	enumMonitors = syscall.NewCallback(monitorProc)

	xinputProcOnce     sync.Once
	xinputGetStateProc *windows.LazyProc
)

var fileDropWndProc func(s *Window, msg, wParam, lParam uintptr) (uintptr, bool)

func FromHandle(hwnd uintptr) *Window {
	v, _ := byHandle.Load(hwnd)
	s, _ := v.(*Window)
	return s
}

// nativePointer interprets a pointer-sized value supplied by Windows.
// Only use this for native addresses or opaque Win32 handles, never Go memory.
func nativePointer(value uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&value))
}

func (s *Window) Handle() unsafe.Pointer   { return nativePointer(s.hwnd) }
func (s *Window) Instance() unsafe.Pointer { return nativePointer(s.instance) }

func lowWord(v uintptr) int32  { return int32(int16(v & 0xFFFF)) }
func highWord(v uintptr) int32 { return int32(int16((v >> 16) & 0xFFFF)) }

func defWindowProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	r, _, _ := syscall.Syscall6(addrDefWindowProcW(), 4, hwnd, msg, wParam, lParam, 0, 0)
	return r
}

// LazyProc.Call forces its variadic arguments and pointed-to buffers onto
// the heap. Use SyscallN directly for frequent synchronous window messages.
// Pass pointer conversions at the call site so Go keeps the storage live.
func getWindowRect(hwnd uintptr, r *rect) bool {
	v, _, _ := syscall.SyscallN(procGetWindowRect.Addr(), hwnd, uintptr(unsafe.Pointer(r)))
	return v != 0
}

func getClientRect(hwnd uintptr, r *rect) bool {
	v, _, _ := syscall.SyscallN(procGetClientRect.Addr(), hwnd, uintptr(unsafe.Pointer(r)))
	return v != 0
}

func getWindowLongW(hwnd uintptr, index int32) uint32 {
	v, _, _ := procGetWindowLongW.Call(hwnd, uintptr(index))
	return uint32(v)
}

func setWindowLongW(hwnd uintptr, index int32, value uint32) {
	procSetWindowLongW.Call(hwnd, uintptr(index), uintptr(value))
}

func postMessage(hwnd uintptr, msg uint32, wParam, lParam uintptr) {
	syscall.SyscallN(procPostMessageW.Addr(), hwnd, uintptr(msg), wParam, lParam)
}

func monitorProc(hmonitor, hdc uintptr, r *rect, query *monitorResolutionQuery) uintptr {
	width := int32(0)
	height := int32(0)
	if r != nil {
		width = r.right - r.left
		height = r.bottom - r.top
	}
	var monitorInfo monitorInfoExW
	monitorInfo.cbSize = uint32(unsafe.Sizeof(monitorInfo))
	if v, _, _ := procGetMonitorInfoW.Call(hmonitor, uintptr(unsafe.Pointer(&monitorInfo))); v != 0 {
		var mode devModeW
		mode.dmSize = uint16(unsafe.Sizeof(mode))
		if v, _, _ := procEnumDisplaySettingsW.Call(
			uintptr(unsafe.Pointer(&monitorInfo.szDevice[0])), enumCurrentSettings,
			uintptr(unsafe.Pointer(&mode))); v != 0 {
			width = int32(mode.dmPelsWidth)
			height = int32(mode.dmPelsHeight)
		}
	}
	if query.count < len(query.resolutions) {
		query.resolutions[query.count] = MonitorResolution{
			Width:  int(width),
			Height: int(height),
		}
	}
	query.count++
	return 1
}

type monitorResolutionQuery struct {
	resolutions []MonitorResolution
	count       int
}

func enumMonitorResolutions(resolutions []MonitorResolution) int {
	q := monitorResolutionQuery{resolutions: resolutions}
	procEnumDisplayMonitors.Call(0, 0, enumMonitors, uintptr(unsafe.Pointer(&q)))
	return q.count
}

func windowProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	if msg == wmNcCreate {
		// CREATESTRUCTW starts with lpCreateParams. Pass an integer ID so
		// Windows never retains a pointer into the Go heap.
		id := *(*uintptr)(nativePointer(lParam))
		if v, ok := creating.Load(id); ok {
			s := v.(*Window)
			s.hwnd = hwnd
			byHandle.Store(hwnd, s)
		}
		return defWindowProc(hwnd, msg, wParam, lParam)
	}
	s := FromHandle(hwnd)
	if s == nil {
		return defWindowProc(hwnd, msg, wParam, lParam)
	}
	if msg >= wmMouseMove && msg <= wmMouseHWheel && s.touches != nil {
		extra, _, _ := getMessageExtraInfo.Call()
		if touchMouseMessage(extra) {
			return 0
		}
	}
	switch msg {
	case wmPointerDown, wmPointerUpdate, wmPointerUp, wmPointerCaptureChanged:
		if s.touchMessage(msg, wParam, lParam) {
			return 0
		}
	case 0x0250: // DM_POINTERHITTEST
		if s.contact(wParam & 0xffff) {
			return 0
		}
	case 0x0214: // WM_SIZING
		if s.FixedSize {
			if getWindowRect(hwnd, (*rect)(nativePointer(lParam))) {
				return 1
			}
		} else if s.AspectWidth > 0 && s.AspectHeight > 0 {
			r := (*rect)(nativePointer(lParam))
			dx, dy := s.frameSize(0, 0, wsOverlappedWindow, 0)
			constrainClient(r, wParam, int32(dx), int32(dy), s.AspectWidth, s.AspectHeight)
			return 1
		}
	case 0x0024: // WM_GETMINMAXINFO
		// Windows caps the initial client to the monitor. Permit explicitly
		// requested physical dimensions for high-DPI and offscreen rendering.
		result := defWindowProc(hwnd, msg, wParam, lParam)
		limits := (*struct{ reserved, maxSize, maxPosition, minTrack, maxTrack point })(nativePointer(lParam))
		limits.maxTrack.x = max(limits.maxTrack.x, s.requestedTrackSize.x)
		limits.maxTrack.y = max(limits.maxTrack.y, s.requestedTrackSize.y)
		return result
	case wmClose:
		s.push(Event{Kind: Close})
		s.flushEvents()
		return 0
	case wmDpiChanged:
		// The suggested outer rectangle belongs to Windows only for this
		// callback. Copy it before dispatch, which may be deferred.
		r := *(*rect)(nativePointer(lParam))
		s.push(Event{Kind: DPIChanged, DPI: lowWord(wParam), Bounds: Bounds{
			Left: r.left, Top: r.top, Right: r.right, Bottom: r.bottom,
		}})
		s.flushEvents()
		return 0
	case wmDestroy:
		// Each host owns its own window. Closing one must not quit the thread.
		return 0
	case wmActivate:
		switch lowWord(wParam) {
		case waActive, waClickActive:
			s.push(Event{Kind: Focus})
		case waInactive:
			s.lockCursor.dx, s.lockCursor.dy = 0, 0
			s.lockCursor.absolute = rawAbsolutePointer{}
			if s.lockCursor.active {
				syscall.SyscallN(procClipCursor.Addr(), 0)
			}
			s.stopPad()
			clear(s.touches)
			s.push(Event{Kind: Blur})
		}
		s.flushEvents()
	case wmSettingChange, wmThemeChanged:
		if s.titleBarMode == windowTitleBarModeSystem {
			applyTitleBarMode(hwnd, s.titleBarMode)
		}
	case wmMove:
		var windowRect rect
		if getWindowRect(hwnd, &windowRect) {
			s.left = int(windowRect.left)
			s.top = int(windowRect.top)
			s.right = int(windowRect.right)
			s.bottom = int(windowRect.bottom)
		}
		s.push(Event{Kind: Move, X: int32(s.left), Y: int32(s.top)})
		s.flushEvents()
	case wmSize:
		s.resizePad()
		var clientArea rect
		if !getClientRect(hwnd, &clientArea) {
			break
		}
		if s.clientRect != clientArea {
			s.clientRect = clientArea
			evt := Bounds{
				Width:  clientArea.right - clientArea.left,
				Height: clientArea.bottom - clientArea.top,
			}
			var windowRect rect
			if getWindowRect(hwnd, &windowRect) {
				s.left = int(windowRect.left)
				s.top = int(windowRect.top)
				s.right = int(windowRect.right)
				s.bottom = int(windowRect.bottom)
				evt.Left = windowRect.left
				evt.Top = windowRect.top
				evt.Right = windowRect.right
				evt.Bottom = windowRect.bottom
			}
			s.push(Event{Kind: Resize, Bounds: evt})
			s.flushEvents()
		}
		postMessage(hwnd, wmPaint, 0, 0)
	case wmSysCommand:
		if wParam == scKeyMenu {
			return 0 // Block menu activation; do not call DefWindowProc here
		}
	case wmMouseMove:
		x := lowWord(lParam)
		y := highWord(lParam)
		s.mouseX = int(x)
		s.mouseY = int(y)
		if !s.lockCursor.active {
			s.push(Event{Kind: MouseMove, X: x, Y: y})
		} else if fg, _, _ := syscall.SyscallN(procGetForegroundWindow.Addr()); fg == s.hwnd && !s.rawInputRegistered {
			// Legacy fallback measures pixel travel from the lock point.
			dx := int(x) - s.lockCursor.x
			dy := int(y) - s.lockCursor.y
			if dx != 0 || dy != 0 {
				s.lockCursor.dx += dx
				s.lockCursor.dy += dy
				s.setCursorPositionRelativeToWindow(s.lockCursor.x, s.lockCursor.y)
			}
		}
	case wmLButtonDown:
		s.legacyMouseButton(lParam, MouseLeft, true)
	case wmLButtonUp:
		s.legacyMouseButton(lParam, MouseLeft, false)
	case wmMButtonDown:
		s.legacyMouseButton(lParam, MouseMiddle, true)
	case wmMButtonUp:
		s.legacyMouseButton(lParam, MouseMiddle, false)
	case wmRButtonDown:
		s.legacyMouseButton(lParam, MouseRight, true)
	case wmRButtonUp:
		s.legacyMouseButton(lParam, MouseRight, false)
	case wmXButtonDown, wmXButtonUp:
		buttonId := int32(0)
		if wParam&0x00010000 != 0 {
			buttonId = MouseX1
		} else if wParam&0x00020000 != 0 {
			buttonId = MouseX2
		}
		down := msg == wmXButtonDown
		s.legacyMouseButton(lParam, buttonId, down)
	case wmMouseWheel, wmMouseHWheel:
		// Wheel messages carry screen coordinates even though mouse moves
		// carry client coordinates. Route the wheel at its actual location.
		pos := point{lowWord(lParam), highWord(lParam)}
		ok, _, _ := syscall.SyscallN(procScreenToClient.Addr(), hwnd, uintptr(unsafe.Pointer(&pos)))
		if ok == 0 {
			pos = point{int32(s.mouseX), int32(s.mouseY)}
		} else if !s.lockCursor.active && (s.mouseX != int(pos.x) || s.mouseY != int(pos.y)) {
			s.mouseX, s.mouseY = int(pos.x), int(pos.y)
			s.push(Event{Kind: MouseMove, X: pos.x, Y: pos.y})
		}
		s.pushWheelMessage(msg, wParam, pos)
		return 0
	case 0x0102: // WM_CHAR, produced by TranslateMessage with the active layout
		for i := 0; i < max(1, int(lParam&0xffff)); i++ {
			s.push(Event{Kind: Text, Button: int32(wParam)})
		}
		return 0
	case wmKeyDown, wmSysKeyDown, wmKeyUp, wmSysKeyUp:
		down := msg == wmKeyDown || msg == wmSysKeyDown
		var buttonId int32
		switch wParam {
		case vkShift:
			scancode := uint32(lParam>>16) & 0xFF
			buttonId = int32(mapVirtualKeyW(scancode, mapvkVscToVkEx))
		case vkControl:
			if lParam&0x01000000 != 0 {
				buttonId = vkRControl
			} else {
				buttonId = vkLControl
			}
		case vkMenu:
			if lParam&0x01000000 != 0 {
				buttonId = vkRMenu
			} else {
				buttonId = vkLMenu
			}
		default:
			buttonId = int32(wParam)
		}
		s.push(Event{Kind: Key, Button: buttonId, Down: down})
	case wmSetCursor:
		if s.activeCursor != 0 && !s.cursorHidden && lowWord(lParam) == 1 {
			syscall.SyscallN(procSetCursor.Addr(), s.activeCursor)
			return 1
		}
		if s.cursorHidden {
			syscall.SyscallN(procSetCursor.Addr(), 0)
			return 1 // TRUE
		}
		return defWindowProc(hwnd, msg, wParam, lParam)
	case uwmSetCursor:
		c := lParam
		if c == 0 {
			c = LoadSharedCursor(wParam)
		}
		if c != 0 {
			s.activeCursor = c
			if s.cursorHidden {
				syscall.SyscallN(procSetCursor.Addr(), 0)
			} else {
				syscall.SyscallN(procSetCursor.Addr(), c)
			}
		}
	case uwmSetTitle:
		s.applyPendingTitle()
		return 0
	case uwmSetCursorVisibility:
		if wParam != 0 {
			if !s.cursorHidden {
				s.cursorHidden = true
				syscall.SyscallN(procSetCursor.Addr(), 0)
				// Hide cursor: bring counter to -1 (hidden)
				for {
					v, _, _ := syscall.SyscallN(procShowCursor.Addr(), 0)
					if int32(v) < 0 {
						break
					}
				}
			}
		} else if s.cursorHidden {
			s.cursorHidden = false
			// Restore cursor visibility: bring counter back to 0 (visible)
			for {
				v, _, _ := syscall.SyscallN(procShowCursor.Addr(), 1)
				if int32(v) >= 0 {
					break
				}
			}
			if c := s.activeCursor; c != 0 {
				syscall.SyscallN(procSetCursor.Addr(), c)
			}
		}
	case uwmSetTitleBarMode:
		s.titleBarMode = int(wParam)
		applyTitleBarMode(hwnd, int(wParam))
		return 0
	case uwmSetFileDrop, wmDropFiles:
		if fileDropWndProc != nil {
			if ret, handled := fileDropWndProc(s, msg, wParam, lParam); handled {
				return ret
			}
		}
	}
	return defWindowProc(hwnd, msg, wParam, lParam)
}

func (s *Window) legacyMouseButton(lParam uintptr, buttonId int32, down bool) {
	if down {
		syscall.SyscallN(procSetCapture.Addr(), s.hwnd)
	} else {
		syscall.SyscallN(procReleaseCapture.Addr())
	}
	s.push(Event{Kind: MouseButton, Button: buttonId, Down: down, X: lowWord(lParam), Y: highWord(lParam)})
}

func mapVirtualKeyW(code uint32, mapType uint32) uint32 {
	v, _, _ := syscall.SyscallN(procMapVirtualKeyW.Addr(), uintptr(code), uintptr(mapType))
	return uint32(v)
}

func applyTitleBarMode(hwnd uintptr, mode int) {
	var darkMode uint32
	switch mode {
	case windowTitleBarModeDark:
		darkMode = 1
	case windowTitleBarModeSystem:
		if userPrefersDarkMode() {
			darkMode = 1
		}
	case windowTitleBarModeLight:
		darkMode = 0
	}
	if hr, _, _ := procDwmSetWindowAttribute.Call(hwnd,
		dwmwaUseImmersiveDarkMode, uintptr(unsafe.Pointer(&darkMode)), 4); hr != 0 {
		procDwmSetWindowAttribute.Call(hwnd,
			dwmwaUseImmersiveDarkModeBefore20, uintptr(unsafe.Pointer(&darkMode)), 4)
	}
	// Force title-bar style redraw (needed for titlebar color change after
	// window creation). NOTE: RedrawWindow() and DwmFlush() did not work here.
	var isActive uint32
	if fg, _, _ := syscall.SyscallN(procGetForegroundWindow.Addr()); fg == hwnd {
		isActive = 1
	} else if act, _, _ := procGetActiveWindow.Call(); act == hwnd {
		isActive = 1
	}
	procSendMessageW.Call(hwnd, wmNcActivate, uintptr(1-uintptr(isActive)), 0)
	procSendMessageW.Call(hwnd, wmNcActivate, uintptr(isActive), 0)
}

func userPrefersDarkMode() bool {
	value := uint32(1)
	valueSize := uint32(4)
	status, _, _ := procRegGetValueW.Call(
		hkeyCurrentUser,
		uintptr(unsafe.Pointer(utf16Ptr("Software\\Microsoft\\Windows\\CurrentVersion\\Themes\\Personalize"))),
		uintptr(unsafe.Pointer(utf16Ptr("AppsUseLightTheme"))),
		rrfRtRegDword, 0,
		uintptr(unsafe.Pointer(&value)),
		uintptr(unsafe.Pointer(&valueSize)),
	)
	if status != 0 {
		return false
	}
	return value == 0
}

// utf16Ptr returns a pointer to a NUL-terminated UTF-16 encoding of s.
func utf16Ptr(s string) *uint16 {
	encoded := utf16.Encode([]rune(s + "\x00"))
	return &encoded[0]
}

func (s *Window) setCursorPositionRelativeToWindow(x, y int) {
	target := point{int32(x), int32(y)}
	if ok, _, _ := syscall.SyscallN(procClientToScreen.Addr(), s.hwnd, uintptr(unsafe.Pointer(&target))); ok == 0 {
		return
	}
	var current point
	if ok, _, _ := syscall.SyscallN(procGetCursorPos.Addr(), uintptr(unsafe.Pointer(&current))); ok != 0 && current == target {
		return
	}
	syscall.SyscallN(procSetCursorPos.Addr(), uintptr(target.x), uintptr(target.y))
}

func (s *Window) enableRawMouse() {
	if s.rawInputRegistered {
		return
	}
	rid := rawInputDevice{
		usUsagePage: 0x01, // Generic desktop controls
		usUsage:     0x02, // Mouse
		// Keep legacy messages enabled for wheel and window input.
		hwndTarget: s.hwnd,
	}
	v, _, _ := syscall.SyscallN(procRegisterRawInputDevices.Addr(), uintptr(unsafe.Pointer(&rid)), 1, unsafe.Sizeof(rid))
	s.rawInputRegistered = v != 0
}

func (s *Window) disableRawMouse() {
	if !s.rawInputRegistered {
		return
	}
	rid := rawInputDevice{
		usUsagePage: 0x01,
		usUsage:     0x02,
		dwFlags:     ridevRemove,
		hwndTarget:  0, // Must be NULL for removal
	}
	syscall.SyscallN(procRegisterRawInputDevices.Addr(), uintptr(unsafe.Pointer(&rid)), 1, unsafe.Sizeof(rid))
	s.rawInputRegistered = false
}

func loadXInputGetState() *windows.LazyProc {
	xinputProcOnce.Do(func() {
		for _, name := range []string{"xinput1_4.dll", "xinput1_3.dll", "xinput9_1_0.dll"} {
			dll := windows.NewLazySystemDLL(name)
			p := dll.NewProc("XInputGetState")
			// Find loads the DLL and resolves the proc, failing if either
			// is unavailable (covers missing DLL and missing export).
			if err := p.Find(); err != nil {
				continue
			}
			xinputGetStateProc = p
			return
		}
	})
	return xinputGetStateProc
}

func ToggleKeys() (caps, num, scroll bool) {
	toggled := func(key uintptr) bool {
		state, _, _ := syscall.SyscallN(procGetKeyState.Addr(), key)
		return state&1 != 0
	}
	return toggled(vkCapital), toggled(vkNumLock), toggled(vkScroll)
}

var className = utf16Ptr("Kaiju Window Class")
var registerClass = sync.OnceValues(func() (uintptr, error) {
	// Request physical client pixels before creating any HWND. A host
	// manifest can already have set the process policy, in which case
	// Windows keeps it and GetDpiForWindow reports the effective DPI.
	if procSetProcessDpiAwarenessContext.Find() == nil {
		const perMonitorAwareV2 = ^uintptr(3) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4)
		procSetProcessDpiAwarenessContext.Call(perMonitorAwareV2)
	}
	hInstance, _, err := procGetModuleHandleW.Call(0)
	if hInstance == 0 {
		return 0, err
	}
	var wc wndClassW
	wc.lpfnWndProc = wndProc
	wc.hInstance = hInstance
	wc.lpszClassName = className
	wc.hCursor, _, _ = procLoadCursorW.Call(0, idcArrow)
	wc.hIcon, _, _ = procLoadIconW.Call(0, 32512) // IDI_APPLICATION
	background := uint32(0x00FFFFFF)
	if userPrefersDarkMode() {
		background = 0x00000000
	}
	wc.hbrBackground, _, _ = procCreateSolidBrush.Call(uintptr(background))

	if atom, _, err := procRegisterClassW.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
		procDeleteObject.Call(wc.hbrBackground)
		return 0, err
	}
	return hInstance, nil
})

// New creates a hidden window. Install the event handler with Show once
// the owner has stored both handles.
func New(name string, clientWidth, clientHeight, x, y int) (*Window, error) {
	return newSurface(name, clientWidth, clientHeight, x, y, wsOverlappedWindow)
}

// NewOffscreen omits the caption so Windows does not force small render
// tiles up to the minimum tracking width of a decorated window.
func NewOffscreen(name string, clientWidth, clientHeight, x, y int) (*Window, error) {
	return newSurface(name, clientWidth, clientHeight, x, y, wsPopup)
}

func newSurface(name string, clientWidth, clientHeight, x, y int, style uintptr) (*Window, error) {
	hInstance, err := registerClass()
	if err != nil {
		return nil, err
	}
	id := nextID.Add(1)
	s := &Window{instance: hInstance, events: make([]Event, 0, 128)}
	creating.Store(id, s)
	defer creating.Delete(id)
	title := utf16Ptr(name)
	clientArea := rect{0, 0, int32(clientWidth), int32(clientHeight)}
	procAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&clientArea)),
		style, 0, 0)
	width := int(clientArea.right - clientArea.left)
	height := int(clientArea.bottom - clientArea.top)
	s.requestedTrackSize = point{int32(width), int32(height)}
	if x < 0 {
		screenWidth, _, _ := procGetSystemMetrics.Call(smCxScreen)
		x = (int(screenWidth) - width) / 2
	}
	if y < 0 {
		screenHeight, _, _ := procGetSystemMetrics.Call(smCyScreen)
		y = (int(screenHeight) - height) / 2
	}
	hwnd, _, err := procCreateWindowExW.Call(
		0,                                  // Optional window styles.
		uintptr(unsafe.Pointer(className)), // Window class
		uintptr(unsafe.Pointer(title)),     // Window text
		style,                              // Window style
		uintptr(int32(x)), uintptr(int32(y)),
		uintptr(int32(width)), uintptr(int32(height)),
		0, // Parent window
		0, // Menu
		hInstance,
		id, // CREATESTRUCTW.lpCreateParams -> WM_NCCREATE
	)

	if hwnd == 0 {
		byHandle.Delete(s.hwnd)
		return nil, err
	}
	// AdjustWindowRectEx uses the system DPI. The selected window may be
	// on a different monitor. Preserve the requested client pixel size.
	if style == wsOverlappedWindow {
		width, height = s.frameSize(clientWidth, clientHeight, style, 0)
		s.requestedTrackSize = point{int32(width), int32(height)}
	}
	var actual rect
	if getWindowRect(hwnd, &actual) && (actual.right-actual.left != int32(width) || actual.bottom-actual.top != int32(height)) {
		procSetWindowPos.Call(hwnd, 0, 0, 0, uintptr(width), uintptr(height), swpNoZOrder|swpNoActivate|swpNoMove)
	}
	// Capture can start before the first resize. Keep a single client
	// rectangle for resize events, pointer containment and ClipCursor.
	if !getClientRect(hwnd, &s.clientRect) {
		s.clientRect = rect{right: int32(clientWidth), bottom: int32(clientHeight)}
	}

	s.CursorStandard()
	return s, nil
}

func (s *Window) Show(handler func(Event)) {
	s.dispatch = handler
	s.initPad()
	s.flushEvents()
	procShowWindow.Call(s.hwnd, swShow)
	var windowRect rect
	if getWindowRect(s.hwnd, &windowRect) {
		if s.left != int(windowRect.left) || s.top != int(windowRect.top) ||
			s.right != int(windowRect.right) || s.bottom != int(windowRect.bottom) {
			s.push(Event{Kind: Resize, Bounds: Bounds{
				Width:  s.clientRect.right - s.clientRect.left,
				Height: s.clientRect.bottom - s.clientRect.top,
				Left:   windowRect.left,
				Top:    windowRect.top,
				Right:  windowRect.right,
				Bottom: windowRect.bottom,
			}})
			s.flushEvents()
		}
	}
}

func (s *Window) Destroy() {
	if s == nil || FromHandle(s.hwnd) != s {
		return
	}
	s.dispatch = nil
	s.closePad()
	s.disableRawMouse()
	if s.lockCursor.active {
		s.UnlockCursor()
	}
	if s.cursorHidden {
		procSendMessageW.Call(s.hwnd, uwmSetCursorVisibility, 0, 0)
	}
	procDestroyWindow.Call(s.hwnd)
	byHandle.Delete(s.hwnd)
	if s.icon != 0 {
		procDestroyIcon.Call(s.icon)
		s.icon = 0
	}
}

func (s *Window) pollGamepad() {
	getState := loadXInputGetState()
	if getState == nil {
		return
	}
	now := time.Now()
	delta := now.Sub(s.gamepadLastPoll).Seconds()
	s.gamepadLastPoll = now
	for i := 0; i < xuserMaxCount; i++ {
		// Throttle XInput queries for disconnected devices.
		if s.gamepadCooldowns[i] > 0 {
			s.gamepadCooldowns[i] -= delta
			continue
		}
		state := &s.gamepadState
		dwResult := dynlib.Call2(getState.Addr(), uintptr(i), uintptr(unsafe.Pointer(state)))
		evt := GamepadState{ID: uint8(i)}
		if dwResult == 0 { // ERROR_SUCCESS
			evt.Connected = true
			evt.Buttons = state.gamepad.wButtons
			evt.LeftTrigger = state.gamepad.bLeftTrigger
			evt.RightTrigger = state.gamepad.bRightTrigger
			evt.ThumbLX = state.gamepad.sThumbLX
			evt.ThumbLY = state.gamepad.sThumbLY
			evt.ThumbRX = state.gamepad.sThumbRX
			evt.ThumbRY = state.gamepad.sThumbRY
			if abs(int(evt.ThumbLX)) < xinputLeftThumbDeadzone &&
				abs(int(evt.ThumbLY)) < xinputLeftThumbDeadzone {
				evt.ThumbLX = 0
				evt.ThumbLY = 0
			}
			if abs(int(evt.ThumbRX)) < xinputRightThumbDeadzone &&
				abs(int(evt.ThumbRY)) < xinputRightThumbDeadzone {
				evt.ThumbRX = 0
				evt.ThumbRY = 0
			}
			if evt.LeftTrigger < xinputTriggerThreshold {
				evt.LeftTrigger = 0
			}
			if evt.RightTrigger < xinputTriggerThreshold {
				evt.RightTrigger = 0
			}
		} else {
			s.gamepadCooldowns[i] = 3.0 // Wait a few seconds
		}
		s.push(Event{Kind: Gamepad, Gamepad: evt})
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func (s *Window) Poll() {
	if s == nil {
		return
	}
	s.pollGamepad()
	var m winMsg
	for {
		r, _, _ := syscall.Syscall6(addrPeekMessageW(), 5,
			uintptr(unsafe.Pointer(&m)), s.hwnd, 0, 0, pmRemove, 0)
		if int32(r) <= 0 {
			break
		}
		syscall.Syscall(addrTranslateMessage(), 1, uintptr(unsafe.Pointer(&m)), 0, 0)
		if m.message == wmInput {
			s.processRawInput(&m)
			// Per the WM_INPUT docs (RIM_INPUT), DefWindowProc must be
			// called so the system can perform cleanup for each raw input
			// message. WM_INPUT is handled inline here and is never
			// DispatchMessage'd, so this has to happen in the pump directly.
			defWindowProc(s.hwnd, uintptr(m.message), m.wParam, m.lParam)
		} else {
			syscall.Syscall(addrDispatchMessageW(), 1, uintptr(unsafe.Pointer(&m)), 0, 0)
		}
	}
	s.pollPad()
	s.confineCursor()
	s.flushMotion()
	s.flushEvents()
}

func (s *Window) confineCursor() {
	// Locked-cursor confinement: clip the cursor to the client rect while
	// the game is foreground so the (hidden) cursor cannot drift out over
	// other applications. Skip empty bounds and release the clip on blur.
	if s.lockCursor.active {
		if fg, _, _ := syscall.SyscallN(procGetForegroundWindow.Addr()); fg == s.hwnd && s.clientRect.right > 0 && s.clientRect.bottom > 0 {
			var origin point
			if ok, _, _ := syscall.SyscallN(procClientToScreen.Addr(), s.hwnd, uintptr(unsafe.Pointer(&origin))); ok != 0 {
				clipRect := rect{origin.x, origin.y, origin.x + s.clientRect.right, origin.y + s.clientRect.bottom}
				syscall.SyscallN(procClipCursor.Addr(), uintptr(unsafe.Pointer(&clipRect)))
				// Legacy moves measure travel from the lock point. Bring a fast
				// flick back into the window if its move events stopped arriving.
				if !s.rawInputRegistered {
					s.setCursorPositionRelativeToWindow(s.lockCursor.x, s.lockCursor.y)
				}
			}
		} else {
			syscall.SyscallN(procClipCursor.Addr(), 0)
		}
	}
}

func (s *Window) flushMotion() {
	lock := &s.lockCursor
	if lock.active && (lock.dx != 0 || lock.dy != 0) {
		s.push(Event{Kind: MouseDelta, X: int32(lock.dx), Y: int32(lock.dy)})
		lock.dx, lock.dy = 0, 0
	}
}

// Absolute RAWMOUSE packets from tablets and remote desktops describe a
// point on a 0..65535 desktop grid. The first sample anchors each gesture.
type rawAbsolutePointer struct {
	valid, virtual bool
	device         uintptr
	width, height  int32
	last           point
}

func (a *rawAbsolutePointer) motion(device uintptr, flags uint16, sample point) point {
	if flags&mouseMoveAbsolute == 0 {
		if sample != (point{}) {
			a.valid = false
		}
		return sample
	}
	virtual := flags&mouseVirtualDesktop != 0
	first := !a.valid || a.device != device || a.virtual != virtual
	if first {
		mx, my := uintptr(smCxScreen), uintptr(smCyScreen)
		if virtual {
			mx, my = smCxVirtualScreen, smCyVirtualScreen
		}
		w, _, _ := procGetSystemMetrics.Call(mx)
		h, _, _ := procGetSystemMetrics.Call(my)
		a.width, a.height = int32(w), int32(h)
		a.valid, a.device, a.virtual = true, device, virtual
	}
	// Convert positions before differencing, so subpixel travel from a
	// sequence of small steps is preserved. The desktop origin cancels.
	p := point{int32(int64(sample.x) * int64(a.width) / 65536), int32(int64(sample.y) * int64(a.height) / 65536)}
	delta := point{p.x - a.last.x, p.y - a.last.y}
	a.last = p
	if first {
		return point{}
	}
	return delta
}

// RAWMOUSE follows RAWINPUTHEADER in the RAWINPUT union. The window keeps
// legacy messages enabled for buttons, wheel and unlocked pointer placement.
type rawMouseInput struct {
	header     rawInputHeader
	flags      uint16
	_          uint16
	buttons    uint32
	rawButtons uint32
	last       point
	extraInfo  uint32
}

func (s *Window) processRawInput(m *winMsg) {
	if !s.lockCursor.active || !s.rawInputRegistered {
		return
	}
	var input rawMouseInput
	size := uint32(unsafe.Sizeof(input))
	got, _, _ := syscall.Syscall6(addrGetRawInputData(), 5, m.lParam, ridInput,
		uintptr(unsafe.Pointer(&input)), uintptr(unsafe.Pointer(&size)), unsafe.Sizeof(input.header), 0)
	if got != unsafe.Sizeof(input) || input.header.dwType != rimTypeMouse {
		return
	}
	delta := s.lockCursor.absolute.motion(input.header.hDevice, input.flags, input.last)
	s.lockCursor.dx += int(delta.x)
	s.lockCursor.dy += int(delta.y)
}

func (s *Window) CursorStandard() { s.postCursorCommand(idcArrow) }
func (s *Window) CursorHand()     { s.postCursorCommand(idcHand) }
func (s *Window) CursorIbeam()    { s.postCursorCommand(idcIbeam) }
func (s *Window) CursorSizeAll()  { s.postCursorCommand(idcSizeAll) }
func (s *Window) CursorSizeNS()   { s.postCursorCommand(idcSizeNs) }
func (s *Window) CursorSizeWE()   { s.postCursorCommand(idcSizeWe) }

func (s *Window) postCursorCommand(resource uintptr) {
	if s != nil {
		postMessage(s.hwnd, uwmSetCursor, resource, 0)
	}
}

func (s *Window) CopyToClipboard(text string) {
	if s == nil {
		return
	}
	if !openClipboardRetry(s.hwnd) {
		return
	}
	defer procCloseClipboard.Call()
	hGlobal := newClipboardText(text)
	if hGlobal == 0 {
		return
	}
	// Skip EmptyClipboard when this window already owns the clipboard.
	// The only format we ever set is CF_UNICODETEXT, so SetClipboardData
	// replaces it in place. EmptyClipboard can block for seconds while
	// clipboard viewers release the previous contents.
	if !clipboardOwnedBy(s.hwnd) {
		if ok, _, _ := procEmptyClipboard.Call(); ok == 0 {
			procGlobalFree.Call(hGlobal)
			return
		}
	}
	if r, _, _ := procSetClipboardData.Call(cfUnicodeText, hGlobal); r == 0 {
		// The clipboard takes ownership only on success.
		procGlobalFree.Call(hGlobal)
	}
}

func clipboardOwnedBy(hwnd uintptr) bool {
	r, _, _ := procGetClipboardOwner.Call()
	return r == hwnd
}

func newClipboardText(text string) uintptr {
	wide := utf16.Encode([]rune(text + "\x00"))
	hGlobal, _, _ := procGlobalAlloc.Call(gmemMoveable, uintptr(len(wide)*2))
	if hGlobal == 0 {
		return 0
	}
	dst, _, _ := procGlobalLock.Call(hGlobal)
	if dst == 0 {
		procGlobalFree.Call(hGlobal)
		return 0
	}
	copy(unsafe.Slice((*uint16)(nativePointer(dst)), len(wide)), wide)
	procGlobalUnlock.Call(hGlobal)
	return hGlobal
}

func openClipboardRetry(hwnd uintptr) bool {
	for attempt := 0; attempt < 10; attempt++ {
		if r, _, _ := procOpenClipboard.Call(uintptr(hwnd)); r != 0 {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

func (s *Window) ClipboardContents() string {
	if s == nil {
		return ""
	}
	if v, _, _ := procIsClipboardFormatAvailable.Call(cfUnicodeText); v == 0 {
		return ""
	}
	if !openClipboardRetry(s.hwnd) {
		return ""
	}
	defer procCloseClipboard.Call()
	hData, _, _ := procGetClipboardData.Call(cfUnicodeText)
	return clipboardText(hData)
}

func clipboardText(hData uintptr) string {
	if hData == 0 {
		return ""
	}
	ptr, _, _ := procGlobalLock.Call(hData)
	if ptr == 0 {
		return ""
	}
	defer procGlobalUnlock.Call(hData)
	size, _, _ := procGlobalSize.Call(hData)
	n := int(size) / 2
	if n <= 0 {
		return ""
	}
	wide := unsafe.Slice((*uint16)(nativePointer(ptr)), n)
	return windows.UTF16ToString(wide)
}

func (s *Window) DPI() int {
	if s == nil {
		return 0
	}
	if procGetDpiForWindow.Find() != nil {
		return 96
	}
	dpi, _, _ := procGetDpiForWindow.Call(s.hwnd)
	return int(dpi)
}

func (s *Window) DotsPerMillimeter() float64 {
	return float64(s.DPI()) / 25.4
}

func (s *Window) MonitorCount() int {
	return enumMonitorResolutions(nil)
}

func (s *Window) MonitorResolutions() []MonitorResolution {
	count := enumMonitorResolutions(nil)
	if count <= 0 {
		return nil
	}
	native := make([]MonitorResolution, count)
	found := enumMonitorResolutions(native)
	if found > len(native) {
		native = make([]MonitorResolution, found)
		found = enumMonitorResolutions(native)
	}
	found = min(found, len(native))
	return native[:found]
}

func (s *Window) ScreenSizeMM() (int, int, error) {
	if s == nil {
		return 0, 0, errors.New("no window handle")
	}
	hdc, _, _ := procGetDC.Call(s.hwnd)
	if hdc == 0 {
		return -1, -1, errors.New("failed to get the device context for HWND")
	}
	width, _, _ := procGetDeviceCaps.Call(hdc, horzSize)
	height, _, _ := procGetDeviceCaps.Call(hdc, vertSize)

	procReleaseDC.Call(s.hwnd, hdc)
	return int(width), int(height), nil
}

func (s *Window) Focus() {
	if s != nil {
		procBringWindowToTop.Call(s.hwnd)
		procSetFocus.Call(s.hwnd)
	}
}

func (s *Window) Position() (x, y int) {
	if s == nil {
		return -1, -1
	}
	var wp windowPlacement
	wp.length = uint32(unsafe.Sizeof(wp))
	if v, _, _ := procGetWindowPlacement.Call(s.hwnd, uintptr(unsafe.Pointer(&wp))); v != 0 {
		return int(wp.rcNormalPosition.left), int(wp.rcNormalPosition.top)
	}
	return -1, -1
}

func (s *Window) SetPosition(x, y int) {
	if s != nil {
		procSetWindowPos.Call(s.hwnd, 0,
			uintptr(int32(x)), uintptr(int32(y)), 0, 0,
			swpNoSize|swpNoZOrder)
	}
}

func (s *Window) frameSize(width, height int, style, exStyle uintptr) (int, int) {
	r := rect{right: int32(width), bottom: int32(height)}
	if procAdjustWindowRectExForDpi.Find() == nil {
		if ok, _, _ := procAdjustWindowRectExForDpi.Call(uintptr(unsafe.Pointer(&r)), style, 0, exStyle, uintptr(s.DPI())); ok != 0 {
			return int(r.right - r.left), int(r.bottom - r.top)
		}
	}
	procAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&r)), style, 0, exStyle)
	return int(r.right - r.left), int(r.bottom - r.top)
}

// PlaceScaledClient positions a still-hidden window once its monitor and DPI
// are known. Fit the entire frame, including the caption, in the work area.
func (s *Window) PlaceScaledClient(width, height, x, y int) {
	monitor, _, _ := procMonitorFromWindow.Call(s.hwnd, monitorDefaultToNearest)
	var info monitorInfo
	info.cbSize = uint32(unsafe.Sizeof(info))
	if ok, _, _ := procGetMonitorInfoW.Call(monitor, uintptr(unsafe.Pointer(&info))); ok != 0 {
		width, height = s.frameSize(width, height, wsOverlappedWindow, 0)
		r := info.rcWork
		width = min(width, int(r.right-r.left))
		height = min(height, int(r.bottom-r.top))
		if x < 0 || x < int(r.left) || x+width > int(r.right) {
			x = int(r.left) + (int(r.right-r.left)-width)/2
		}
		if y < 0 || y < int(r.top) || y+height > int(r.bottom) {
			y = int(r.top) + (int(r.bottom-r.top)-height)/2
		}
	} else {
		s.SetSize(width, height)
		return
	}
	s.SetFrame(Bounds{Left: int32(x), Top: int32(y), Right: int32(x + width), Bottom: int32(y + height)})
}

func (s *Window) SetFrame(b Bounds) {
	width, height := b.Right-b.Left, b.Bottom-b.Top
	s.requestedTrackSize = point{width, height}
	procSetWindowPos.Call(s.hwnd, 0, uintptr(b.Left), uintptr(b.Top), uintptr(width), uintptr(height), swpNoZOrder|swpNoActivate)
}

func (s *Window) SetSize(width, height int) {
	if s != nil {
		// SetWindowPos takes the outer frame. Window dimensions and resize
		// events are expressed in client pixels, including on scaled monitors.
		var outer, client rect
		if getWindowRect(s.hwnd, &outer) && getClientRect(s.hwnd, &client) {
			width += int((outer.right - outer.left) - (client.right - client.left))
			height += int((outer.bottom - outer.top) - (client.bottom - client.top))
		}
		s.requestedTrackSize = point{int32(width), int32(height)}
		procSetWindowPos.Call(s.hwnd, 0, 0, 0, uintptr(int32(width)), uintptr(int32(height)), swpNoMove|swpNoZOrder)
	}
}

func (s *Window) RemoveBorder() {
	if s != nil {
		style := getWindowLongW(s.hwnd, gwlStyle)
		style &^= wsCaption | wsThickFrame | wsMinimizeBox | wsMaximizeBox | wsSysMenu
		setWindowLongW(s.hwnd, gwlStyle, style)
	}
}

func (s *Window) AddBorder() {
	if s != nil {
		style := getWindowLongW(s.hwnd, gwlStyle)
		style |= wsCaption | wsThickFrame | wsMinimizeBox | wsMaximizeBox | wsSysMenu
		setWindowLongW(s.hwnd, gwlStyle, style)
	}
}

func (s *Window) ShowCursor() {
	if s != nil {
		postMessage(s.hwnd, uwmSetCursorVisibility, 0, 0) // FALSE
	}
}

func (s *Window) HideCursor() {
	if s != nil {
		postMessage(s.hwnd, uwmSetCursorVisibility, 1, 0) // TRUE
	}
}

func (s *Window) LockCursor(x, y int) {
	if s == nil {
		return
	}
	s.lockCursor.x = x
	s.lockCursor.y = y
	s.lockCursor.dx = 0
	s.lockCursor.dy = 0
	s.lockCursor.absolute = rawAbsolutePointer{}
	s.lockCursor.active = true
	// Confine immediately so a fast click cannot escape before the next poll.
	// Only the legacy fallback warps. A raw warp can itself generate motion.
	s.confineCursor()
}

func (s *Window) UnlockCursor() {
	if s != nil {
		s.lockCursor.active = false
		syscall.SyscallN(procClipCursor.Addr(), 0)
	}
}

func (s *Window) SetFullscreen() {
	if s == nil {
		return
	}
	s.savedState.style = getWindowLongW(s.hwnd, gwlStyle)
	s.savedState.exStyle = getWindowLongW(s.hwnd, gwlExStyle)
	getWindowRect(s.hwnd, &s.savedState.rect)
	var monitorInfo monitorInfo
	monitorInfo.cbSize = uint32(unsafe.Sizeof(monitorInfo))
	hMonitor, _, _ := procMonitorFromWindow.Call(s.hwnd, monitorDefaultToNearest)
	procGetMonitorInfoW.Call(hMonitor, uintptr(unsafe.Pointer(&monitorInfo)))
	setWindowLongW(s.hwnd, gwlStyle,
		s.savedState.style&^uint32(wsCaption|wsThickFrame))
	setWindowLongW(s.hwnd, gwlExStyle,
		s.savedState.exStyle&^uint32(wsExDlgModalFrame|wsExWindowEdge|wsExClientEdge|wsExStaticEdge))
	procSetWindowPos.Call(s.hwnd, 0,
		uintptr(monitorInfo.rcMonitor.left),
		uintptr(monitorInfo.rcMonitor.top),
		uintptr(monitorInfo.rcMonitor.right-monitorInfo.rcMonitor.left),
		uintptr(monitorInfo.rcMonitor.bottom-monitorInfo.rcMonitor.top),
		swpNoZOrder|swpNoActivate|swpFrameChanged)
}

func (s *Window) SetWindowed(width, height int) {
	if s == nil {
		return
	}
	if s.savedState.style == 0 {
		s.savedState.style = getWindowLongW(s.hwnd, gwlStyle)
		getWindowRect(s.hwnd, &s.savedState.rect)
		s.savedState.exStyle = getWindowLongW(s.hwnd, gwlExStyle)
	}
	setWindowLongW(s.hwnd, gwlStyle, s.savedState.style)
	setWindowLongW(s.hwnd, gwlExStyle, s.savedState.exStyle)
	if width <= 0 || height <= 0 {
		procSetWindowPos.Call(s.hwnd, 0,
			uintptr(s.savedState.rect.left),
			uintptr(s.savedState.rect.top),
			uintptr(s.savedState.rect.right-s.savedState.rect.left),
			uintptr(s.savedState.rect.bottom-s.savedState.rect.top),
			swpNoZOrder|swpNoActivate|swpFrameChanged)
	} else {
		width, height = s.frameSize(width, height, uintptr(s.savedState.style), uintptr(s.savedState.exStyle))
		procSetWindowPos.Call(s.hwnd, 0,
			uintptr(s.savedState.rect.left),
			uintptr(s.savedState.rect.top),
			uintptr(int32(width)), uintptr(int32(height)),
			swpNoZOrder|swpNoActivate|swpFrameChanged)
	}
}

func (s *Window) EnableRawMouse() {
	if s != nil {
		s.enableRawMouse()
	}
}

func (s *Window) DisableRawMouse() {
	if s != nil {
		s.disableRawMouse()
	}
}

func (s *Window) onOwnerThread() bool {
	owner, _, _ := procGetWindowThreadProcessId.Call(s.hwnd, 0)
	return owner == uintptr(windows.GetCurrentThreadId())
}

// A posted message carries only a signal. The latest title stays in Go
// memory even if several updates arrive before the next poll.
func (s *Window) SetTitle(title string) {
	if s == nil {
		return
	}
	s.titleMu.Lock()
	s.pendingTitle = utf16.Encode([]rune(title + "\x00"))
	s.titleMu.Unlock()
	if s.onOwnerThread() {
		s.applyPendingTitle()
	} else {
		postMessage(s.hwnd, uwmSetTitle, 0, 0)
	}
}

func (s *Window) applyPendingTitle() {
	s.titleMu.Lock()
	title := s.pendingTitle
	s.pendingTitle = nil
	s.titleMu.Unlock()
	if len(title) > 0 {
		procSetWindowTextW.Call(s.hwnd, uintptr(unsafe.Pointer(&title[0])))
		runtime.KeepAlive(title)
	}
}

func (s *Window) SetTitleBarMode(mode int) {
	if s == nil {
		return
	}
	if s.onOwnerThread() {
		s.titleBarMode = mode
		applyTitleBarMode(s.hwnd, mode)
	} else {
		postMessage(s.hwnd, uwmSetTitleBarMode, uintptr(mode), 0)
	}
}

func (s *Window) SetCursorPosition(x, y int) {
	if s != nil {
		s.setCursorPositionRelativeToWindow(x, y)
	}
}

// Keep the opposite edge or corner anchored (WMSZ_LEFT through WMSZ_BOTTOMRIGHT).
func constrainClient(r *rect, edge uintptr, dx, dy, a, b int32) {
	if edge == 3 || edge == 6 {
		h := max(1, r.bottom-r.top-dy)
		r.right = r.left + dx + max(1, int32((int64(h)*int64(a)+int64(b)/2)/int64(b)))
	} else {
		w := max(1, r.right-r.left-dx)
		h := dy + max(1, int32((int64(w)*int64(b)+int64(a)/2)/int64(a)))
		if edge == 4 || edge == 5 {
			r.top = r.bottom - h
		} else {
			r.bottom = r.top + h
		}
	}
}

func (s *Window) Maximized() bool {
	const wsMaximize = 0x01000000
	return getWindowLongW(s.hwnd, gwlStyle)&wsMaximize != 0
}

func (s *Window) DisplayLimits() (mw, mh, ww, wh int) {
	var info monitorInfo
	info.cbSize = uint32(unsafe.Sizeof(info))
	m, _, _ := procMonitorFromWindow.Call(s.hwnd, monitorDefaultToNearest)
	if ok, _, _ := procGetMonitorInfoW.Call(m, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return
	}
	dx, dy := s.frameSize(0, 0, wsOverlappedWindow, 0)
	r, a := info.rcMonitor, info.rcWork
	return int(r.right - r.left), int(r.bottom - r.top), int(a.right-a.left) - dx, int(a.bottom-a.top) - dy
}
