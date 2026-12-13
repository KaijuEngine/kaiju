//go:build debug && tracefine

/******************************************************************************/
/* tracing_fine.go                                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package tracing

// NewFineRegion starts a region for per-element work, such as one UI
// element's update. It is only recorded in builds tagged both debug and
// tracefine, so ordinary debug traces stay readable with millions of
// elements.
func NewFineRegion(name string) TraceRegion { return NewRegion(name) }
