//go:build android && afterlight_session && surfacegi && gipeak

package gameplay

// Use only the validated launch request for Android pressure shots.
func init() {
	sessionPeakPressure = &pressureTest
	sessionIntervalPeak = requestIntervalPeak
}
