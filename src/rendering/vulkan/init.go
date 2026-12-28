/******************************************************************************/
/* init.go                                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package vulkan

import (
	"fmt"
	"sync"
	"sync/atomic"
	"unsafe"

	"kaijuengine.com/platform/dynlib"
)

type commandKind uint8

const (
	global commandKind = iota
	core
	optional
	rayQuery
	rayCompaction
	rayPipeline
)

type dispatch [commandCount]uintptr

func (d *dispatch) required(i int) uintptr {
	if d == nil || d[i] == 0 {
		panic("vulkan: " + commands[i].name + " unavailable")
	}
	return d[i]
}

type resolver func(Instance, string) uintptr

var (
	loaderMu       sync.Mutex
	resolve        resolver
	defaultAddress uintptr
	globals        atomic.Pointer[dispatch]
	bindings       sync.Map // dispatchable handle -> binding
)

type binding struct {
	table  *dispatch
	device Device
	pool   CommandPool
}

func bind(handle any, table *dispatch, device Device, pool CommandPool) {
	bindings.Store(handle, binding{table, device, pool})
}

// Before Init, result-returning commands report an unavailable function
// just as they do when a driver lacks an extension.
var unavailable dispatch

func globalDispatch() *dispatch {
	if table := globals.Load(); table != nil {
		return table
	}
	return &unavailable
}

func dispatchFor(handle any) *dispatch {
	if b, ok := bindings.Load(handle); ok {
		return b.(binding).table
	}
	return globalDispatch()
}

// Destroying a pool implicitly frees all command buffers allocated from it.
// A device similarly owns its queues. Never invalidate another window's table.
func release(table *dispatch, device Device, pool CommandPool) {
	bindings.Range(func(k, v any) bool {
		b := v.(binding)
		if b.table == table && (device == nil || b.device == device) && (pool == NullCommandPool || b.pool == pool) {
			bindings.Delete(k)
		}
		return true
	})
}

func setAddress(addr uintptr) {
	globals.Store(nil)
	resolve = nil
	if addr != 0 {
		resolve = func(instance Instance, name string) uintptr {
			return dynlib.Call2(addr, uintptr(instance), uintptr(unsafe.Pointer(stringPtr(&name))))
		}
	}
}

// SetGetInstanceProcAddr supplies the loader before Init. Passing nil clears it.
func SetGetInstanceProcAddr(addr unsafe.Pointer) {
	loaderMu.Lock()
	defer loaderMu.Unlock()
	setAddress(uintptr(addr))
}

func setDefault() error {
	if defaultAddress == 0 {
		l, err := openLoader()
		if err != nil {
			return fmt.Errorf("vulkan: %w", err)
		}
		addr, err := l.Lookup("vkGetInstanceProcAddr")
		if err != nil {
			l.Close()
			return fmt.Errorf("vulkan: %w", err)
		}
		// All procedure addresses remain valid for the lifetime of the process.
		defaultAddress = addr
	}
	setAddress(defaultAddress)
	return nil
}

func SetDefaultGetInstanceProcAddr() error {
	loaderMu.Lock()
	defer loaderMu.Unlock()
	return setDefault()
}

// Init loads just the global commands. No loader is needed to import rendering.
func Init() error {
	loaderMu.Lock()
	defer loaderMu.Unlock()
	if globals.Load() != nil {
		return nil
	}
	if resolve == nil {
		if err := setDefault(); err != nil {
			return err
		}
	}
	var table dispatch
	for i, cmd := range commands {
		if cmd.kind != global {
			continue
		}
		table[i] = resolve(nil, cmd.name)
		if table[i] == 0 {
			return fmt.Errorf("vulkan: missing global command %s", cmd.name)
		}
	}
	for _, i := range []int{vkActivateMoltenVKLicenseMVK, vkActivateMoltenVKLicensesMVK} {
		table[i] = resolve(nil, commands[i].name)
	}
	globals.Store(&table)
	return nil
}

// InitInstance resolves a separate immutable table for each instance. Global
// commands must be retained from the null-instance pass on some loaders.
func InitInstance(instance Instance) error {
	return InitInstanceWithRayQueries(instance, false)
}

// InitInstanceWithRayQueries looks up additional optional entry points only
// for instances created with ray queries requested.
func InitInstanceWithRayQueries(instance Instance, requested bool) error {
	return InitInstanceWithRayTracing(instance, requested, false)
}

// InitInstanceWithRayTracing keeps optional pipeline entry points out of
// both the raster and the query-only dispatch tables.
func InitInstanceWithRayTracing(instance Instance, requested, pipeline bool) error {
	loaderMu.Lock()
	defer loaderMu.Unlock()
	base := globals.Load()
	if base == nil || instance == nil {
		return fmt.Errorf("vulkan: Init and a valid instance are required")
	}
	if _, ok := bindings.Load(instance); ok {
		return nil
	}
	table := *base
	for i, cmd := range commands {
		if cmd.kind == global || (!requested && (cmd.kind == rayQuery || cmd.kind == rayCompaction)) ||
			(cmd.kind == rayPipeline && !(requested && pipeline)) {
			continue
		}
		table[i] = resolve(instance, cmd.name)
		if table[i] == 0 && cmd.kind == core {
			return fmt.Errorf("vulkan: missing instance command %s", cmd.name)
		}
	}
	bind(instance, &table, nil, NullCommandPool)
	return nil
}

// An initialization failure may leave no published dispatch table.
func destroyProc(instance Instance) uintptr {
	loaderMu.Lock()
	defer loaderMu.Unlock()
	if resolve == nil {
		return 0
	}
	return resolve(instance, "vkDestroyInstance")
}
