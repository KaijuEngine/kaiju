package windowing

/*
#include <stdlib.h>
#include <stdint.h>
enum { KaijuInsert, KaijuBackspace, KaijuDone, KaijuDismiss };
void kaijuShowKeyboard(void *layer, uint64_t session, const char *mode, int multiline, int secure);
void kaijuHideKeyboard(void *layer, uint64_t session);
*/
import "C"

import "unsafe"

var iosKeys iosKeyboard

// ShowSoftKeyboard connects the focused control to the UIKit text responder.
func (w *Window) ShowSoftKeyboard(target TextInputTarget, mode string, multiline, secure bool) {
	if !w.hasNative() || target == nil {
		return
	}
	hint := C.CString(mode)
	defer C.free(unsafe.Pointer(hint))
	var multi, password C.int
	if multiline {
		multi = 1
	}
	if secure {
		password = 1
	}
	C.kaijuShowKeyboard(w.handle, C.uint64_t(iosKeys.begin(target)), hint, multi, password)
}

func (w *Window) HideSoftKeyboard(target TextInputTarget) {
	if w.hasNative() && target != nil {
		if session := iosKeys.end(target); session != 0 {
			C.kaijuHideKeyboard(w.handle, C.uint64_t(session))
		}
	}
}

//export kaijuKeyboardEdit
func kaijuKeyboardEdit(session C.uint64_t, action C.int, text *C.char, length C.int) {
	actions := [...]TextEdit{C.KaijuInsert: TextInsert, C.KaijuBackspace: TextBackspace, C.KaijuDone: TextDone, C.KaijuDismiss: TextDismiss}
	if action < 0 || int(action) >= len(actions) {
		return
	}
	edit := iosEdit{action: actions[action]}
	if text != nil {
		edit.text = C.GoStringN(text, length)
	}
	iosKeys.push(uint64(session), edit)
}
