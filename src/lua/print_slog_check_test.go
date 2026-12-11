package lua

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestPrintRoutesThroughSlog(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	defer slog.SetDefault(prev)

	L := LuaL_NewState()
	defer lua_close(L)
	OpenLibs(L)
	src := bytePtrFromString(`print("hello from lua", 42)`)
	if LuaL_LoadString(L, src) != LUA_OK {
		t.Fatal("load failed")
	}
	if PCall(L, 0, 0, 0) != LUA_OK {
		t.Fatal("run failed")
	}
	out := buf.String()
	t.Logf("captured: %s", out)
	if !strings.Contains(out, "hello from lua") || !strings.Contains(out, "42") {
		t.Fatalf("print output not routed through slog: %s", out)
	}
	if !strings.Contains(out, "level=INFO") {
		t.Fatalf("expected INFO level, got: %s", out)
	}
}
