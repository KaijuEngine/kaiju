// Copyright (c) 2015-present Brent Farris. MIT License.

package scene_visibility_test

import (
	"os"
	"testing"

	"kaijuengine.com/rendering/offscreen"
	"kaijuengine.com/rendering/scene_visibility"
)

// Keep the GPU runner outside the package under test. On Windows,
// offscreen imports the D3D12 backend, which uses scene_visibility.
func cellShader(t *testing.T) scene_visibility.CellShader {
	t.Helper()
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1 for a live compute test")
	}
	shader, err := os.ReadFile("../../editor/editor_embedded_content/editor_content/renderer/spv/scene_cells.comp.spv")
	if err != nil {
		t.Fatal(err)
	}
	return func(words []uint32, x, y uint32) error {
		return offscreen.Run(shader, words, x, y)
	}
}

func TestSplitMatricesVulkan(t *testing.T) {
	cellShader(t).CheckSplitMatrices(t)
}

func TestCompactDrawsVulkan(t *testing.T) {
	cellShader(t).CheckCompactDraws(t)
}

func TestCellDispatchVulkan(t *testing.T) {
	cellShader(t).CheckCellDispatch(t)
}

func TestDetailBandsVulkan(t *testing.T) {
	cellShader(t).CheckDetailBands(t)
}
