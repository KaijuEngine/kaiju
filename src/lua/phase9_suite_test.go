//go:build luatest && phase9

// LuaPort: Phase 9 official-suite runner — executes every lua-5.5.1-tests
// .lua file on the Go Lua with the T module installed and reports per-file
// status. The .lua files are golden tests and are never modified.
//
// This opt-in runner also exercises Lua features and platform assumptions
// outside the engine bindings. Inspect each logged outcome with:
//   go test -v -tags "luatest phase9" ./lua -run TestPhase9OfficialSuite

package lua

import (
	"io/fs"
	"os"
	"strings"
	"testing"
	"unsafe"
)

// RunPhase9File loads a .lua file from embedded testdata with stdlibs + T
// module and runs it. Returns (status, errorMessage, ok) where ok is false
// if a Go-level panic was recovered (a port bug).
func RunPhase9File(t *testing.T, name string) (int, string, bool) {
	t.Helper()
	data, err := phase8Testdata.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("read testdata %s: %v", name, err)
	}
	// Scripts create and remove files relative to the suite directory.
	// Give each case its own copy of the fixtures, including the writable libs tree.
	dir := t.TempDir()
	fixtures, err := fs.Sub(phase8Testdata, "testdata")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(dir, fixtures); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	if err := os.MkdirAll("libs/P1", 0755); err != nil {
		t.Fatal(err)
	}
	// The official test build replaces luaL_newstate with
	// lua_newstate(debug_realloc, &l_memcontrol) (ltests.h), so failure
	// injection (T.alloccount/T.allocfailnext) can force memory errors.
	// The phase9 runner must do the same: use the Memcontrol test allocator
	// instead of the production arena (api.lua:446, memerr.lua, gc.lua,
	// locals.lua rely on it).
	mc, alloc := LuaTestAlloc()
	// heavy.lua deliberately grows a table until allocation fails.
	if name == "heavy.lua" {
		mc.MemLimit = 16 << 20
	}
	L := NewState(alloc, mc, LuaL_MakeSeed(nil))
	if L == nil {
		t.Fatalf("newstate with Memcontrol allocator returned nil")
	}
	defer lua_close(L)
	OpenLibs(L)
	// Install the ltests.c warnf (test mode) so warn("@store") collects into
	// _WARN (gc.lua relies on it).
	SetWarnf(L, TestWarnFn, L)
	// install the internal T module like ltests.h luai_openlibs
	LuaL_RequireF(L, bytePtrFromString("T"), luaB_opentests, 1)
	Pop(L, 1)
	// Provide the C test-library modules that the Go port cannot dlopen
	// (lib22.c's lib2-v2 with newstr for the external-strings tests).
	RegisterLib2Module(L)
	var status int
	var msg string
	func() {
		defer func() {
			if r := recover(); r != nil {
				msg = "PANIC: " + anyToStr(r)
				status = -1
			}
		}()
		// Load the chunk, then run it. Only big.lua needs a coroutine wrapper
		// (its top-level coroutine.yield is legal only inside a coroutine,
		// matching all.lua's driver); all other files expect the main thread.
		var src = string(data)
		// luaL_loadfilex's skipcomment: if the first non-BOM char is '#',
		// skip the whole first line (Unix exec. files) and replace it with
		// a newline to keep line numbers correct.
		if strings.HasPrefix(src, "\uFEFF") {
			src = src[3:]
		}
		if len(src) > 0 && src[0] == '#' {
			nl := strings.IndexByte(src, '\n')
			if nl < 0 {
				src = "\n"
			} else {
				src = "\n" + src[nl+1:]
			}
		}
		dataBytes := []byte(src)
		pos := 0
		loadStatus := lua_load(L, func(L *State, ud any) (unsafe.Pointer, uintptr) {
			if pos >= len(dataBytes) {
				return nil, 0
			}
			p := unsafe.Pointer(&dataBytes[pos])
			sz := uintptr(len(dataBytes) - pos)
			pos = len(dataBytes)
			return p, sz
		}, nil, bytePtrFromString("@"+name), nil)
		if loadStatus != LUA_OK {
			status = loadStatus
		} else if name == "big.lua" {
			// Run inside a fresh coroutine: big.lua yields at top level.
			// Newthread pushes the thread value at the top; the loaded
			// function is just below it. Move the FUNCTION into the new
			// thread's stack, then drop the thread value.
			co := L.Newthread() // pushes co on L's stack
			defer Pop(L, 1)     // drop the thread value later (function moved)
			PushValue(L, -2)    // copy the function
			XMove(L, co, 1)     // move the copy into co
			Pop(L, 1)           // drop the original function
			var nres int
			for i := 0; i < 4; i++ { // all.lua resumes big.lua twice; be generous
				status = Resume(co, L, 0, &nres)
				if status != LUA_YIELD {
					break
				}
			}
			if status != LUA_OK && GetTop(co) > 0 {
				// copy error message back for the report
				PushValue(co, -1)
				XMove(co, L, 1)
			}
		} else {
			// Plain run on the main thread (most files, like coroutine.lua,
			// probe isyieldable/running for the main thread).
			status = PCall(L, 0, LUA_MULTRET, 0)
		}
		if status != LUA_OK {
			var l uint64
			s := ToLString(L, -1, &l)
			if s != nil {
				msg = string(unsafe.Slice(s, int(l)))
			}
		}
	}()
	if status == -1 {
		return -1, msg, false
	}
	return status, msg, true
}

func anyToStr(r any) string {
	switch v := r.(type) {
	case string:
		return v
	case error:
		return v.Error()
	default:
		return "unknown"
	}
}

// TestPhase9OfficialSuite runs every official .lua file and reports status.
// Failing files are logged but not fatal (differential harness drives them).
func TestPhase9OfficialSuite(t *testing.T) {
	all := []string{
		"api.lua", "attrib.lua", "big.lua", "bitwise.lua", "bwcoercion.lua",
		"calls.lua", "closure.lua", "code.lua", "constructs.lua", "coroutine.lua",
		"cstack.lua", "db.lua", "errors.lua", "events.lua", "files.lua",
		"gc.lua", "gengc.lua", "goto.lua", "heavy.lua", "literals.lua",
		"locals.lua", "main.lua", "math.lua", "memerr.lua", "nextvar.lua",
		"pm.lua", "sort.lua", "strings.lua", "tpack.lua", "utf8.lua",
		"vararg.lua", "verybig.lua",
	}
	for _, f := range all {
		t.Run(f, func(t *testing.T) {
			status, msg, ok := RunPhase9File(t, f)
			if !ok {
				t.Logf("%s: PANIC %s", f, shortMsg(msg))
			} else if status != LUA_OK {
				t.Logf("%s: status=%d err=%q", f, status, shortMsg(msg))
			} else {
				t.Logf("%s: OK", f)
			}
		})
	}
}

func shortMsg(msg string) string {
	if len(msg) > 160 {
		return msg[:160] + "..."
	}
	return msg
}
