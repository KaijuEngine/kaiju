// Copyright (c) 2015-present Brent Farris. MIT License.

package integration_testing

import (
	"fmt"
	"os"
	"slices"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/display"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/gpu_types"
)

func init() { tests["present-mode"] = testPresentMode }

func testPresentMode(host *engine.Host) {
	time.AfterFunc(40*time.Second, func() {
		fmt.Println("present-mode timed out")
		os.Exit(1)
	})
	if s := host.PresentationStatus(); !s.Supported || s.Requested != display.PresentModeVSync {
		panic(fmt.Sprintf("initial preference missing at Launch: %+v", s))
	}
	createRedSphere(host)
	steps := []display.PresentMode{
		display.PresentModeVSync, display.PresentModeMailbox, display.PresentModeAuto,
		display.PresentModeNoVSync, display.PresentModeVSync, display.PresentModeAuto,
	}
	var check func(*rendering.GPUDevice, engine.RenderFrame)
	check = func(d *rendering.GPUDevice, _ engine.RenderFrame) {
		s := host.PresentationStatus()
		if s.LastError != nil || s.Requested != steps[0] {
			panic(fmt.Sprintf("unexpected presentation status: %+v", s))
		}
		if s.Pending {
			host.RunAfterRender(check)
			return
		}
		fmt.Printf("present-mode %s thread=%t status=%+v\n", d.Backend(), host.RenderThreadActive(), s)
		if d.Backend() == rendering.BackendVulkan {
			modes := d.PhysicalDevice.PresentModes
			want := display.PresentationFIFO
			if s.Requested == display.PresentModeNoVSync && slices.Contains(modes, gpu_types.PresentModeImmediate) {
				want = display.PresentationImmediate
			} else if s.Requested != display.PresentModeVSync && slices.Contains(modes, gpu_types.PresentModeMailbox) {
				want = display.PresentationMailbox
			}
			if s.Active != want {
				panic(fmt.Sprintf("expected %s with modes %v", want, modes))
			}
		} else {
			want := display.PresentationDXGIFlip
			if s.Requested == display.PresentModeVSync {
				want = display.PresentationDXGIVSync
			}
			allowTearing := s.Requested == display.PresentModeNoVSync && os.Getenv("KAIJU_D3D12_TEARING") != "0"
			if d.Backend() != rendering.BackendD3D12 || (s.Active != want && !(allowTearing && s.Active == display.PresentationDXGITearing)) {
				panic(fmt.Sprintf("unexpected backend or policy: %s %s", d.Backend(), s.Active))
			}
		}
		steps = steps[1:]
		if len(steps) == 0 {
			fmt.Println("present-mode passed")
			os.Exit(0)
		}
		host.RunOnMainThread(func() {
			switch steps[0] {
			case display.PresentModeNoVSync:
				host.Window.SetSize(789, 513)
			case display.PresentModeVSync:
				host.Window.SetFullscreen()
			case display.PresentModeAuto:
				if host.Window.IsFullScreen() {
					host.Window.SetWindowed(789, 513)
				}
			}
			if err := host.SetPresentMode(steps[0]); err != nil {
				panic(err)
			}
			host.RunAfterRender(check)
		})
	}
	host.RunAfterRender(check)
}
