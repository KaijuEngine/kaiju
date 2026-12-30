//go:build steam

/******************************************************************************/
/* steam_dynamic.go                                                           */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package steam

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"kaijuengine.com/platform/dynlib"
)

const (
	// k_cubSteamErrMsg (steam_api.h): size of the SteamErrMsg buffer.
	steamErrMsgSize = 1024

	// k_ESteamAPIInitResult_OK (steam_api.h).
	steamAPIInitResultOK = 0

	// Callback ids from steam_api_internal.h / interface headers:
	// k_iSteamFriendsCallbacks (300) + 31, k_iSteamUserStatsCallbacks
	// (1100) + 1 and + 2.
	callbackGameOverlayActivated = 331
	callbackUserStatsReceived    = 1101
	callbackUserStatsStored      = 1102
)

// steamLib and the resolved exports. All access happens on the pinned
// frame thread; the interface pointers and manual-dispatch pipe are
// resolved once at init.
var (
	steamLib dynlib.Library

	procSteamAPIInitFlat                       uintptr
	procSteamAPIShutdown                       uintptr
	procSteamAPIGetHSteamPipe                  uintptr
	procSteamAPIReleaseCurrentThreadMemory     uintptr
	procSteamAPIManualDispatchInit             uintptr
	procSteamAPIManualDispatchRunFrame         uintptr
	procSteamAPIManualDispatchGetNextCallback  uintptr
	procSteamAPIManualDispatchFreeLastCallback uintptr
	procSteamFriendsV017                       uintptr
	procISteamFriendsGetPersonaName            uintptr
	procSteamUserV023                          uintptr
	procISteamUserBLoggedOn                    uintptr
	procSteamUserStatsV012                     uintptr
	procISteamUserStatsRequestCurrentStats     uintptr
	procSteamUtilsV010                         uintptr
	procISteamUtilsGetAppID                    uintptr

	// Interface pointers and the manual-dispatch pipe, resolved once at
	// init from the exports above.
	steamPipe      uintptr
	friendsIface   uintptr
	userIface      uintptr
	userStatsIface uintptr
	utilsIface     uintptr
)

// Keep runtime lookup independent of the current working directory.
func steamLibCandidates() []string {
	var name string
	switch runtime.GOOS {
	case "windows":
		name = "steam_api64.dll"
	case "linux":
		name = "libsteam_api.so"
	case "darwin":
		name = "libsteam_api.dylib"
	default:
		return nil
	}
	var candidates []string
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), name))
	}
	if runtime.GOOS != "windows" {
		candidates = append(candidates, name)
	}
	return candidates
}

// callbackMsg mirrors the SDK's CallbackMsg_t. Windows uses
// VALVE_CALLBACK_PACK_LARGE (steamclientpublic.h: everything except
// linux/apple/freebsd packs callbacks with #pragma pack(8)), so the layout
// is: m_hSteamUser@0, m_iCallback@4, m_pubParam@8, m_cubParam@16, size 24.
type callbackMsg struct {
	hSteamUser int32
	iCallback  int32
	pubParam   unsafe.Pointer
	cubParam   int32
	_          int32
}

// Compile-time layout guards: these become negative (invalid array length)
// if callbackMsg ever stops matching CallbackMsg_t.
var (
	_ [unsafe.Offsetof(callbackMsg{}.pubParam) - 8]struct{}
	_ [unsafe.Offsetof(callbackMsg{}.cubParam) - 16]struct{}
	_ [24 - unsafe.Sizeof(callbackMsg{})]struct{}
)

func steamInit() (bool, string) {
	lib, detail := loadSteamLib()
	if lib == 0 {
		return false, detail
	}
	var missing []string
	resolve := func(name string) uintptr {
		p, err := lib.Lookup(name)
		if err != nil {
			missing = append(missing, name)
			return 0
		}
		return p
	}
	procSteamAPIInitFlat = resolve("SteamAPI_InitFlat")
	procSteamAPIShutdown = resolve("SteamAPI_Shutdown")
	procSteamAPIGetHSteamPipe = resolve("SteamAPI_GetHSteamPipe")
	procSteamAPIReleaseCurrentThreadMemory = resolve("SteamAPI_ReleaseCurrentThreadMemory")
	procSteamAPIManualDispatchInit = resolve("SteamAPI_ManualDispatch_Init")
	procSteamAPIManualDispatchRunFrame = resolve("SteamAPI_ManualDispatch_RunFrame")
	procSteamAPIManualDispatchGetNextCallback = resolve("SteamAPI_ManualDispatch_GetNextCallback")
	procSteamAPIManualDispatchFreeLastCallback = resolve("SteamAPI_ManualDispatch_FreeLastCallback")
	procSteamFriendsV017 = resolve("SteamAPI_SteamFriends_v017")
	procISteamFriendsGetPersonaName = resolve("SteamAPI_ISteamFriends_GetPersonaName")
	procSteamUserV023 = resolve("SteamAPI_SteamUser_v023")
	procISteamUserBLoggedOn = resolve("SteamAPI_ISteamUser_BLoggedOn")
	procSteamUserStatsV012 = resolve("SteamAPI_SteamUserStats_v012")
	procISteamUserStatsRequestCurrentStats = resolve("SteamAPI_ISteamUserStats_RequestCurrentStats")
	procSteamUtilsV010 = resolve("SteamAPI_SteamUtils_v010")
	procISteamUtilsGetAppID = resolve("SteamAPI_ISteamUtils_GetAppID")
	if len(missing) > 0 {
		releaseLibrary()
		return false, "the Steamworks library is missing exports: " +
			strings.Join(missing, ", ")
	}
	var errMsg [steamErrMsgSize]byte
	result := dynlib.Call1(procSteamAPIInitFlat, uintptr(unsafe.Pointer(&errMsg[0])))
	if int32(result) != steamAPIInitResultOK {
		releaseLibrary()
		return false, strings.TrimRight(string(errMsg[:]), "\x00")
	}
	// Enable manual callback dispatch. Must be called after a successful
	// init and before any other manual dispatch call (steam_api.h).
	dynlib.Call0(procSteamAPIManualDispatchInit)
	steamPipe = dynlib.Call0(procSteamAPIGetHSteamPipe)
	friendsIface = dynlib.Call0(procSteamFriendsV017)
	userIface = dynlib.Call0(procSteamUserV023)
	userStatsIface = dynlib.Call0(procSteamUserStatsV012)
	utilsIface = dynlib.Call0(procSteamUtilsV010)
	return true, ""
}

// loadSteamLib loads the first available Steamworks library candidate.
func loadSteamLib() (dynlib.Library, string) {
	if steamLib != 0 {
		return steamLib, ""
	}
	lib, err := dynlib.Open(steamLibCandidates()...)
	if err != nil {
		return 0, err.Error()
	}
	steamLib = lib
	return lib, ""
}

func releaseLibrary() {
	if steamLib != 0 {
		steamLib.Close()
		steamLib = 0
	}
}

func steamShutdown() {
	dynlib.Call0(procSteamAPIShutdown)
	releaseLibrary()
	steamPipe = 0
	friendsIface = 0
	userIface = 0
	userStatsIface = 0
	utilsIface = 0
}

func steamRestartAppIfNecessary(unOwnAppID uint32) bool {
	lib, _ := loadSteamLib()
	if lib == 0 {
		return false
	}
	if !initialized {
		defer releaseLibrary()
	}
	fn, err := lib.Lookup("SteamAPI_RestartAppIfNecessary")
	return err == nil && byte(dynlib.Call1(fn, dynlib.Uint32(unOwnAppID))) != 0
}

func steamRunCallbacks() {
	if steamPipe == 0 {
		return
	}
	dynlib.Call1(procSteamAPIManualDispatchRunFrame, steamPipe)
	var msg callbackMsg
	for {
		if byte(dynlib.Call2(procSteamAPIManualDispatchGetNextCallback, steamPipe, uintptr(unsafe.Pointer(&msg)))) == 0 {
			break
		}
		dispatch := decodeCallback(msg)
		dynlib.Call1(procSteamAPIManualDispatchFreeLastCallback, steamPipe)
		if dispatch != nil {
			dispatch()
		}
		if steamPipe == 0 {
			return
		}
	}
	dynlib.Call0(procSteamAPIReleaseCurrentThreadMemory)
}

func decodeCallback(msg callbackMsg) func() {
	switch msg.iCallback {
	case callbackGameOverlayActivated:
		// GameOverlayActivated_t.m_bActive (uint8) at offset 0; the
		// struct layout is identical under pack(4) and pack(8).
		if msg.pubParam != nil && msg.cubParam >= 1 {
			active := *(*uint8)(msg.pubParam) != 0
			return func() { Callbacks.OnOverlayActivated(active) }
		}
	case callbackUserStatsReceived:
		// UserStatsReceived_t: m_nGameID (uint64)@0, m_eResult
		// (EResult)@8 under both packings.
		if msg.pubParam != nil && msg.cubParam >= 12 {
			gameId := *(*uint64)(msg.pubParam)
			resultCode := *(*int32)(unsafe.Add(msg.pubParam, 8))
			return func() { Callbacks.OnUserStatsReceived(gameId, ResultCode(resultCode)) }
		}
	case callbackUserStatsStored:
		return Callbacks.OnUserStatsStored
	}
	return nil
}

func steamFriendsGetPersonalName() string {
	if friendsIface == 0 {
		return ""
	}
	return dynlib.String(unsafe.Pointer(dynlib.Call1(procISteamFriendsGetPersonaName, friendsIface)))
}

////////////////////////////////////////////////////////////////////////////////
// Steam User                                                                 //
////////////////////////////////////////////////////////////////////////////////

func steamUserIsLoggedOn() bool {
	if userIface == 0 {
		return false
	}
	return byte(dynlib.Call1(procISteamUserBLoggedOn, userIface)) != 0
}

////////////////////////////////////////////////////////////////////////////////
// Steam User Stats                                                           //
////////////////////////////////////////////////////////////////////////////////

func steamUserStatsRequestCurrentStats() bool {
	if userStatsIface == 0 {
		return false
	}
	return byte(dynlib.Call1(procISteamUserStatsRequestCurrentStats, userStatsIface)) != 0
}

////////////////////////////////////////////////////////////////////////////////
// Steam Utils                                                                //
////////////////////////////////////////////////////////////////////////////////

func steamUtilsGetAppID() int64 {
	if utilsIface == 0 {
		return 0
	}
	return int64(uint32(dynlib.Call1(procISteamUtilsGetAppID, utilsIface)))
}
