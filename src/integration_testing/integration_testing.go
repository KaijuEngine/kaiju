/******************************************************************************/
/* integration_testing.go                                                     */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package integration_testing

import (
	"fmt"
	"os"
	"reflect"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/display"
)

var tests = map[string]func(host *engine.Host){}

type IntegrationGame struct {
	presentMode   display.PresentMode
	width, height int
	scaleWindow   bool
	rayPreview    bool
	test          func(host *engine.Host)
}

func IntegrationTestGame(testName string) (*IntegrationGame, error) {
	if test, ok := tests[testName]; ok {
		g := &IntegrationGame{test: test, scaleWindow: testName == "display-scale" || testName == "font-scaled"}
		if testName == "settings-scale-4k" {
			g.width, g.height = 3840, 2160
		}
		if testName == "present-mode" {
			g.presentMode = display.PresentModeVSync
		}
		g.rayPreview = testName == "lighting-workspace" || testName == "lighting-gi" || testName == "ray-bounce"
		warehouse := testName == "bench-warehouse" || testName == "warehouse-lights"
		if testName == "bench-warehouse" {
			// Avoid a 60 Hz presentation cap on systems supporting tearing.
			g.presentMode = display.PresentModeNoVSync
		}
		if testName == "bench-lighting" || testName == "bench-static" || warehouse {
			size := os.Getenv("KAIJU_BENCH_RESOLUTION")
			if warehouse && size == "" {
				size = "1920x1080"
			}
			switch size {
			case "", "1280x720":
				g.width, g.height = 1280, 720
			case "1920x1080":
				g.width, g.height = 1920, 1080
			case "2560x1440":
				g.width, g.height = 2560, 1440
			default:
				return nil, fmt.Errorf("unsupported KAIJU_BENCH_RESOLUTION %q", size)
			}
		}
		if testName == "viewport-benchmark" {
			switch size := os.Getenv("KAIJU_VIEWPORT_RESOLUTION"); size {
			case "", "1920x1080":
				g.width, g.height = 1920, 1080
			case "3840x2160":
				g.width, g.height = 3840, 2160
			default:
				return nil, fmt.Errorf("unsupported KAIJU_VIEWPORT_RESOLUTION %q", size)
			}
		}
		if testName == "temporal-specular" || testName == "temporal-sparkle" || testName == "temporal-static" {
			// Fix the projected ridge spacing for the contrast measurement.
			g.width, g.height = 1280, 720
		}
		if testName == "jungle-traversal" || testName == "jungle-scene" {
			switch size := os.Getenv("KAIJU_JUNGLE_RESOLUTION"); size {
			case "":
			case "1280x720":
				g.width, g.height = 1280, 720
			case "1920x1080":
				g.width, g.height = 1920, 1080
			case "2560x1440":
				g.width, g.height = 2560, 1440
			case "3840x2160":
				g.width, g.height = 3840, 2160
			default:
				return nil, fmt.Errorf("unsupported KAIJU_JUNGLE_RESOLUTION %q", size)
			}
		}
		return g, nil
	}
	return nil, fmt.Errorf("could not find test named %s, perhaps you forgot to build the executable", testName)
}

// Request native pixels before the swapchain and camera are created.
func (g *IntegrationGame) WindowGeometry() (int, int, int, int) { return g.width, g.height, -1, -1 }

func (g *IntegrationGame) AutomaticWindowScaling() bool { return g.scaleWindow }

func (g *IntegrationGame) InitialPresentMode() display.PresentMode { return g.presentMode }

func (g *IntegrationGame) RayTracingPreview() bool { return g.rayPreview }

func (IntegrationGame) PluginRegistry() []reflect.Type { return []reflect.Type{} }

func (g *IntegrationGame) Launch(host *engine.Host) {
	if g.width != 0 && (host.Window.Width() != g.width || host.Window.Height() != g.height) {
		panic(fmt.Sprintf("requested %dx%d, got %dx%d", g.width, g.height, host.Window.Width(), host.Window.Height()))
	}
	g.test(host)
}
