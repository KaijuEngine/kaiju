// Copyright (c) 2015-present Brent Farris. MIT License.

// Package texfilter shares desktop texture filtering policy across backends.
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
