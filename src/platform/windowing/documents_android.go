//go:build android

/******************************************************************************/
/* documents_android.go                                                       */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package windowing

/*
#include <android_native_app_glue.h>
#include <stdlib.h>

// Exchange UTF-8 bytes, not JNI's modified UTF-8 strings. A nil request polls
// the activity. No JNI references or Go pointers survive the call.
static int document_exchange(void* handle, const char* request, int length, char** response) {
	struct android_app* app = handle;
	if (!app || !app->activity) return -1;
	ANativeActivity* activity = app->activity;
	JavaVM* vm = activity->vm;
	JNIEnv* env = NULL;
	int state = (*vm)->GetEnv(vm, (void**)&env, JNI_VERSION_1_6);
	if (state == JNI_EDETACHED) {
		if ((*vm)->AttachCurrentThread(vm, &env, NULL) != JNI_OK) return -1;
	} else if (state != JNI_OK) return -1;

	int result = -1;
	if ((*env)->PushLocalFrame(env, 4) != JNI_OK) goto done;
	jclass cls = (*env)->GetObjectClass(env, activity->clazz);
	if (!cls) goto release;
	jmethodID method = (*env)->GetMethodID(env, cls, "kaijuDocuments", "([B)[B");
	if (!method) {
		result = -2;
		goto release;
	}
	jbyteArray input = NULL;
	if (request) {
		input = (*env)->NewByteArray(env, length);
		if (!input) goto release;
		(*env)->SetByteArrayRegion(env, input, 0, length, (const jbyte*)request);
		if ((*env)->ExceptionCheck(env)) goto release;
	}
	jbyteArray output = (*env)->CallObjectMethod(env, activity->clazz, method, input);
	if ((*env)->ExceptionCheck(env)) goto release;
	result = output ? (*env)->GetArrayLength(env, output) : 0;
	if (result > 0) {
		*response = malloc(result);
		if (!*response) {
			result = -1;
			goto release;
		}
		(*env)->GetByteArrayRegion(env, output, 0, result, (jbyte*)*response);
	}
release:
	(*env)->PopLocalFrame(env, NULL);
done:
	if ((*env)->ExceptionCheck(env)) {
		(*env)->ExceptionClear(env);
		if (result != -2) result = -1;
	}
	if (state == JNI_EDETACHED) (*vm)->DetachCurrentThread(vm);
	return result;
}
*/
import "C"

import (
	"errors"
	"unsafe"
)

func (w *Window) documentExchange(request string) (string, error) {
	var input, response *C.char
	if request != "" {
		input = (*C.char)(unsafe.Pointer(unsafe.StringData(request)))
	}
	n := C.document_exchange(w.handle, input, C.int(len(request)), &response)
	if response != nil {
		defer C.free(unsafe.Pointer(response))
	}
	switch n {
	case -2:
		return "", errors.New("Android document bridge missing: regenerate the Android project from the current Kaiju template")
	case -1:
		return "", errors.New("Android document bridge unavailable")
	case 0:
		return "", nil
	default:
		return C.GoStringN(response, n), nil
	}
}

// androidDocumentStart submits one JSON request to the activity. A second
// request is rejected until the previous result is consumed.
func (w *Window) androidDocumentStart(request string) error {
	if request == "" || len(request) > 1<<20 {
		return errors.New("invalid Android document request length")
	}
	message, err := w.documentExchange(request)
	if message != "" {
		return errors.New(message)
	}
	return err
}

// androidDocumentPoll returns an empty string until the result is available.
// A non-empty JSON result is consumed exactly once.
func (w *Window) androidDocumentPoll() (string, error) {
	return w.documentExchange("")
}
