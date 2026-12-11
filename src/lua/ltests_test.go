//go:build luatest

/******************************************************************************/
/* ltests_test.go                                                             */
/******************************************************************************/
/* Copyright (c) 2015-present Brent Farris, (John 4:13-14)                    */
/******************************************************************************/

package lua

import (
	"embed"
	"testing"
)

//go:embed testdata
var testdataFS embed.FS

// TestLuaSuite is the driver for the official lua-5.5.1-tests. In Phase 0
// there is no Lua VM yet, so the test verifies the scaffolding: the embedded
// testdata tree is present, the ltests config constants match ltests.h, and
// the harness can enumerate the suite files. Actual .lua runs are added per
// phase (see PORTING.md); this test is the place where the suite will be
// executed with the "T" module registered.
func TestLuaSuite(t *testing.T) {
	t.Run("testdata", func(t *testing.T) {
		entries, err := testdataFS.ReadDir("testdata")
		if err != nil {
			t.Fatalf("embedded testdata missing: %v", err)
		}
		have := map[string]bool{}
		for _, e := range entries {
			if e.Name() == "all.lua" {
				have[e.Name()] = true
			}
		}
		if !have["all.lua"] {
			t.Fatal("testdata/all.lua not embedded; run: go run ./tools/luatest sync")
		}
		count := 0
		for _, e := range entries {
			if e.Name() != "ltests" && e.Name() != "libs" {
				count++
			}
		}
		t.Logf("suite has %d top-level entries", count)
	})
	t.Run("ltests-config", func(t *testing.T) {
		// These constants must match ltests.h. Verify the knobs that are
		// already meaningful at this phase; the rest are checked as they are
		// wired into the implementation.
		if LuaTestAssert != true {
			t.Errorf("LuaTestAssert = %v, want true (LUAI_ASSERT)", LuaTestAssert)
		}
		if LuaTestMinStrTab != 2 {
			t.Errorf("LuaTestMinStrTab = %d, want 2 (MINSTRTABSIZE)", LuaTestMinStrTab)
		}
		if LuaTestBuffSize != 23 {
			t.Errorf("LuaTestBuffSize = %d, want 23 (LUAL_BUFFERSIZE)", LuaTestBuffSize)
		}
		if LuaTestMaxStack != 68000 {
			t.Errorf("LuaTestMaxStack = %d, want 68000 (LUAI_MAXSTACK)", LuaTestMaxStack)
		}
	})
	t.Run("t-module-stub", func(t *testing.T) {
		// The T module registry exists; it starts empty and is populated as
		// each phase ports its T.* functions.
		_ = TModule
	})
}
