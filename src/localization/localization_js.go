//go:build js

/******************************************************************************/
/* localization_js.go                                                         */
/******************************************************************************/
/* Copyright (c) 2015-present Brent Farris, (John 4:13-14)                    */
/******************************************************************************/

package localization

import "syscall/js"

// currentLocalization returns the user's preferred language as reported by the
// browser's navigator.language (e.g. "en-US", "de-DE"). It returns an empty
// string when the API is unavailable so that the caller can fall back to the
// default localization.
func currentLocalization() string {
	navigator := js.Global().Get("navigator")
	if navigator.IsUndefined() || navigator.IsNull() {
		return ""
	}
	language := navigator.Get("language")
	if language.Type() != js.TypeString {
		return ""
	}
	return language.String()
}
