/******************************************************************************/
/* localization_posix.go                                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

//go:build linux || android || ios

package localization

import "os"

func currentLocalization() string {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if loc := os.Getenv(key); loc != "" {
			return loc
		}
	}
	return ""
}
