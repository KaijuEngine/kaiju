#!/usr/bin/env bash
set -euo pipefail

# Keep Naga outside the checkout and require real SPIR-V validation on each OS.
# The standalone WGSL and GLSL compute outputs both run through Vulkan here.
cp -R ../.github/scripts/naga "$RUNNER_TEMP/material-naga"
npm ci --prefix "$RUNNER_TEMP/material-naga" --ignore-scripts --no-audit --no-fund

# Git Bash prepends its UCRT runtime DLLs to PATH. Loading those alongside
# MSYS2's MinGW64 lavapipe can corrupt the heap on the first compute dispatch.
vulkan_path="$PATH"
if [[ "$RUNNER_OS" == Windows ]]; then
  loader="$(cygpath -u "$KAIJU_VULKAN_LOADER")"
  vulkan_path="${loader%/*}:$PATH"
fi
PATH="$vulkan_path" NAGA_WASI="$RUNNER_TEMP/material-naga/node_modules/naga-wasi-cli/bin/naga.mjs" \
  KAIJU_REQUIRE_SHADER_TOOLS=1 KAIJU_TEST_VULKAN=1 \
  go test -count=1 -v ./materials ./rendering/materialbuild ./rendering/offscreen ./editor/authoring/materialstudio

# Compile the generated starter and documented Go examples with the exported SDK.
go test -count=1 -run '^Test(DocumentedSDKExamples|InputActionRevisions|StarterInputActions|PackagedRuntimePin)$' ./editor/project/project_file_system
go test -count=1 -tags=debug,editor -run '^Test(EditorSources|StagePanelResizeBindings)$' . ./editor/editor_workspace/stage_workspace
go run ./generators/embed_src -tags=debug,editor test -count=1 -run '^TestEditorSources$' .
go test -count=1 -tags=debug,editor,filedrop,rawsrc \
  -run '^Test(RawSourceRoot|InputActionDraft|InputActionsSession|HostInputTick)$' \
  . ./engine ./editor/automation ./editor/editor_workspace/settings_workspace

# Exercise the shared clip sampler, skin buffer layout and Studio preview
# on native desktop runners, including hosts without a physical stylus.
go test -count=1 ./rendering/loaders/... ./framework ./rendering ./registry/shader_data_registry
go test -count=1 -tags=debug,editor,filedrop,rawsrc \
  -run 'TestStudioPose|TestPaintFit|TestPreviewMask|TestMaterialPaintRegionMCP' \
  ./editor/authoring ./editor/editor_workspace/material_workspace ./editor/automation

go test -count=1 -tags=filedrop ./editor/internal/gobuild ./platform/windowing/... ./platform/filesystem ./platform/chrono ./platform/hid ./localization ./platform/power
# Headless UI tests: layout, input, and the guards that keep idle and
# layout-only frames free of heap allocations.
go test -count=1 ./engine/ui/... ./platform/concurrent
# Exercise UDP retries, packet loss and server discovery over loopback.
go test -count=1 ./network/...
go test -count=1 -tags=steam ./platform/steam
go build -tags=steam -o "$RUNNER_TEMP/kaiju-steam" .
# Inspect the checkout directly, without packaging the editor.
go list -deps -tags=debug,editor,filedrop,steam,rawsrc -f '{{.ImportPath}}' . > "$RUNNER_TEMP/kaiju-packages"
if grep -Eq '^(runtime/cgo|github.com/ebitengine/purego)(/|$)' "$RUNNER_TEMP/kaiju-packages"; then
  echo "Unexpected native binding dependency" >&2
  exit 1
fi
if [ "$RUNNER_OS" = Windows ]; then
  # Internal D3D12 passes load DXIL by name, so stale bytecode can run silently.
  go test -count=1 -run '^Test(Stock|LinkedSignatures)$' ./rendering/dxil
  KAIJU_TEST_DIALOG=1 go test -timeout 30s -count=1 -run TestNativeDialogCancel ./platform/filesystem
elif [ "$RUNNER_OS" = macOS ]; then
  CGO_ENABLED=0 go test -count=1 -v ./soloud/backend ./platform/audio
elif [ "$RUNNER_OS" = Linux ]; then
  # Catch startup probes that disconnect the last client before creating the window.
  # Start Xvfb directly since xvfb-run treats an already exited server as an error.
  # Use only Linux's abstract socket so a read-only /tmp/.X11-unix also works.
  read -r display < <(timeout 60s Xvfb -displayfd 1 -nolisten tcp -nolisten unix -terminate)
  DISPLAY=":$display" KAIJU_TEST_WINDOW=1 go test -count=1 -run '^TestX11Window$' ./platform/windowing
  KAIJU_TEST_WINDOW=1 xvfb-run -a --server-args="-screen 0 1280x1024x24 -noreset" \
    go test -tags=filedrop -count=1 -run TestX11 ./platform/windowing
fi
