//go:build !uniformmaps

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

type uniformMapEpoch struct{}

func currentUniformMapEpoch() uniformMapEpoch { return uniformMapEpoch{} }
func invalidateUniformMaps()                  {}
