package lua

import (
	"fmt"
	"strings"
	"testing"
)

// TestParseGCStress parses generated sources large enough to force GC steps
// mid-parse and then collects, verifying the VM survives (regression for the
// arena size-class allocator corrupting parser structures).
func TestParseGCStress(t *testing.T) {
	L := NewStateWithArena(0)
	defer L.Close()
	OpenLibs(L)
	for _, n := range []int{200, 500, 1000, 2000, 4000} {
		var sb strings.Builder
		sb.WriteString("local acc = 0\n")
		for i := 0; i < n; i++ {
			fmt.Fprintf(&sb, "do local t%d = {a=%d, b=%d, c=%d, {d=%d}}\n", i, i, i, i, i)
			fmt.Fprintf(&sb, "function f%d(x) return x + %d + acc end\n", i, i)
			fmt.Fprintf(&sb, "acc = acc + t%d.a + f%d(%d)\nend\n", i, i, i)
		}
		src := sb.String()
		if status := LoadBuffer(L, []byte(src), "@stress"); status != LUA_OK {
			t.Fatalf("parse of %d blocks failed with status %d", n, status)
		}
		if status := PCall(L, 0, 0, 0); status != LUA_OK {
			t.Fatalf("run of %d blocks failed with status %d", n, status)
		}
		GC(L, LUA_GCCOLLECT)
		t.Logf("parsed and ran %d blocks OK", n)
	}
}
