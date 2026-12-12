//go:build steam

package steam

import (
	"testing"
	"unsafe"
)

func TestManualCallbacks(t *testing.T) {
	old := Callbacks
	defer func() { Callbacks = old }()
	var overlay, stats, stored bool
	Callbacks.OnOverlayActivated = func(b bool) { overlay = b }
	Callbacks.OnUserStatsReceived = func(id uint64, r ResultCode) { stats = id == 123 && r == 1 }
	Callbacks.OnUserStatsStored = func() { stored = true }
	body := [2]uint64{123, 1}
	for _, id := range []int32{callbackGameOverlayActivated, callbackUserStatsReceived, callbackUserStatsStored} {
		cb := decodeCallback(callbackMsg{iCallback: id, pubParam: unsafe.Pointer(&body), cubParam: 12})
		if cb == nil {
			t.Fatalf("missing callback %d", id)
		}
		cb()
	}
	if !overlay || !stats || !stored {
		t.Fatal("incorrect callback payload")
	}
	if decodeCallback(callbackMsg{iCallback: callbackUserStatsReceived, cubParam: 8, pubParam: unsafe.Pointer(&body)}) != nil {
		t.Fatal("accepted short payload")
	}
}

func TestUninitialized(t *testing.T) {
	RunCallbacks()
	if IsInitialized() || SteamFriends.GetPersonalName() != "" || SteamUser.IsLoggedOn() || SteamUserStats.RequestCurrentStats() || SteamUtils.GetAppID() != 0 {
		t.Fatal("unexpected Steam state")
	}
	Shutdown()
}
