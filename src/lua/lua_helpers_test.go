package lua

import (
	"fmt"
	"strings"
	"testing"
)

func TestIndependentStates(t *testing.T) {
	for i := range 4 {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			L := LuaL_NewState()
			defer L.Close()
			OpenLibs(L)
			PushNil(L)
			PushCClosure(L, func(thread *State) int {
				PushInteger(thread, Integer(i))
				return 1
			}, 1)
			SetGlobal(L, StringToBytes("id"))
			if DoString(L, "return id()") || ToIntegerX(L, -1, nil) != Integer(i) {
				t.Fatal("callback returned another state's value")
			}
		})
	}
}

func TestDoString(t *testing.T) {
	L := LuaL_NewState()
	defer L.Close()
	OpenLibs(L)
	if DoString(L, "return 6 * 7") || ToIntegerX(L, -1, nil) != 42 {
		t.Fatal("successful chunk did not return 42")
	}
	Pop(L, 1)
	for _, tc := range []struct{ code, want string }{
		{"return )", "unexpected symbol"},
		{"error('boom')", "boom"},
	} {
		if !DoString(L, tc.code) || !strings.Contains(ToGoString(L, -1), tc.want) {
			t.Fatalf("DoString(%q): %q", tc.code, ToGoString(L, -1))
		}
		Pop(L, 1)
	}
}

func TestCloseReleasesStream(t *testing.T) {
	L := LuaL_NewState()
	OpenLibs(L)
	GetGlobal(L, StringToBytes("io"))
	GetField(L, -1, StringToBytes("stdout"))
	stream := ToUserdata(L, -1)
	if _, ok := goValueRoots.Load(stream); !ok {
		t.Error("live stream has no Go root")
	}
	L.Close()
	if _, ok := goValueRoots.Load(stream); ok {
		t.Error("closed VM retained its stdout stream")
	}
}
