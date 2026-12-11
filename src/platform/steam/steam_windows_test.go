//go:build steam

package steam

import (
	"kaijuengine.com/platform/dynlib"
	"strings"
	"testing"
)

func TestMissingSteamExports(t *testing.T) {
	lib, err := dynlib.OpenSystem("kernel32.dll")
	if err != nil {
		t.Fatal(err)
	}
	steamLib = lib
	ok, detail := steamInit()
	if ok || !strings.Contains(detail, "SteamAPI_InitFlat") || steamLib != 0 {
		t.Fatalf("unexpected symbol resolution failure: %q", detail)
	}
	RunCallbacks()
}
