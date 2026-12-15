# UI Studio foundation

This is the engineering handoff for the native authoring foundation. For usage see [UI Studio](../../editor/ui.md), the [document reference](kui.md), and [automation](../automation_ui.md).

## One document across the editor, agents and games

| Concern | Implementation and invariant | Regression proof |
| --- | --- | --- |
| Authoring source | `engine/ui/kui` parses versioned UTF-8 with byte spans. Keys identify definitions. Instance paths include the component and item keys. | `TestSourceSpans`, `TestComponentExpansion`, `TestBoundedRepeats` |
| Binding and execution | Typed data expands into escaped standards-mode markup. Only the game's `kui.Load` receives the Go callback map. | `TestLoadAndDispatch`, `TestRejectedSources`, `TestBindingsEscapingAndValidation` |
| Editing | `editor/authoring.StudioDocument` owns exact source, immutable dependency snapshots and transaction history. Patch, undo and redo require a matching revision. | `TestStudioSourcePatch`, `TestStudioRejectsBrokenTransactions` |
| Persistence | The snapshot revision covers path, source, component and CSS contents. Save separately rechecks the project, manifest, on-disk baseline and pinned texture hashes. | `TestStudioDependencySnapshot`, `TestStudioSaveReopen`, `TestStudioMCPPersistence` |
| Publishing | Content indexes `.kui` files. Packaging checks reachable dependencies including hidden branches and shared stylesheet textures. Runtime-supplied assets must be reachable separately. | `TestStudioAssetImport`, `TestStudioUIArchive` |
| Style discovery | `css.Catalog` uses the engine property table. The processor-tested label covers only the sample values exercised by the test. Capture reports errors from traced active declarations. | `TestCatalogExamples`, `TestUIRenderVulkan` |
| Agent transactions | `editor/automation` clones a private document per script. Only successful publication changes the session preview. An attached apply rechecks the editor's current source and data before producing one history entry. | `TestStudioSession`, `ui-studio` |
| Native previews | The editor and automation send compiled markup to the same isolated Vulkan worker. Logical viewport, device scale and time are independent of editor dimensions. | `TestUIRenderGuards`, `TestUIRenderCLI`, `TestUIRenderVulkan`, `automation-editor` |

## Reproduce the checks

Run from the repository root on Windows with Go 1.27 and Vulkan available. The integration fixtures create temporary projects. The editor integrations also write screenshots to the working directory.

```powershell
$env:CGO_ENABLED = "0"
Set-Location src
go test -tags="debug,editor,filedrop,rawsrc" ./engine/ui/... ./editor/authoring ./editor/automation ./editor ./editor/project ./editor/project/project_database/content_database ./editor/editor_workspace/ui_workspace ./editor/editor_workspace/content_workspace ./editor/codegen ./automation/mcp ./automation/session ./integration_testing
$env:KAIJU_TEST_VULKAN = "1"
go test -tags="debug,editor,filedrop,rawsrc" ./editor ./editor/automation -run '^TestUIRender' -count=1
go build -tags="debug,editor,filedrop,rawsrc" -o ../ ./
Set-Location ..
.\kaijuengine.com.exe -integrationtest=ui-studio
.\kaijuengine.com.exe -integrationtest=automation-editor
.\kaijuengine.com.exe -integrationtest=workspace-menu-ui
```

The Vulkan regression holds physical width at 320 pixels and changes logical width from 320 to 160. It checks the media rule by pixel color, half-viewport sizing by measured geometry, motion at 500 ms and a deliberately unsupported shadow blur only in the narrow layout. The live test changes a caption and its color, checks preview isolation, applies the proposal, rejects a stale second apply, checks Undo restores both values, then saves the asset.

## Continuing the design

The current workspace is a source and sample-data editor with a rendered still. The visual canvas can use `data-kui-path` and `Result.Nodes` to map painted occurrences to the correct component and authored key. Submit a gesture through `StudioDocument.Patch`. Avoid reconstructing source from expanded HTML or writing a separate style model.

Structured CSS edits support a unique top-level local selector. Preserve complex selectors by editing source until rule-level addressing is available. Binding is a construction-time snapshot. Interactive playback, scenario assertions, review variations and editable motion tracks belong to the visual and verification work that follows.
