//go:build !android

package windowing

import (
	"fmt"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/unix"
	"kaijuengine.com/platform/dynlib"
)

// The core protocol descriptors are exported by libwayland-client. Extension
// requests are normally inline C wrappers generated from protocol XML. Use the
// array ABI instead of varargs. All supported desktop Linux targets are LP64.
type wlInterface struct {
	name                  uintptr
	version, requestCount int32
	requests              uintptr
	eventCount            int32
	events                uintptr
}
type wlMessage struct{ name, signature, types uintptr }

var waylandAPI = map[string]uintptr{}
var wlInterfaces = map[string]uintptr{}

var loadWayland = sync.OnceValue(func() error {
	for name, symbols := range map[string]string{
		"libwayland-client.so.0": `wl_display_connect wl_display_disconnect wl_display_get_fd
 wl_display_prepare_read wl_display_read_events wl_display_cancel_read wl_display_dispatch_pending
 wl_display_flush wl_display_get_error wl_proxy_marshal_array_flags wl_proxy_add_dispatcher
 wl_proxy_get_version wl_proxy_destroy`,
		"libxkbcommon.so.0": `xkb_context_new xkb_context_unref xkb_keymap_new_from_string xkb_keymap_unref
 xkb_state_new xkb_state_unref xkb_state_update_mask xkb_state_key_get_layout xkb_keymap_key_get_syms_by_level
 xkb_state_key_get_one_sym xkb_state_mod_name_is_active xkb_state_led_name_is_active`,
	} {
		lib, err := dynlib.Open(name)
		if err != nil {
			return err
		}
		for _, sym := range strings.Fields(symbols) {
			p, err := lib.Lookup(sym)
			if err != nil {
				return err
			}
			waylandAPI[sym] = p
		}
		if name == "libwayland-client.so.0" {
			for _, kind := range strings.Fields(`wl_registry wl_callback wl_compositor wl_surface wl_seat wl_pointer wl_keyboard wl_touch wl_output wl_shm wl_shm_pool wl_buffer wl_data_device_manager wl_data_device wl_data_source wl_data_offer`) {
				p, err := lib.Lookup(kind + "_interface")
				if err != nil {
					return err
				}
				wlInterfaces[kind] = p
			}
		}
	}
	if lib, err := dynlib.Open("libwayland-cursor.so.0"); err == nil {
		for _, sym := range strings.Fields("wl_cursor_theme_load wl_cursor_theme_destroy wl_cursor_theme_get_cursor wl_cursor_image_get_buffer") {
			p, err := lib.Lookup(sym)
			if err != nil {
				return err
			}
			waylandAPI[sym] = p
		}
	}
	return wlExtensions()
})

// libwayland keeps these pointers for the life of the proxies. Store the
// immutable metadata in one native allocation, never in the Go heap.
func wlExtensions() error {
	mem, err := unix.Mmap(-1, 0, 16384, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_PRIVATE|unix.MAP_ANON)
	if err != nil {
		return err
	}
	buf := mem
	alloc := func(n int) uintptr { p := uintptr(unsafe.Pointer(&buf[0])); buf = buf[(n+7)&^7:]; return p }
	str := func(s string) uintptr { copy(buf, s); return alloc(len(s) + 1) }
	// No extension event below constructs a new object. Constructors pass
	// the new interface explicitly to wl_proxy_marshal_array_flags.
	types := alloc(8 * 8)
	messages := func(list string) (uintptr, int32) {
		entries := strings.Fields(list)
		if len(entries) == 0 {
			return 0, 0
		}
		ptr := alloc(len(entries) * int(unsafe.Sizeof(wlMessage{})))
		m := unsafe.Slice((*wlMessage)(nativePointer(ptr)), len(entries))
		for i, e := range entries {
			name, sig, _ := strings.Cut(e, ":")
			m[i] = wlMessage{str(name), str(sig), types}
		}
		return ptr, int32(len(entries))
	}
	// Version 1 of each extension. Entries are in wire opcode order.
	define := func(name, requests, events string) {
		p := alloc(int(unsafe.Sizeof(wlInterface{})))
		v := (*wlInterface)(nativePointer(p))
		v.name = str(name)
		v.version = 1
		v.requests, v.requestCount = messages(requests)
		v.events, v.eventCount = messages(events)
		wlInterfaces[name] = p
	}
	define("xdg_wm_base", "destroy create_positioner:n get_xdg_surface:no pong:u", "ping:u")
	define("xdg_surface", "destroy get_toplevel:n get_popup:n?oo set_window_geometry:iiii ack_configure:u", "configure:u")
	define("xdg_toplevel", "destroy set_parent:?o set_title:s set_app_id:s show_window_menu:ouii move:ou resize:ouu set_max_size:ii set_min_size:ii set_maximized unset_maximized set_fullscreen:?o unset_fullscreen set_minimized", "configure:iia close")
	define("wp_viewporter", "destroy get_viewport:no", "")
	define("wp_viewport", "destroy set_source:ffff set_destination:ii", "")
	define("wp_fractional_scale_manager_v1", "destroy get_fractional_scale:no", "")
	define("wp_fractional_scale_v1", "destroy", "preferred_scale:u")
	define("zxdg_output_manager_v1", "destroy get_xdg_output:no", "")
	define("zxdg_output_v1", "destroy", "logical_position:ii logical_size:ii done")
	define("zxdg_decoration_manager_v1", "destroy get_toplevel_decoration:no", "")
	define("zxdg_toplevel_decoration_v1", "destroy set_mode:u unset_mode", "configure:u")
	define("zwp_relative_pointer_manager_v1", "destroy get_relative_pointer:no", "")
	define("zwp_relative_pointer_v1", "destroy", "relative_motion:uuffff")
	define("zwp_pointer_constraints_v1", "destroy lock_pointer:noo?ou confine_pointer:noo?ou", "")
	define("zwp_locked_pointer_v1", "destroy set_cursor_position_hint:ff set_region:?o", "locked unlocked")
	define("zwp_confined_pointer_v1", "destroy set_region:?o", "confined unconfined")
	define("zwp_pointer_gestures_v1", "get_swipe_gesture:no get_pinch_gesture:no", "")
	define("zwp_pointer_gesture_pinch_v1", "destroy", "begin:uuou update:uffff end:uui")
	define("wp_cursor_shape_manager_v1", "destroy get_pointer:no get_tablet_tool_v2:no", "")
	define("wp_cursor_shape_device_v1", "destroy set_shape:uu", "")
	define("wp_pointer_warp_v1", "destroy warp_pointer:ooffu", "")
	define("xdg_activation_v1", "destroy get_activation_token:n activate:so", "")
	define("xdg_activation_token_v1", "set_serial:uo set_app_id:s set_surface:o commit destroy", "done:s")
	define("xdg_toplevel_icon_manager_v1", "destroy create_icon:n set_icon:o?o", "icon_size:i done")
	define("xdg_toplevel_icon_v1", "destroy set_name:s add_buffer:oi", "")
	return unix.Mprotect(mem, unix.PROT_READ)
}

//go:linkname wlDispatcher kaijuWaylandDispatch
var wlDispatcher byte

type wlFrame struct {
	target  uintptr
	opcode  uint32
	message *wlMessage
	args    *uintptr
}

type wlEvent struct {
	target uintptr
	name   string
	args   [8]uintptr
	text   string
	states []uint32
}

var wlOwners sync.Map // native proxy -> owning connection, never stored in C

// dispatchWayland runs synchronously during dispatch_pending. Copy borrowed
// strings and arrays before libwayland releases them. Run user callbacks only
// after dispatch returns, so callbacks may even destroy the window.
func dispatchWayland(frame unsafe.Pointer) {
	f := (*wlFrame)(frame)
	owner, ok := wlOwners.Load(f.target)
	if !ok {
		return
	}
	wl := owner.(*waylandWindow)
	e := wlEvent{target: f.target, name: dynlib.String(nativePointer(f.message.name))}
	sig := dynlib.String(nativePointer(f.message.signature))
	i := 0
	for _, c := range sig {
		if c == '?' || c >= '0' && c <= '9' {
			continue
		}
		a := *(*uintptr)(unsafe.Add(unsafe.Pointer(f.args), 8*i))
		switch c {
		case 's':
			e.text = dynlib.String(nativePointer(a))
		case 'a':
			arr := (*struct{ size, alloc, data uintptr })(nativePointer(a))
			if arr != nil && arr.size > 0 {
				e.states = append([]uint32(nil), unsafe.Slice((*uint32)(nativePointer(arr.data)), arr.size/4)...)
			}
		case 'n':
			// wl_data_device.data_offer is immediately followed by MIME events.
			wl.listen(a)
		case 'o':
		default:
			a = uintptr(uint32(a))
		}
		e.args[i] = a
		i++
	}
	wl.events = append(wl.events, e)
}

func (wl *waylandWindow) listen(p uintptr) uintptr {
	if p == 0 {
		return 0
	}
	wlOwners.Store(p, wl)
	wl.proxies[p] = true
	rc := dynlib.Call4(waylandAPI["wl_proxy_add_dispatcher"], p, uintptr(unsafe.Pointer(&wlDispatcher)), reflect.ValueOf(dispatchWayland).Pointer(), 0)
	if int32(rc) < 0 {
		wl.err = fmt.Errorf("wayland: adding dispatcher failed")
	}
	return p
}

func wlVersion(p uintptr) uintptr {
	return uintptr(uint32(dynlib.Call1(waylandAPI["wl_proxy_get_version"], p)))
}

func wlMarshal(p, op, iface, version, flags uintptr, args []uintptr) uintptr {
	return dynlib.Call6(waylandAPI["wl_proxy_marshal_array_flags"], p, op, iface, version, flags, uintptr(unsafe.Pointer(unsafe.SliceData(args))))
}

//go:uintptrescapes
func wlSend(p, op uintptr, args ...uintptr) {
	if p != 0 {
		wlMarshal(p, op, 0, wlVersion(p), 0, args)
	}
}

func wlString(p, op uintptr, text string) {
	if p == 0 {
		return
	}
	buf := append([]byte(text), 0)
	wlSend(p, op, uintptr(unsafe.Pointer(&buf[0])))
	runtime.KeepAlive(buf)
}

func (wl *waylandWindow) makeProxy(parent, op uintptr, kind string, args ...uintptr) uintptr {
	if parent == 0 {
		return 0
	}
	iface := wlInterfaces[kind]
	v := min(wlVersion(parent), uintptr((*wlInterface)(nativePointer(iface)).version))
	p := wlMarshal(parent, op, iface, v, 0, append([]uintptr{0}, args...))
	if p == 0 {
		wl.err = fmt.Errorf("wayland: cannot create %s", kind)
	}
	return wl.listen(p)
}

func (wl *waylandWindow) forget(p uintptr) {
	delete(wl.proxies, p)
	wlOwners.Delete(p)
}

func (wl *waylandWindow) release(p uintptr, opcode int) {
	if p == 0 || !wl.proxies[p] {
		return
	}
	wl.forget(p)
	if opcode < 0 {
		dynlib.Call1(waylandAPI["wl_proxy_destroy"], p)
	} else {
		wlMarshal(p, uintptr(opcode), 0, wlVersion(p), 1, nil)
	}
}
