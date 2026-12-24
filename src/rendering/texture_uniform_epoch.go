//go:build uniformmaps

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import "sync/atomic"

// Raw image copies carry no Texture owner. Invalidate all earlier proofs
// without retaining textures or matching handles across devices. Ordinary
// uploads and Texture.WritePixels use separate, owner-aware paths.
type uniformMapEpoch uint64

var rawImageWrites atomic.Uint64

func currentUniformMapEpoch() uniformMapEpoch { return uniformMapEpoch(rawImageWrites.Load()) }
func invalidateUniformMaps()                  { rawImageWrites.Add(1) }
