package windowing

/*
#include <android_native_app_glue.h>

// Ask the activity's view to honor Android's haptic preferences. No
// vibrator permission or retained local JNI references are needed.
static int window_haptic_feedback(void* handle) {
	struct android_app* app = handle;
	if (!app || !app->activity) return 0;
	JavaVM* vm = app->activity->vm;
	JNIEnv* env = NULL;
	jint state = (*vm)->GetEnv(vm, (void**)&env, JNI_VERSION_1_6);
	if (state == JNI_EDETACHED) {
		if ((*vm)->AttachCurrentThread(vm, &env, NULL) != JNI_OK) return 0;
	} else if (state != JNI_OK) return 0;

	jboolean accepted = JNI_FALSE;
	if ((*env)->PushLocalFrame(env, 8) != JNI_OK) goto done;
	jobject activity = app->activity->clazz;
	jclass cls = (*env)->GetObjectClass(env, activity);
	if (!cls) goto pop;
	jmethodID getWindow = (*env)->GetMethodID(env, cls, "getWindow", "()Landroid/view/Window;");
	if (!getWindow) goto pop;
	jobject window = (*env)->CallObjectMethod(env, activity, getWindow);
	if ((*env)->ExceptionCheck(env) || !window) goto pop;
	cls = (*env)->GetObjectClass(env, window);
	if (!cls) goto pop;
	jmethodID decor = (*env)->GetMethodID(env, cls, "getDecorView", "()Landroid/view/View;");
	if (!decor) goto pop;
	jobject view = (*env)->CallObjectMethod(env, window, decor);
	if ((*env)->ExceptionCheck(env) || !view) goto pop;
	cls = (*env)->GetObjectClass(env, view);
	if (!cls) goto pop;
	jmethodID perform = (*env)->GetMethodID(env, cls, "performHapticFeedback", "(I)Z");
	if (perform) accepted = (*env)->CallBooleanMethod(env, view, perform, (jint)1); // VIRTUAL_KEY
pop:
	(*env)->PopLocalFrame(env, NULL);
done:
	if ((*env)->ExceptionCheck(env)) {
		(*env)->ExceptionClear(env);
		accepted = JNI_FALSE;
	}
	if (state == JNI_EDETACHED) (*vm)->DetachCurrentThread(vm);
	return accepted == JNI_TRUE;
}
*/
import "C"

// HapticFeedback requests virtual-key feedback on the window thread.
// It returns whether Android accepted the request.
func (w *Window) HapticFeedback() bool {
	return C.window_haptic_feedback(w.handle) != 0
}
