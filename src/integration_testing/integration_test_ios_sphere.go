//go:build ios

package integration_testing

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/filesystem"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/registry/shader_data_registry"
)

func init() {
	tests["ios-sphere"] = func(host *engine.Host) {
		ball := createRedSphere(host)
		// Leave the app running. Capture its own framebuffer so the result can
		// be checked on a device without screen recording or a debugger.
		host.RunAfterFrames(5, func() {
			dir, err := filesystem.ImageDirectory()
			if err != nil {
				slog.Error("Cannot locate application Documents", "error", err)
				return
			}
			frame, err := captureScreenshotImage(host)
			if err != nil {
				slog.Error("Sphere readback failed", "error", err)
				return
			}
			if err := writeScreenshotImage(frame, filepath.Join(dir, "sphere.png")); err != nil {
				slog.Error("Sphere capture failed", "error", err)
				return
			}
			w, h := frame.Bounds().Dx(), frame.Bounds().Dy()
			center := frame.RGBAAt(w/2, h/2)
			if center.R < 128 || center.G > 64 || center.B > 64 || frame.RGBAAt(0, 0) == center {
				slog.Error("Expected red sphere on a contrasting background", "center", center)
				return
			}
			fmt.Println("Kaiju sphere verified", w, h)
			trackSphereInput(host, ball, filepath.Join(dir, "input.json"))
		})
	}
}

// Only record aggregate observations from the engine's public HID state.
type inputReport struct {
	FingerDown, FingerMoved, FingerUp        bool
	MaxFingers                               int
	PencilDown, PencilMoved, PencilUp, Hover bool
	PressureChanged                          bool
}

func trackSphereInput(host *engine.Host, ball *engine.Entity, path string) {
	sd := ball.ShaderData().(*shader_data_registry.ShaderDataStandard)
	var report inputReport
	save := func() {
		data, err := json.Marshal(report)
		if err == nil {
			err = os.WriteFile(path, data, 0600)
		}
		if err != nil {
			slog.Error("Cannot save input check", "error", err)
		}
	}
	save()
	var startPressure float32
	id := host.Updater.AddUpdate(func(float64) {
		before := report
		t, pen := &host.Window.Touch, &host.Window.Stylus
		// ForwardPlaneHit uses the same bottom-origin pixels as Cursor.Position().
		var point matrix.Vec2
		fingers := 0
		for _, p := range t.Pointers {
			switch p.State {
			case hid.TouchActionCancel:
				continue
			case hid.TouchActionUp:
				report.FingerUp = true
				continue
			case hid.TouchActionDown:
				report.FingerDown = true
			case hid.TouchActionMove:
				report.FingerMoved = true
			}
			fingers++
			point = point.Add(matrix.NewVec2(p.X, p.Y))
		}
		report.MaxFingers = max(report.MaxFingers, fingers)
		scale := matrix.Float(1)
		color := matrix.ColorRed()
		active := true
		switch {
		case pen.Pressed() || pen.Held():
			if pen.Pressed() {
				report.PencilDown = true
				startPressure = pen.Pressure
			}
			report.PencilMoved = report.PencilMoved || pen.Moved()
			report.PressureChanged = report.PressureChanged || matrix.Abs(matrix.Float(pen.Pressure-startPressure)) > 0.01
			point = matrix.NewVec2(pen.X, pen.Y)
			color = matrix.ColorCyan()
			scale = 0.35 + 1.5*matrix.Float(pen.Pressure)
		case fingers > 0:
			point = point.Scale(1 / matrix.Float(fingers))
			color = matrix.ColorOrange()
			if fingers > 1 {
				color = matrix.ColorGreen()
			}
		case pen.IsActive() && !pen.Released() && pen.ActionState() != hid.StylusActionHoverExit:
			report.Hover = true
			point = matrix.NewVec2(pen.X, pen.Y)
			color, scale = matrix.ColorCyan(), 0.2
		default:
			active = false
		}
		report.PencilUp = report.PencilUp || pen.Released()
		if before != report {
			save()
		}
		if active {
			if pos, ok := host.PrimaryCamera().ForwardPlaneHit(point, matrix.Vec3Zero()); ok {
				ball.Transform.SetPosition(pos)
			}
		}
		ball.Transform.SetScale(matrix.Vec3One().Scale(scale))
		sd.Color = color
	})
	ball.OnDestroy.Add(func() { host.Updater.RemoveUpdate(&id) })
}
