/******************************************************************************/
/* shader_data_test.go                                                        */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"fmt"
	"math"
	"testing"
)

const testAtlasSize = 256.0

func nearlyEqual(a, b float32) bool {
	return math.Abs(float64(a-b)) < 1e-5
}

func uvRectNearlyEqual(a, b [4]float32) string {
	// The native UI vertex shader converts the stored lower-left origin to atlas rows.
	a[1] = 1 - a[1] - a[3]
	for i := range a {
		if !nearlyEqual(a[i], b[i]) {
			return fmt.Sprintf("%v vs %v", a, b)
		}
	}
	return ""
}

// recomputeFor builds a ShaderData with a CSS background of the given spec and
// recomputes its UVs for an element of w x h against a 256x256 atlas.
func recomputeFor(w, h float32, pos [2]BGDim, size [2]BGDim) ShaderData {
	sd := ShaderData{}
	sd.BgAtlas = true
	sd.BgPos = pos
	sd.BgSize = size
	sd.recomputeBgUVs(w, h, testAtlasSize, testAtlasSize)
	return sd
}

// TestRecomputeBgUVs_SpriteTile checks the canonical sprite-atlas idiom:
// element sized to the tile, natural atlas background-size, negative offsets.
// The 32x32 tile at atlas pixel (128, 64) must map to UV
// x=[0.5, 0.625], y=[0.25, 0.375] (texture rows are stored top-first, so
// v = row/256).
func TestRecomputeBgUVs_SpriteTile(t *testing.T) {
	sd := recomputeFor(32, 32,
		[2]BGDim{{Kind: BGDimLength, Value: -128}, {Kind: BGDimLength, Value: -64}},
		[2]BGDim{{Kind: BGDimAuto}, {Kind: BGDimAuto}})
	want := [4]float32{0.5, 0.25, 0.125, 0.125}
	if diff := uvRectNearlyEqual([4]float32{sd.UVs.X(), sd.UVs.Y(), sd.UVs.Z(), sd.UVs.W()}, want); diff != "" {
		t.Fatalf("sprite tile UVs = %s", diff)
	}
}

// TestRecomputeBgUVs_DefaultNatural checks that background-image alone (no
// size/position) anchors the natural image at the element's top-left: for a
// 128x128 element the visible window is the top-left quarter of the atlas.
func TestRecomputeBgUVs_DefaultNatural(t *testing.T) {
	sd := recomputeFor(128, 128,
		[2]BGDim{}, [2]BGDim{})
	want := [4]float32{0, 0, 0.5, 0.5}
	if diff := uvRectNearlyEqual([4]float32{sd.UVs.X(), sd.UVs.Y(), sd.UVs.Z(), sd.UVs.W()}, want); diff != "" {
		t.Fatalf("natural default UVs = %s", diff)
	}
}

// TestRecomputeBgUVs_ScaledAtlas checks that background-size rescales the full
// image: a 128px background halves every tile, so the 64px tile at (64,64)
// appears at (32,32) size 32 in a 32x32 element.
func TestRecomputeBgUVs_ScaledAtlas(t *testing.T) {
	sd := recomputeFor(32, 32,
		[2]BGDim{{Kind: BGDimLength, Value: -32}, {Kind: BGDimLength, Value: -32}},
		[2]BGDim{{Kind: BGDimLength, Value: 128}, {Kind: BGDimLength, Value: 128}})
	want := [4]float32{0.25, 0.25, 0.25, 0.25}
	if diff := uvRectNearlyEqual([4]float32{sd.UVs.X(), sd.UVs.Y(), sd.UVs.Z(), sd.UVs.W()}, want); diff != "" {
		t.Fatalf("scaled atlas UVs = %s", diff)
	}
}

// TestRecomputeBgUVs_StretchFull checks that background-size equal to the
// element size maps the full image across the element (uv scale 1).
func TestRecomputeBgUVs_StretchFull(t *testing.T) {
	sd := recomputeFor(64, 64,
		[2]BGDim{},
		[2]BGDim{{Kind: BGDimLength, Value: 64}, {Kind: BGDimLength, Value: 64}})
	want := [4]float32{0, 0, 1, 1}
	if diff := uvRectNearlyEqual([4]float32{sd.UVs.X(), sd.UVs.Y(), sd.UVs.Z(), sd.UVs.W()}, want); diff != "" {
		t.Fatalf("full image UVs = %s", diff)
	}
}

// TestRecomputeBgUVs_PercentAndKeywords checks background-position
// percentages (p% aligns the image's p% point with the element's p% point).
// A 32x32 element with a 256px image at 100% 100% shows the image's
// bottom-right 32x32 corner, i.e. atlas tile (224, 224).
func TestRecomputeBgUVs_PercentAndKeywords(t *testing.T) {
	sd := recomputeFor(32, 32,
		[2]BGDim{{Kind: BGDimPercent, Value: 1}, {Kind: BGDimPercent, Value: 1}},
		[2]BGDim{{Kind: BGDimAuto}, {Kind: BGDimAuto}})
	want := [4]float32{0.875, 0.875, 0.125, 0.125}
	if diff := uvRectNearlyEqual([4]float32{sd.UVs.X(), sd.UVs.Y(), sd.UVs.Z(), sd.UVs.W()}, want); diff != "" {
		t.Fatalf("percent position UVs = %s", diff)
	}
}

// TestRecomputeBgUVs_ContainCover checks aspect-preserving sizing modes for a
// non-square element: 100x50 element with a 256x256 image.
func TestRecomputeBgUVs_ContainCover(t *testing.T) {
	// contain: scale 50/256 -> image 50x50 centered horizontally
	// (offset (100-50)*0.5 = 25px), vertically aligned (offset 0).
	sd := recomputeFor(100, 50,
		[2]BGDim{{Kind: BGDimPercent, Value: 0.5}, {Kind: BGDimPercent, Value: 0.5}},
		[2]BGDim{{Kind: BGDimContain}, {Kind: BGDimContain}})
	want := [4]float32{-0.5, 0, 2, 1}
	if diff := uvRectNearlyEqual([4]float32{sd.UVs.X(), sd.UVs.Y(), sd.UVs.Z(), sd.UVs.W()}, want); diff != "" {
		t.Fatalf("contain UVs = %s", diff)
	}
	// cover: scale 100/256 -> image 100x100, vertical crop of 50px
	// (offset (50-100)*0.5 = -25px), horizontal aligned.
	sd2 := recomputeFor(100, 50,
		[2]BGDim{{Kind: BGDimPercent, Value: 0.5}, {Kind: BGDimPercent, Value: 0.5}},
		[2]BGDim{{Kind: BGDimCover}, {Kind: BGDimCover}})
	want2 := [4]float32{0, 0.25, 1, 0.5}
	if diff := uvRectNearlyEqual([4]float32{sd2.UVs.X(), sd2.UVs.Y(), sd2.UVs.Z(), sd2.UVs.W()}, want2); diff != "" {
		t.Fatalf("cover UVs = %s", diff)
	}
}

// TestRecomputeBgUVs_NonSquareTexture checks the row mapping against a
// non-square texture: 64x128 texture, element 32x32, tile at pixel (0, 96)
// (bottom half) of the 64-wide texture.
func TestRecomputeBgUVs_NonSquareTexture(t *testing.T) {
	sd := ShaderData{}
	sd.BgAtlas = true
	sd.BgPos = [2]BGDim{{Kind: BGDimLength, Value: 0}, {Kind: BGDimLength, Value: -96}}
	sd.BgSize = [2]BGDim{{Kind: BGDimAuto}, {Kind: BGDimAuto}}
	sd.recomputeBgUVs(32, 32, 64, 128)
	want := [4]float32{0, 0.75, 0.5, 0.25}
	if diff := uvRectNearlyEqual([4]float32{sd.UVs.X(), sd.UVs.Y(), sd.UVs.Z(), sd.UVs.W()}, want); diff != "" {
		t.Fatalf("non-square texture UVs = %s", diff)
	}
}
