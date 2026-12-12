#!/usr/bin/env bash
set -euo pipefail

go test -tags=filedrop ./editor/internal/gobuild ./platform/windowing/... ./platform/filesystem ./platform/chrono ./platform/hid ./localization ./platform/power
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
  KAIJU_TEST_WINDOW=1 xvfb-run -a go test -count=1 -run TestX11 ./platform/windowing
fi
