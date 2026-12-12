/******************************************************************************/
/* integration_test_resize_smoke.go                                           */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package integration_testing

import (
	"fmt"
	"os"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/rendering"
)

func init() {
	tests["resize-smoke"] = IntegrationTestResizeSmoke
}

// Run with VK_LAYER_VALIDATE_SYNC=1 to check each swapchain rebuild.
func IntegrationTestResizeSmoke(host *engine.Host) {
	createRedSphere(host)
	time.AfterFunc(25*time.Second, func() {
		fmt.Println("timed out waiting for presentation after resize")
		os.Exit(1)
	})
	sizes := [][2]int{{800, 600}, {1024, 512}, {720, 540}, {912, 628}, {640, 480}, {1000, 640}, {800, 600}}
	var expected [2]int
	var check func(*rendering.GPUDevice, engine.RenderFrame)
	check = func(device *rendering.GPUDevice, _ engine.RenderFrame) {
		extent := device.LogicalDevice.SwapChain.Extent
		// Some window managers report the new size asynchronously.
		if expected[0] != 0 && (int(extent.Width()) != expected[0] || int(extent.Height()) != expected[1]) {
			host.RunAfterRender(check)
			return
		}
		fmt.Println("presented", extent)
		if len(sizes) == 0 {
			os.Exit(0)
		}
		expected, sizes = sizes[0], sizes[1:]
		host.RunOnMainThread(func() {
			host.Window.SetSize(expected[0], expected[1])
			host.RunAfterRender(check)
		})
	}
	host.RunAfterRender(check)
}
