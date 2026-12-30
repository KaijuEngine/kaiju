//go:build !android

package windowing

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"kaijuengine.com/platform/dynlib"
	"kaijuengine.com/rendering"
)

type settingsByteOrder interface {
	binary.ByteOrder
	binary.AppendByteOrder
}

func testSettings(order settingsByteOrder, scale, dpi uint32) []byte {
	b := make([]byte, 12)
	if order == binary.BigEndian {
		b[0] = 1
	}
	order.PutUint32(b[8:], 2)
	for i, key := range []string{"Xft/DPI", "Gdk/WindowScalingFactor"} {
		b = order.AppendUint16(b, 0)
		b = order.AppendUint16(b, uint16(len(key)))
		b = append(b, key...)
		for len(b)%4 != 0 {
			b = append(b, 0)
		}
		b = order.AppendUint32(b, 1)
		b = order.AppendUint32(b, []uint32{dpi * 1024, scale}[i])
	}
	return b
}

func TestXSettingsScale(t *testing.T) {
	for _, order := range []settingsByteOrder{binary.LittleEndian, binary.BigEndian} {
		b := testSettings(order, 2, 168)
		if got, _ := xSettingsScale(b); got != 2 {
			t.Fatal(got)
		}
		for i := range b {
			if got, _ := xSettingsScale(b[:i]); got != 0 {
				t.Fatalf("accepted %d bytes", i)
			}
		}
		if got, _ := xSettingsScale(testSettings(order, 0, 168)); got != 1.75 {
			t.Fatal(got)
		}
		b[12] = 1
		order.PutUint32(b[28:], 0xffffffff)
		if got, _ := xSettingsScale(b); got != 0 {
			t.Fatal("invalid string length")
		}
	}
	for text, want := range map[string]float32{"Xft.dpi: 120": 1.25, "Other: 93\nXft.dpi:\t144\n": 1.5, "Xft.dpi: +Inf": 0, "Xft.dpi: -1": 0, "Xft.dpi: NaN": 0} {
		if got := xResourceScale([]byte(text)); got != want {
			t.Errorf("%q got %v want %v", text, got, want)
		}
	}
	a := xScaling{logicalWidth: 401, logicalHeight: 302}
	if got := a.target(1.75, image.Rect(0, 0, 600, 800)); got != image.Pt(600, 529) {
		t.Fatal(got)
	}
}

func TestX11DesktopScale(t *testing.T) {
	if os.Getenv("KAIJU_TEST_WINDOW") != "1" || rendering.HasUIScaleOverride() {
		t.Skip("requires isolated X server without scale override")
	}
	create := func(auto bool) *Window {
		w := &Window{width: 401, height: 302, automaticScaling: auto}
		w.createWindow("scale", -1, -1, nil)
		if w.fatalFromNativeAPI {
			t.Fatal("cannot open display")
		}
		t.Cleanup(func() {
			if w.handle != nil {
				destroyWindow(w.handle)
			}
		})
		return w
	}
	manager := create(false)
	publish := func(w *Window, dpi uint32) {
		s := w.x11()
		a := &s.scaling
		s.putText(s.id, a.settings, a.settings, string(testSettings(binary.LittleEndian, 0, dpi)))
		if dynlib.Call2(xlib["XGetSelectionOwner"], s.d, a.selection) != s.id {
			dynlib.Call4(xlib["XSetSelectionOwner"], s.d, a.selection, s.id, 0)
			e := xEvent{0: 33, 3: s.d, 4: s.root, 5: a.manager, 6: 32, 8: a.selection, 9: s.id}
			dynlib.Call5(xlib["XSendEvent"], s.d, s.root, 0, 1<<17, uintptr(unsafe.Pointer(&e)))
		}
		w.position() // synchronize the two display connections
	}
	publish(manager, 168)
	w := create(true)
	game := create(false)
	if game.DisplayScale() != 1.75 || game.UIScale() != 1 || game.Width() != 401 {
		t.Fatal("game dimensions or scale changed")
	}
	changes := 0
	w.OnDisplayScaleChanged.Add(func() { changes++ })
	check := func(scale float32, width, height, events int) {
		t.Helper()
		for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
			w.poll()
			if w.isClosed {
				t.Fatal("manager destruction closed the application")
			}
			if w.UIScale() == scale && w.Width() == width && w.Height() == height && changes == events {
				return
			}
		}
		t.Fatalf("got scale %g %dx%d changes %d, want %g %dx%d changes %d", w.UIScale(), w.Width(), w.Height(), changes, scale, width, height, events)
	}
	check(1.75, 702, 529, 0)
	publish(manager, 96)
	publish(manager, 96)
	check(1, 401, 302, 1)
	publish(manager, 168)
	check(1.75, 702, 529, 2)
	replacement := create(false)
	publish(replacement, 144)
	check(1.5, 602, 453, 3)
	s := manager.x11()
	s.putText(s.root, s.scaling.resources, 31, "Xft.dpi: 120\n")
	manager.position()
	destroyWindow(replacement.handle)
	replacement.handle = nil
	check(1.25, 501, 378, 4)
	s.putText(s.root, s.scaling.resources, 31, "Xft.dpi: 96\n")
	manager.position()
	check(1, 401, 302, 5)
	w.setSize(420, 320)
	check(1, 420, 320, 5)
	w.setPosition(w.x11().metric("Width")-420, w.x11().metric("Height")-320)
	w.position()
	w.poll()
	publish(manager, 144)
	check(1.5, 630, 480, 6)
	if w.x+w.width > w.x11().metric("Width") || w.y+w.height > w.x11().metric("Height") {
		t.Fatal("scaled window extends beyond work area")
	}
	w.isFullScreen = true
	publish(manager, 96)
	check(1, 630, 480, 7)
	w.isFullScreen = false
	w.SetUIScaleOverride(1.6)
	w.setSize(480, 360)
	check(1.6, 480, 360, 8)
	publish(manager, 144)
	for deadline := time.Now().Add(time.Second); w.DisplayScale() != 1.5 && time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		w.poll()
	}
	check(1.6, 480, 360, 8)
	w.SetUIScaleOverride(0)
	check(1.5, 480, 360, 9)
	publish(manager, 96)
	check(1, 320, 240, 10)
}

func x11TestEditor(t *testing.T) string {
	t.Helper()
	exe := os.Getenv("KAIJU_TEST_SCALE_EDITOR")
	if exe == "" || os.Getenv("KAIJU_TEST_WINDOW") != "1" {
		t.Skip("requires an editor binary and isolated X server")
	}
	path, err := filepath.Abs(exe)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestX11EditorWithoutDisplay(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, x11TestEditor(t), "--autotest")
	cmd.Dir = "../../.."
	cmd.Env = append(os.Environ(), "DISPLAY=")
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 || !strings.Contains(string(out), "cannot open DISPLAY") {
		t.Fatalf("expected prompt startup failure without DISPLAY, got %v: %s", err, out)
	}
}

// Optional end-to-end test. Only set KAIJU_TEST_WINDOW on an isolated X
// server. The test controls the server's resource database while the actual
// editor process is rendering and taking input.
func TestX11LiveEditorScale(t *testing.T) {
	path := x11TestEditor(t)
	if rendering.HasUIScaleOverride() {
		t.Skip("requires automatic display scaling")
	}
	driver := &Window{width: 32, height: 32}
	driver.createWindow("driver", 0, 0, nil)
	if driver.fatalFromNativeAPI {
		t.Fatal("cannot open display")
	}
	defer destroyWindow(driver.handle)
	setDPI := func(dpi int) {
		s := driver.x11()
		s.putText(s.root, s.scaling.resources, 31, fmt.Sprintf("Xft.dpi: %d\n", dpi))
		driver.position()
	}
	setDPI(96)
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "-integrationtest=display-scale", "-renderthread=false")
	cmd.Dir = "../../.."
	cmd.Env = append(os.Environ(), "KAIJU_TEST_LIVE_SCALE=1")
	cmd.Stderr = os.Stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	scanner := bufio.NewScanner(stdout)
	steps := 0
	for scanner.Scan() {
		line := scanner.Text()
		t.Log(line)
		if strings.Contains(line, "KAIJU_SCALE_READY 1") {
			steps++
			setDPI(168)
		}
		if strings.Contains(line, "KAIJU_SCALE_READY 2") {
			steps++
			setDPI(96)
		}
	}
	if err := scanner.Err(); err != nil {
		cancel()
		t.Error(err)
	}
	if err := cmd.Wait(); err != nil || steps != 2 {
		t.Fatalf("live scale test completed %d transitions: %v", steps, err)
	}
}
