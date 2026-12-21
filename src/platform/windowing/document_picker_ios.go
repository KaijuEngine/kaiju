package windowing

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework UIKit -framework UniformTypeIdentifiers
#include <stdlib.h>
void *kaijuDocumentStart(void *layer, const char *request);
char *kaijuDocumentPoll(void *transfer);
*/
import "C"

import (
	"errors"
	"unsafe"
)

func newDocumentPicker(w *Window) *DocumentPicker {
	if !w.hasNative() {
		return nil
	}
	// UIKit owns the controller. Keep only a retained native transfer handle
	// until Poll consumes its result. No Go memory crosses the async boundary.
	var transfer unsafe.Pointer
	return &DocumentPicker{
		start: func(request string) error {
			data := C.CString(request)
			defer C.free(unsafe.Pointer(data))
			transfer = C.kaijuDocumentStart(w.handle, data)
			if transfer == nil {
				return errors.New("invalid iOS document request")
			}
			IOSCancelInput()
			return nil
		},
		poll: func() (string, error) {
			reply := C.kaijuDocumentPoll(transfer)
			if reply == nil {
				return "", nil
			}
			transfer = nil
			defer C.free(unsafe.Pointer(reply))
			IOSCancelInput()
			return C.GoString(reply), nil
		},
	}
}
