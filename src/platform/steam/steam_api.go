//go:build steam

/******************************************************************************/
/* steam_api.go                                                               */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package steam

import (
	"log/slog"
)

var (
	initialized    = false
	SteamFriends   steamFriends
	SteamUser      steamUser
	SteamUserStats steamUserStats
	SteamUtils     steamUtils
	Callbacks      steamCallbacks
)

type steamFriends struct{}
type steamUser struct{}
type steamUserStats struct{}
type steamUtils struct{}

type steamCallbacks struct {
	OnOverlayActivated  func(bool)
	OnUserStatsReceived func(gameId uint64, resultCode ResultCode)
	OnUserStatsStored   func()
}

func init() {
	Callbacks.OnOverlayActivated = func(b bool) {}
	Callbacks.OnUserStatsReceived = func(gameId uint64, resultCode ResultCode) {}
	Callbacks.OnUserStatsStored = func() {}
}

func IsInitialized() bool { return initialized }

func Initialize() {
	if IsInitialized() {
		return
	}

	ok, detail := steamInit()
	if ok {
		initialized = true
		return
	}
	slog.Error(`Failed to initialize the Steam API, possible reasons are:
- The Steam client isn't running
- The Steam client couldn't determine the App ID of game (check steam_appid.txt)
- Not running under same OS user context
- AppID not owned by the currently logged in Steam Account`)
	if detail != "" {
		slog.Error(detail)
	}
}

func Shutdown() {
	if !IsInitialized() {
		return
	}
	steamShutdown()
	initialized = false
}

func RestartAppIfNecessary(unOwnAppID uint32) bool {
	return steamRestartAppIfNecessary(unOwnAppID)
}

func RunCallbacks() { steamRunCallbacks() }

////////////////////////////////////////////////////////////////////////////////
// Steam Friends                                                              //
////////////////////////////////////////////////////////////////////////////////

func (s steamFriends) GetPersonalName() string {
	if !initialized {
		return ""
	}
	return steamFriendsGetPersonalName()
}

////////////////////////////////////////////////////////////////////////////////
// Steam User                                                                 //
////////////////////////////////////////////////////////////////////////////////

func (s steamUser) IsLoggedOn() bool {
	if !initialized {
		return false
	}
	return steamUserIsLoggedOn()
}

////////////////////////////////////////////////////////////////////////////////
// Steam User Stats                                                           //
////////////////////////////////////////////////////////////////////////////////

func (s steamUserStats) RequestCurrentStats() bool {
	if !initialized {
		return false
	}
	return steamUserStatsRequestCurrentStats()
}

////////////////////////////////////////////////////////////////////////////////
// Steam Utils                                                                //
////////////////////////////////////////////////////////////////////////////////

func (s steamUtils) GetAppID() int64 {
	if !initialized {
		return 0
	}
	return steamUtilsGetAppID()
}
