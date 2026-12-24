//go:build gipeak && surfacegi

package gameplay

import (
	"os"
	"runtime"
)

var pressureTest = runtime.GOOS != "android" && os.Getenv("AFTERLIGHT_PRESSURE") == "1"
