package bench

import (
	"time"

	"golang.org/x/sys/windows"
)

func init() {
	processTime = func() (time.Duration, bool) {
		var created, exited, kernel, user windows.Filetime
		err := windows.GetProcessTimes(windows.CurrentProcess(), &created, &exited, &kernel, &user)
		if err != nil {
			return 0, false
		}
		ticks := func(t windows.Filetime) uint64 {
			return uint64(t.HighDateTime)<<32 | uint64(t.LowDateTime)
		}
		// Process times sum all threads, in units of 100 nanoseconds.
		return time.Duration(ticks(kernel)+ticks(user)) * 100 * time.Nanosecond, true
	}
}
