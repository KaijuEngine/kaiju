//go:build luatest

// LuaPort: Phase 6 tests — compiler (llex/lcode/lparser).
//
// The phase gate: compile each corpus script with the Go parser, disassemble
// with the luac-format printer, and diff against goldens captured from the
// C luac -l -l output (testdata/luacorpus/*.luac.txt). The goldens are
// normalized (source path -> "<name>" and pointers -> "0x0") so they are
// stable across machines.

package lua

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unsafe"
)

// compileTestChunk parses 'src' and returns the main Proto (or fails).
func compileTestChunk(t *testing.T, L *State, src string, name string) *Proto {
	t.Helper()
	data := []byte(src)
	pos := 0
	reader := func(L *State, ud any) (unsafe.Pointer, uintptr) {
		if pos >= len(data) {
			return nil, 0
		}
		p := unsafe.Pointer(&data[pos])
		sz := uintptr(len(data) - pos)
		pos = len(data)
		return p, sz
	}
	status := lua_load(L, reader, nil, bytePtrFromString(name), nil)
	if status != LUA_OK {
		// error object on top of stack
		err := stackErrString(L)
		t.Fatalf("lua_load(%s) failed: %s", name, err)
	}
	cl := clLvalue(s2v(stackPrev(L.Top.P)))
	return cl.P
}

func stackErrString(L *State) string {
	v := s2v(stackPrev(L.Top.P))
	if ttisstring(v) {
		return goBytes(getstr(tsvalue(v)), int(tsslen(tsvalue(v))))
	}
	return "<non-string error>"
}

// readCorpusGoldens loads the .luac.txt golden for a corpus file.
func readCorpusGoldens(t *testing.T, name string) string {
	t.Helper()
	p := filepath.Join("testdata", "luacorpus", name+".luac.txt")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("golden missing: %s (run tools/luadiff or capture from C luac)", p)
	}
	return string(b)
}

// normalizeGolden removes machine-specific tokens from C luac output.
func normalizeGolden(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return s
}

// normalizeDisas normalizes pointers in a disassembly for stable diffing.
func normalizeDisas(s string) string {
	s = normalizeGolden(s)
	// "at 00000272a5d894c0" -> "at 0x0"; "for 0000..." -> "for 0x0"
	re := regexp.MustCompile(`at ([0-9a-f]+)`)
	s = re.ReplaceAllString(s, "at 0x0")
	re = regexp.MustCompile(`for ([0-9a-f]+):`)
	s = re.ReplaceAllString(s, "for 0x0:")
	// CLOSURE pointer: "; 0000028900ef9770" -> "; 0x0" (12+ hex digits)
	re = regexp.MustCompile(`; ([0-9a-f]{12,})`)
	s = re.ReplaceAllString(s, "; 0x0")
	return s
}

func TestPhase6Compiler(t *testing.T) {
	corpus := []string{"literals", "constructs", "calls", "closures", "gotos", "vararg"}
	for _, name := range corpus {
		name := name
		t.Run(name, func(t *testing.T) {
			src, err := os.ReadFile(filepath.Join("testdata", "luacorpus", name+".lua"))
			if err != nil {
				t.Fatalf("corpus missing: %v", err)
			}
			golden := normalizeGolden(readCorpusGoldens(t, name))
			L := NewStateWithArena(uint32(1000 + len(name)))
			defer lua_close(L)
			proto := compileTestChunk(t, L, string(src), name+".lua")
			got := luacPrintProto(proto, name+".lua")
			golden = normalizeDisas(golden)
			if got != golden {
				t.Errorf("disassembly mismatch for %s:\n--- got ---\n%s\n--- golden ---\n%s", name, got, golden)
			}
		})
	}
}

// TestPhase6ParseErrors checks that parse errors carry the same message text
// as the C compiler (near-token messages).
func TestPhase6ParseErrors(t *testing.T) {
	cases := []struct {
		name     string
		src      string
		wantPart string
	}{
		{"unfinished-string", "local s = \"abc\n", "unfinished string"},
		{"malformed-number", "local x = 1e\nreturn x\n", "malformed number"},
		{"expected-end", "if true then\nprint(1)\n", "'end' expected"},
		{"unexpected-symbol", "local = 1\n", "<name> expected"},
		{"break-outside", "break\n", "break outside loop"},
		{"vararg-outside", "local f = function() return ... end\n", "cannot use '...' outside a vararg function"},
		{"bad-goto", "goto missing\n", "no visible label"},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			L := NewStateWithArena(uint32(2000 + len(tc.name)))
			defer lua_close(L)
			data := []byte(tc.src)
			pos := 0
			status := lua_load(L, func(L *State, ud any) (unsafe.Pointer, uintptr) {
				if pos >= len(data) {
					return nil, 0
				}
				p := unsafe.Pointer(&data[pos])
				sz := uintptr(len(data) - pos)
				pos = len(data)
				return p, sz
			}, nil, bytePtrFromString("=test"), nil)
			if status == LUA_OK {
				t.Fatalf("expected parse error, got LUA_OK")
			}
			msg := stackErrString(L)
			if !strings.Contains(msg, tc.wantPart) {
				t.Errorf("error %q does not contain %q", msg, tc.wantPart)
			}
		})
	}
}
