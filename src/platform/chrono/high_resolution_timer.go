/******************************************************************************/
/* high_resolution_timer.go                                                   */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package chrono

import "time"

func (t *HighResolutionTimer) Start()                  { t.start() }
func (t *HighResolutionTimer) Stop() (seconds float64) { return t.stop() }

// Elapsed reports time since Start without resetting the counter.
func (t *HighResolutionTimer) Elapsed() time.Duration {
	return time.Duration(t.stop() * float64(time.Second))
}
