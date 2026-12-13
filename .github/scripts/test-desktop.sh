#!/usr/bin/env bash
set -euo pipefail

go test -tags=filedrop ./editor/internal/gobuild ./platform/windowing/... ./platform/filesystem ./platform/chrono ./platform/hid ./localization ./platform/power
# Headless UI tests: layout, input, and the guards that keep idle and
# layout-only frames free of heap allocations.
go test ./engine/ui/... ./platform/concurrent
go test -tags=steam ./platform/steam
go build -tags=steam -o "$RUNNER_TEMP/kaiju-steam" .
go list -deps -tags=debug,editor,filedrop,steam -f '{{.ImportPath}}' . > "$RUNNER_TEMP/kaiju-packages"
if grep -Eq '^(runtime/cgo|github.com/ebitengine/purego)(/|$)' "$RUNNER_TEMP/kaiju-packages"; then
  echo "Unexpected native binding dependency" >&2
  exit 1
fi
if [ "$RUNNER_OS" = Windows ]; then
  KAIJU_TEST_DIALOG=1 go test -timeout 30s -count=1 -run TestNativeDialogCancel ./platform/filesystem
elif [ "$RUNNER_OS" = Linux ]; then
  # Catch startup probes that disconnect the last client before creating the window.
  # Start Xvfb directly since xvfb-run treats an already exited server as an error.
  # Use only Linux's abstract socket so a read-only /tmp/.X11-unix also works.
  read -r display < <(timeout 60s Xvfb -displayfd 1 -nolisten tcp -nolisten unix -terminate)
  DISPLAY=":$display" KAIJU_TEST_WINDOW=1 go test -count=1 -run '^TestX11Window$' ./platform/windowing
  KAIJU_TEST_WINDOW=1 xvfb-run -a --server-args="-screen 0 1280x1024x24 -noreset" \
    go test -tags=filedrop -count=1 -run TestX11 ./platform/windowing
fi
