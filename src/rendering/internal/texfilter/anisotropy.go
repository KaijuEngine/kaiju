// Copyright (c) 2015-present Brent Farris. MIT License.

// Package texfilter combines per-view material filtering with desktop overrides.
package texfilter

import (
	"os"
	"runtime"
)

// Sampler descriptors are cached for the device lifetime. Read the override
// once so an environment change cannot alter an existing sampler's identity.
var limit = parseLimit(runtime.GOOS, os.Getenv("KAIJU_MAX_ANISOTROPY"))

// MaxAnisotropy returns zero to keep the backend default or one for trilinear.
func MaxAnisotropy() uint32 { return limit }

// Resolve selects the stricter of the view and process limits. Zero means
// unrestricted. Mobile platforms only apply the view's own setting.
func Resolve(profile int) uint32 { return resolve(profile, limit) }

func resolve(profile int, startup uint32) uint32 {
	switch profile {
	case 1, 2, 4, 8, 16:
		if startup == 0 || uint32(profile) < startup {
			return uint32(profile)
		}
	}
	return startup
}

func parseLimit(platform, value string) uint32 {
	switch platform {
	case "windows", "linux", "darwin":
	default:
		return 0
	}
	switch value {
	case "1":
		return 1
	case "2":
		return 2
	case "4":
		return 4
	case "8":
		return 8
	case "16":
		return 16
	}
	return 0
}
