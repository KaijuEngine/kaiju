//go:build debug && editor

package integration_testing

import (
	"fmt"
	"os"
	"time"

	"kaijuengine.com/editor"
	"kaijuengine.com/engine"
	"kaijuengine.com/platform/hid"
)

func init() { tests["texture-compression"] = integrationCompression }

func integrationCompression(host *engine.Host) {
	root := os.Getenv("KAIJU_COMPRESSION_FIXTURE")
	if root == "" {
		panic("Set KAIJU_COMPRESSION_FIXTURE to an isolated project with at least one PNG")
	}
	ed, cleanup, err := editor.IntegrationCloseEditor(host, root)
	if err != nil {
		panic(err)
	}
	if _, ok := ed.Workspace("compression"); ok {
		panic("compression must be a Content modal")
	}
	if err = ed.SelectWorkspace("content"); err != nil {
		panic(err)
	}
	ws, _ := ed.Workspace("content")
	pilot := ws.(interface {
		CompressionTestAction(string, string) (string, bool)
	})
	host.RunAfterFrames(5, func() { pilot.CompressionTestAction("open", "") })
	var selected string
	steps := [][2]string{
		{"escape", ""}, {"closed", ""}, {"inspect", ""}, {"priority", "download"},
		{"view", "difference"},
		{"live", "stage"}, {"show", "original"}, {"show", "candidate"}, {"return", ""},
		{"check", ""}, {"live", "material"}, {"show", "original"}, {"return", ""}, {"check", ""},
		{"close", ""}, {"keep", ""}, {"close", ""}, {"drop", ""}, {"closed", ""},
	}
	start := time.Now()
	cursor := 0
	var next func()
	next = func() {
		status, ok := pilot.CompressionTestAction("", "")
		if time.Since(start) > 90*time.Second {
			panic("timed out in compression dialog: " + status)
		}
		if !ok {
			host.RunAfterFrames(5, next)
			return
		}
		if cursor == len(steps) {
			takeScreenshotToFile(host, "compression_content.png")
			cleanup()
			fmt.Println("texture-compression passed")
			os.Exit(0)
		}
		if cursor == 0 {
			selected, _ = pilot.CompressionTestAction("selected", "")
			takeScreenshotToFile(host, "compression_dialog.png")
		}
		action := steps[cursor]
		if action[0] == "inspect" || action[0] == "check" {
			action[1] = selected
		}
		if action[0] == "keep" {
			takeScreenshotToFile(host, "compression_confirm.png")
		}
		if action[0] == "escape" {
			host.Window.Keyboard.SetKeyDown(hid.KeyboardKeyEscape)
			host.Window.Keyboard.SetKeyUp(hid.KeyboardKeyEscape)
		} else {
			status, _ = pilot.CompressionTestAction(action[0], action[1])
		}
		if action[0] == "show" && status != action[1] {
			panic(status)
		}
		cursor++
		host.RunAfterFrames(12, next)
	}
	host.RunAfterFrames(12, next)
}
