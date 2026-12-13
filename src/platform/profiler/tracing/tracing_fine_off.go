//go:build debug && !tracefine

/******************************************************************************/
/* tracing_fine_off.go                                                        */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package tracing

// NewFineRegion is a no-op unless the build is also tagged tracefine. See
// tracing_fine.go.
func NewFineRegion(name string) TraceRegion { return TraceRegion{} }
