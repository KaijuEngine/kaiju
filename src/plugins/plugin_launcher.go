/******************************************************************************/
/* plugin_launcher.go                                                         */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package plugins

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"unsafe"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/lua"
	"kaijuengine.com/platform/profiler/tracing"
)

type jsLogType = int

const (
	jsLogTypeDebug = jsLogType(iota)
	jsLogTypeWarn
	jsLogTypeError
)

const (
	plugins            = "plugins"
	globalCleanupPtrFn = "__kaiju_engine_cleanup_go_ptr__"
	goPtrField         = "_goPtr"
)

type LuaVM struct {
	PluginPath string
	runtime    *lua.State
	pinner     runtime.Pinner
	pointers   map[unsafe.Pointer]reflect.Value
	sandbox    *os.Root
}

func (vm *LuaVM) Close() {
	if vm == nil {
		return
	}
	if vm.runtime != nil {
		vm.runtime.Close()
		vm.runtime = nil
	}
	vm.pinner.Unpin()
	vm.pointers = nil
	if vm.sandbox != nil {
		vm.sandbox.Close()
		vm.sandbox = nil
	}
}

func (vm *LuaVM) InvokeGlobalFunction(name string) {
	// TODO:  Support arguments...
	lua.GetGlobal(vm.runtime, lua.StringToBytes(name))
	if lua.IsFunction(vm.runtime, -1) {
		if err := protectedCall(vm.runtime, 0, 0); err != nil {
			slog.Error("failed to invoke lua function", "function", name, "error", err)
		}
	} else {
		lua.Pop(vm.runtime, 1)
	}
}

func (vm *LuaVM) DoStringNamed(code, name string) error {
	if err := loadText(vm.runtime, code, name); err != nil {
		return err
	}
	if err := protectedCall(vm.runtime, 0, lua.LUA_MULTRET); err != nil {
		return fmt.Errorf("failed to execute %s: %w", name, err)
	}
	return nil
}

func (vm *LuaVM) SetGlobalGoFunction(name string, fn lua.CFunction) {
	pushGoFunction(vm.runtime, fn)
	lua.SetGlobal(vm.runtime, lua.StringToBytes(name))
}

func NewScriptVM(adb assets.Database, root string) (*LuaVM, error) {
	defer tracing.NewRegion("plugins.NewScriptVM").End()
	vm := &LuaVM{
		PluginPath: root,
		runtime:    lua.LuaL_NewState(),
		pointers:   make(map[unsafe.Pointer]reflect.Value),
	}
	if vm.runtime == nil {
		return nil, errors.New("failed to create Lua state")
	}
	if err := vm.initialize(adb, root); err != nil {
		vm.Close()
		return nil, err
	}
	return vm, nil
}

func (vm *LuaVM) initialize(adb assets.Database, root string) error {
	lua.OpenLibs(vm.runtime)
	if root != "" {
		sandbox, err := os.OpenRoot(root)
		if err != nil {
			return err
		}
		vm.sandbox = sandbox
	}
	if err := vm.setupPrerequisites(adb); err != nil {
		return err
	}
	if vm.sandbox != nil {
		if err := vm.setupRequire(); err != nil {
			return err
		}
	}
	for _, name := range []string{"os", "io", "debug", "package", "load", "loadstring", "dofile"} {
		lua.PushNil(vm.runtime)
		lua.SetGlobal(vm.runtime, lua.StringToBytes(name))
	}
	for _, t := range reflectedTypes() {
		reflectStructToLua(t, vm)
	}
	return nil
}

func loadText(L *lua.State, code, name string) error {
	status := lua.LuaL_LoadBufferX(L, unsafe.StringData(code), uint64(len(code)), lua.StringToBytes(name), lua.StringToBytes("t"))
	if status != lua.LUA_OK {
		defer lua.Pop(L, 1)
		return fmt.Errorf("failed to load %s: %s", name, lua.ToGoString(L, -1))
	}
	return nil
}

func protectedCall(L *lua.State, args, results int) error {
	if lua.PCall(L, args, results, 0) == lua.LUA_OK {
		return nil
	}
	defer lua.Pop(L, 1)
	return errors.New(lua.ToGoString(L, -1))
}

func raiseError(L *lua.State, message string) int {
	lua.PushGoString(L, message)
	return lua.Error(L)
}

func argError(L *lua.State, idx int, message string) int {
	return raiseError(L, fmt.Sprintf("bad argument #%d: %s", idx, message))
}

func pushGoFunction(L *lua.State, fn lua.CFunction) {
	// A closure with an upvalue roots this particular Go function and its captures.
	lua.PushNil(L)
	lua.PushCClosure(L, func(thread *lua.State) int {
		defer func() {
			if r := recover(); r != nil {
				if _, ok := r.(*lua.LuaError); ok {
					panic(r)
				}
				raiseError(thread, fmt.Sprint(r))
			}
		}()
		return fn(thread)
	}, 1)
}

func (vm *LuaVM) pushPointer(L *lua.State, v reflect.Value) {
	ptr := v.UnsafePointer()
	if _, ok := vm.pointers[ptr]; !ok {
		vm.pinner.Pin(v.Interface())
		vm.pointers[ptr] = v
	}
	lua.PushLightUserdata(L, ptr)
}

func reflectStructToLua(t reflect.Type, vm *LuaVM) {
	defer tracing.NewRegion("plugins.reflectStructToLua").End()
	name := reflectedTypeName(t)
	lua.NewTable(vm.runtime, 0, 0)
	pushGoFunction(vm.runtime, func(state *lua.State) int {
		to := reflect.Value{}
		if lua.GetTop(state) == 1 && lua.Type(state, 1) == lua.LUA_TLIGHTUSERDATA {
			ptr := vm.pointers[lua.ToUserdata(state, 1)]
			if !ptr.IsValid() {
				return argError(state, 1, "expected pinned Go pointer")
			}
			to = ptr
		} else {
			to = reflect.New(t)
			if errArg, err := vm.fillConstructorArgs(state, to.Elem(), 1, lua.GetTop(state)); err != nil {
				return argError(state, errArg, err.Error())
			}
		}
		lua.GetGlobal(state, lua.StringToBytes("create_obj"))
		if !lua.IsFunction(state, -1) {
			return raiseError(state, "missing create_obj prerequisite")
		}
		lua.GetGlobal(state, lua.StringToBytes(name))
		lua.PushGoBoolean(state, false)
		if err := protectedCall(state, 2, 1); err != nil {
			return raiseError(state, err.Error())
		}
		if lua.Type(state, -1) == lua.LUA_TTABLE {
			vm.pushPointer(state, to)
			lua.SetField(state, -2, lua.StringToBytes(goPtrField))
		}
		return 1
	})
	lua.SetField(vm.runtime, -2, lua.StringToBytes("New"))
	pt := reflect.PointerTo(t)
	methods := make([]reflect.Method, 0, pt.NumMethod())
	for i := range pt.NumMethod() {
		methods = append(methods, pt.Method(i))
	}
	for _, m := range methods {
		methodName := m.Name
		mt := m.Type
		argTypes := make([]reflect.Type, mt.NumIn()-1)
		for i := range mt.NumIn() - 1 {
			argTypes[i] = mt.In(i + 1)
		}
		pushGoFunction(vm.runtime, func(state *lua.State) int {
			argCount := lua.GetTop(state)
			if argCount-1 != len(argTypes) {
				return argError(state, argCount, fmt.Sprintf(
					"%s:%s expects %d arguments, got %d",
					name, methodName, len(argTypes), argCount-1))
			}
			if lua.Type(state, 1) != lua.LUA_TTABLE {
				return argError(state, 1, "expected reflected object table")
			}
			lua.GetField(state, 1, lua.StringToBytes(goPtrField))
			if lua.Type(state, -1) != lua.LUA_TLIGHTUSERDATA {
				lua.Pop(state, 1)
				return argError(state, 1, "missing reflected Go pointer")
			}
			obj := vm.pointers[lua.ToUserdata(state, -1)]
			lua.Pop(state, 1)
			if !obj.IsValid() {
				return argError(state, 1, "invalid reflected Go pointer")
			}
			args := make([]reflect.Value, argCount-1)
			for i := range argCount - 1 {
				idx := 2 + i
				arg, err := vm.luaValueToReflect(state, idx, argTypes[i])
				if err != nil {
					return argError(state, idx, fmt.Sprintf(
						"%s:%s argument %d: %s",
						name, methodName, i+1, err.Error()))
				}
				args[i] = arg
			}
			method := obj.MethodByName(methodName)
			if !method.IsValid() {
				return raiseError(state, fmt.Sprintf("method %s:%s not found", name, methodName))
			}
			res := method.Call(args)
			for i := range len(res) {
				if err := vm.pushReflectValue(state, res[i]); err != nil {
					return raiseError(state, fmt.Sprintf(
						"%s:%s return %d: %s",
						name, methodName, i+1, err.Error()))
				}
			}
			return len(res)
		})
		lua.SetField(vm.runtime, -2, lua.StringToBytes(methodName))
	}
	lua.GetGlobal(vm.runtime, lua.StringToBytes(globalCleanupPtrFn))
	lua.SetField(vm.runtime, -2, lua.StringToBytes("__gc"))
	lua.SetGlobal(vm.runtime, lua.StringToBytes(name))
}

func hasLuaWrapper(t reflect.Type) bool {
	if t.Kind() == reflect.Pointer {
		return t.NumMethod() > 0 || t.Elem().NumMethod() > 0
	}
	if t.NumMethod() > 0 {
		return true
	}
	return reflect.PointerTo(t).NumMethod() > 0
}

func wrapperTypeName(t reflect.Type) string {
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return reflectedTypeName(t)
}

func (vm *LuaVM) pushReflectValue(state *lua.State, v reflect.Value) error {
	if !v.IsValid() {
		lua.PushNil(state)
		return nil
	}
	for v.Kind() == reflect.Interface {
		if v.IsNil() {
			lua.PushNil(state)
			return nil
		}
		v = v.Elem()
	}
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			lua.PushNil(state)
			return nil
		}
		if hasLuaWrapper(v.Type()) {
			lua.GetGlobal(state, lua.StringToBytes(wrapperTypeName(v.Type())))
			lua.GetField(state, -1, lua.StringToBytes("New"))
			vm.pushPointer(state, v)
			if err := protectedCall(state, 1, 1); err != nil {
				return err
			}
			lua.Remove(state, -2)
			return nil
		}
	}
	if hasLuaWrapper(v.Type()) {
		ptr := reflect.New(v.Type())
		ptr.Elem().Set(v)
		lua.GetGlobal(state, lua.StringToBytes(wrapperTypeName(v.Type())))
		lua.GetField(state, -1, lua.StringToBytes("New"))
		vm.pushPointer(state, ptr)
		if err := protectedCall(state, 1, 1); err != nil {
			return err
		}
		lua.Remove(state, -2)
		return nil
	}
	switch v.Kind() {
	case reflect.Bool:
		lua.PushGoBoolean(state, v.Bool())
	case reflect.String:
		lua.PushGoString(state, v.String())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		lua.PushNumber(state, float64(v.Int()))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		lua.PushNumber(state, float64(v.Uint()))
	case reflect.Float32, reflect.Float64:
		lua.PushNumber(state, v.Convert(reflect.TypeFor[float64]()).Float())
	case reflect.Array, reflect.Slice:
		lua.NewTable(state, v.Len(), 0)
		for i := range v.Len() {
			if err := vm.pushReflectValue(state, v.Index(i)); err != nil {
				return err
			}
			lua.RawSetI(state, -2, lua.Integer(i+1))
		}
	default:
		return fmt.Errorf("unsupported return type %s", v.Type())
	}
	return nil
}

func (vm *LuaVM) fillConstructorArgs(state *lua.State, dst reflect.Value, start, end int) (int, error) {
	if start > end {
		return 0, nil
	}
	if dst.Kind() == reflect.Array || dst.Kind() == reflect.Slice {
		if start == end && lua.Type(state, start) == lua.LUA_TTABLE {
			return vm.fillArrayFromLuaTable(state, start, dst)
		}
		count := end - start + 1
		if count > dst.Len() {
			return end, fmt.Errorf("expected at most %d values", dst.Len())
		}
		for i := range count {
			v, err := vm.luaValueToReflect(state, start+i, dst.Type().Elem())
			if err != nil {
				return start + i, err
			}
			dst.Index(i).Set(v)
		}
		return 0, nil
	}
	if start <= end {
		return start, fmt.Errorf("%s does not accept constructor arguments", dst.Type())
	}
	return 0, nil
}

func (vm *LuaVM) fillArrayFromLuaTable(state *lua.State, idx int, dst reflect.Value) (int, error) {
	idx = lua.AbsIndex(state, idx)
	names := []string{"x", "y", "z", "w"}
	for i := range dst.Len() {
		lua.RawGetI(state, idx, lua.Integer(i+1))
		if lua.IsNil(state, -1) && i < len(names) {
			lua.Pop(state, 1)
			lua.GetField(state, idx, lua.StringToBytes(names[i]))
		}
		v, err := vm.luaValueToReflect(state, -1, dst.Type().Elem())
		lua.Pop(state, 1)
		if err != nil {
			return idx, fmt.Errorf("expected table element %d: %w", i+1, err)
		}
		dst.Index(i).Set(v)
	}
	return 0, nil
}

func (vm *LuaVM) luaGoPointer(state *lua.State, idx int) (reflect.Value, bool) {
	if lua.Type(state, idx) == lua.LUA_TTABLE {
		lua.GetField(state, idx, lua.StringToBytes(goPtrField))
		defer lua.Pop(state, 1)
		idx = -1
	}
	if lua.Type(state, idx) != lua.LUA_TLIGHTUSERDATA {
		return reflect.Value{}, false
	}
	ptr, ok := vm.pointers[lua.ToUserdata(state, idx)]
	return ptr, ok
}

func (vm *LuaVM) luaValueToReflect(state *lua.State, idx int, target reflect.Type) (reflect.Value, error) {
	if ptr, ok := vm.luaGoPointer(state, idx); ok {
		if ptr.Type().AssignableTo(target) {
			return ptr, nil
		}
		if ptr.Type().ConvertibleTo(target) {
			return ptr.Convert(target), nil
		}
		if target.Kind() != reflect.Pointer && ptr.Kind() == reflect.Pointer &&
			ptr.Elem().Type().AssignableTo(target) {
			return ptr.Elem(), nil
		}
		return reflect.Value{}, fmt.Errorf("expected %s, got %s", target, ptr.Type())
	}
	if lua.IsNil(state, idx) {
		if target.Kind() == reflect.Pointer || target.Kind() == reflect.Interface ||
			target.Kind() == reflect.Slice || target.Kind() == reflect.Map {
			return reflect.Zero(target), nil
		}
		return reflect.Value{}, fmt.Errorf("expected %s, got nil", target)
	}
	switch target.Kind() {
	case reflect.Bool:
		if !lua.IsBoolean(state, idx) {
			return reflect.Value{}, fmt.Errorf("expected boolean")
		}
		return reflect.ValueOf(lua.ToBoolean(state, idx) != 0).Convert(target), nil
	case reflect.String:
		if lua.IsString(state, idx) == 0 {
			return reflect.Value{}, fmt.Errorf("expected string")
		}
		return reflect.ValueOf(lua.ToGoString(state, idx)).Convert(target), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if lua.IsNumber(state, idx) == 0 {
			return reflect.Value{}, fmt.Errorf("expected number")
		}
		v := reflect.New(target).Elem()
		v.SetInt(int64(lua.ToNumberX(state, idx, nil)))
		return v, nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if lua.IsNumber(state, idx) == 0 {
			return reflect.Value{}, fmt.Errorf("expected number")
		}
		v := reflect.New(target).Elem()
		v.SetUint(uint64(lua.ToNumberX(state, idx, nil)))
		return v, nil
	case reflect.Float32, reflect.Float64:
		if lua.IsNumber(state, idx) == 0 {
			return reflect.Value{}, fmt.Errorf("expected number")
		}
		v := reflect.New(target).Elem()
		v.SetFloat(lua.ToNumberX(state, idx, nil))
		return v, nil
	case reflect.Array:
		if lua.Type(state, idx) != lua.LUA_TTABLE {
			return reflect.Value{}, fmt.Errorf("expected table")
		}
		v := reflect.New(target).Elem()
		_, err := vm.fillArrayFromLuaTable(state, idx, v)
		return v, err
	case reflect.Slice:
		if lua.Type(state, idx) != lua.LUA_TTABLE {
			return reflect.Value{}, fmt.Errorf("expected table")
		}
		return reflect.Value{}, fmt.Errorf("slice arguments are not supported yet")
	default:
		return reflect.Value{}, fmt.Errorf("unsupported argument type %s", target)
	}
}

func (vm *LuaVM) setupPrerequisites(adb assets.Database) error {
	defer tracing.NewRegion("LuaVM.setupPrerequisites").End()
	vm.SetGlobalGoFunction(globalCleanupPtrFn, func(*lua.State) int { return 0 })
	prereq := []string{"debugger.lua", "globals.lua"}
	for i := range prereq {
		s, err := adb.ReadText(filepath.Join(plugins, prereq[i]))
		if err != nil {
			return err
		}
		if err = vm.DoStringNamed(s, prereq[i]); err != nil {
			return err
		}
	}
	return nil
}

func cleanModulePath(module string) (string, error) {
	module = strings.TrimSpace(module)
	if module == "" {
		return "", fmt.Errorf("module name is empty")
	}
	module = strings.TrimSuffix(module, ".lua")
	module = strings.ReplaceAll(module, "\\", "/")
	module = strings.TrimPrefix(module, "./")
	if module == "api" {
		return "", nil
	}
	if !strings.Contains(module, "/") {
		module = strings.ReplaceAll(module, ".", "/")
	}
	module += ".lua"
	if filepath.IsAbs(module) || filepath.VolumeName(module) != "" {
		return "", fmt.Errorf("absolute module paths are not allowed: %s", module)
	}
	clean := filepath.Clean(module)
	if clean == "." || strings.HasPrefix(clean, "..") ||
		strings.Contains(clean, string(filepath.Separator)+".."+string(filepath.Separator)) {
		return "", fmt.Errorf("module path escapes plugin root: %s", module)
	}
	return clean, nil
}

func (vm *LuaVM) setupRequire() error {
	vm.SetGlobalGoFunction("__kaiju_load_module", func(state *lua.State) int {
		if lua.GetTop(state) != 1 || lua.IsString(state, 1) == 0 {
			return argError(state, 1, "expected module name")
		}
		module := lua.ToGoString(state, 1)
		path, err := cleanModulePath(module)
		if err != nil {
			return raiseError(state, err.Error())
		}
		if path == "" {
			lua.PushGoBoolean(state, true)
			return 1
		}
		data, err := vm.sandbox.ReadFile(path)
		if err != nil {
			return raiseError(state, fmt.Sprintf("failed to require %q: %v", module, err))
		}
		if err = loadText(state, string(data), "@"+filepath.ToSlash(path)); err != nil {
			return raiseError(state, err.Error())
		}
		if err = protectedCall(state, 0, 1); err != nil {
			return raiseError(state, fmt.Sprintf("failed to execute module %q: %v", module, err))
		}
		return 1
	})
	return vm.DoStringNamed(`
local __kaiju_require_cache = {}
function require(name)
	if __kaiju_require_cache[name] ~= nil then
		return __kaiju_require_cache[name]
	end
	local loaded = __kaiju_load_module(name)
	if loaded == nil then loaded = true end
	__kaiju_require_cache[name] = loaded
	return loaded
end`, "kaiju require")
}

func launchPlugin(adb assets.Database, entry string) (*LuaVM, error) {
	defer tracing.NewRegion("plugins.launchPlugin").End()
	data, err := os.ReadFile(entry)
	if err != nil {
		return nil, err
	}
	vm, err := NewScriptVM(adb, filepath.Dir(entry))
	if err != nil {
		return nil, err
	}
	vm.PluginPath = entry
	if err := vm.DoStringNamed(string(data), "@main.lua"); err != nil {
		vm.Close()
		return nil, err
	}
	return vm, nil
}

func LaunchPlugins(adb assets.Database, path string) ([]*LuaVM, error) {
	defer tracing.NewRegion("plugins.LaunchPlugins").End()
	dirs, err := os.ReadDir(path)
	vms := make([]*LuaVM, 0)
	if err != nil {
		return vms, err
	}
	for i := range dirs {
		if !dirs[i].IsDir() {
			continue
		}
		vm, err := launchPlugin(adb, filepath.Join(path, dirs[i].Name(), "main.lua"))
		if err != nil {
			slog.Error("plugin failed to load", "plugin", dirs[i].Name(), "error", err)
			continue
		}
		vms = append(vms, vm)
	}
	return vms, nil
}
