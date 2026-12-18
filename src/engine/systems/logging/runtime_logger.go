/******************************************************************************/
/* runtime_logger.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package logging

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"runtime"

	"kaijuengine.com/build"
	"kaijuengine.com/engine/systems/crashreport"
)

type RuntimeLogHandler struct {
	slog.Handler
}

func (e *RuntimeLogHandler) Handle(ctx context.Context, r slog.Record) error {
	if r.Level >= slog.LevelWarn && r.PC != 0 && crashreport.LoggingEnabled() {
		frame, _ := runtime.CallersFrames([]uintptr{r.PC}).Next()
		crashreport.Breadcrumb(fmt.Sprintf("%s %s:%d", r.Level, filepath.Base(frame.File), frame.Line))
	}
	return e.Handler.Handle(ctx, r)
}

func (e *RuntimeLogHandler) Enabled(_ context.Context, level slog.Level) bool {
	if build.Debug {
		return true
	} else {
		return level >= slog.LevelWarn
	}
}

func newLogHandler(w io.Writer, opts *slog.HandlerOptions) slog.Handler {
	if build.Editor {
		return &RuntimeLogHandler{
			Handler: slog.NewTextHandler(w, opts),
		}
	} else {
		return &RuntimeLogHandler{
			Handler: slog.NewJSONHandler(w, opts),
		}
	}
}
