package main

/*
typedef enum {
    KaijuCancel, KaijuDown, KaijuMove, KaijuUp,
    KaijuHoverEnter, KaijuHoverMove, KaijuHoverExit
} KaijuPhase;
*/
import "C"
import (
	"fmt"
	"os"
	"unsafe"

	"kaijuengine.com/bootstrap"
	"kaijuengine.com/engine"
	"kaijuengine.com/integration_testing"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/windowing"
)

//export KaijuStart
func KaijuStart(layer unsafe.Pointer, width, height C.int, scale C.float) {
	engine.LaunchParams.IntegrationTest = "ios-sphere"
	game, err := integration_testing.IntegrationTestGame(engine.LaunchParams.IntegrationTest)
	if err == nil {
		err = bootstrap.Main(game, windowing.IOSWindow{Layer: layer, Width: int(width), Height: int(height)})
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Kaiju startup:", err)
	}
}

//export KaijuFrame
func KaijuFrame(width, height C.int) {
	windowing.IOSDisplayFrame(int(width), int(height))
}

var actions = [...]hid.StylusActionState{
	C.KaijuCancel:     hid.StylusActionNone,
	C.KaijuDown:       hid.StylusActionDown,
	C.KaijuMove:       hid.StylusActionMove,
	C.KaijuUp:         hid.StylusActionUp,
	C.KaijuHoverEnter: hid.StylusActionHoverEnter,
	C.KaijuHoverMove:  hid.StylusActionHoverMove,
	C.KaijuHoverExit:  hid.StylusActionHoverExit,
}

//export KaijuPointer
func KaijuPointer(id C.longlong, phase C.KaijuPhase, pencil C.int, x, y, pressure, distance C.float) {
	windowing.IOSPointer(int64(id), actions[phase], pencil != 0, float32(x), float32(y), float32(pressure), float32(distance))
}

//export KaijuCancelInput
func KaijuCancelInput() { windowing.IOSCancelInput() }

func main() {}
