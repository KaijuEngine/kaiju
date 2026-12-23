// Copyright (c) 2015-present Brent Farris. MIT License.
#include <android_native_app_glue.h>
#include "libkaiju_android.h"

void android_main(struct android_app* state) {
    app_dummy();
    AndroidMain(state);
    if (state->destroyRequested) return;
    // The timed host has exited. Finish the Activity and keep answering the
    // glue's lifecycle messages until Java has released the native window.
    ANativeActivity_finish(state->activity);
    state->onAppCmd = nullptr;
    state->onInputEvent = nullptr;
    while (!state->destroyRequested) {
        android_poll_source* src = nullptr;
        int id = ALooper_pollOnce(-1, nullptr, nullptr, reinterpret_cast<void**>(&src));
        if (id == ALOOPER_POLL_ERROR) break;
        if (id >= 0 && src) src->process(state, src);
    }
}
