# UI Studio foundation

This is the engineering handoff for the native authoring foundation and the visual workspace. For usage see [UI Studio](../../editor/ui.md), the [document reference](kui.md), and [automation](../automation_ui.md).

## One document across the editor, agents and games

| Concern | Implementation and invariant | Regression proof |
| --- | --- | --- |
| Authoring source | `engine/ui/kui` parses versioned UTF-8 with byte spans. Keys identify definitions. Instance paths include the component and item keys. | `TestSourceSpans`, `TestComponentExpansion`, `TestBoundedRepeats` |
| Binding and execution | Typed data expands into escaped standards-mode markup. Only the game's `kui.Load` receives the Go callback map. | `TestLoadAndDispatch`, `TestRejectedSources`, `TestBindingsEscapingAndValidation` |
| Editing | `editor/authoring.StudioDocument` owns exact source, immutable dependency snapshots and transaction history. Patch, undo and redo require a matching revision. | `TestUIStudioSourcePatch`, `TestUIStudioRejectsBrokenTransactions` |
| Persistence | The snapshot revision covers path, source, component and CSS contents. Save separately rechecks the project, manifest, on-disk baseline and pinned texture hashes. | `TestUIStudioDependencySnapshot`, `TestUIStudioSaveReopen`, `TestUIStudioMCPPersistence` |
| Publishing | Content indexes `.kui` files. Packaging checks reachable dependencies including hidden branches and shared stylesheet textures. Runtime-supplied assets must be reachable separately. | `TestUIStudioAssetImport`, `TestUIStudioArchive` |
| Style discovery | `css.Catalog` uses the engine property table. The processor-tested label covers only the sample values exercised by the test. Capture reports errors from traced active declarations. | `TestCatalogExamples`, `TestUIRenderVulkan` |
| Agent transactions | `editor/automation` clones a private document per script. Only successful publication changes the session preview. An attached apply rechecks the editor's current source and data before producing one history entry. | `TestUIStudioSession`, `ui-studio` |
| Native previews | The editor and automation send compiled markup to the same isolated Vulkan worker. Logical viewport, device scale and time are independent of editor dimensions. | `TestUIRenderGuards`, `TestUIRenderCLI`, `TestUIRenderVulkan`, `automation-editor` |

## II. Visual design

The editor keeps one `StudioDocument` per open definition. The canvas uses the most recent native frame's paths and logical bounds. Selection addresses authored keys while the active occurrence determines which geometry, sample values and matched rules the inspector reads. A committed gesture patches a clone, compiles it against the current data, updates history and requests a new frame. Temporary Style Brush and class previews render the clone without publishing it. The source editor can retain invalid text until it is corrected.

| User action | What to verify | Regression proof |
| --- | --- | --- |
| Pick, zoom, draw and resize | Pointer coordinates map to logical pixels. Repeat occurrences preserve the correct inspector target. Dragging a proportional split preserves its total weight. | `TestCanvasInstanceHitClippingAndOrder`, `TestCanvasWheelKeepsLogicalPixel`, `TestCanvasGuidesAndInsets`, `TestCanvasProportionalSplitAndAuthoredLength`, `ui-design` |
| Paint a frame | Sampling reads the native frame. Source pixel distances and project texture decoding survive a slice edit. | `TestCanvasPixelSampleAndSliceManipulation`, `TestProjectBorderFrame` |
| Group, duplicate and reuse | Subtrees retain their references. Private rules stay independent even after a key is reused. | `TestUIStudioGroupLayers`, `TestUIStudioDuplicatePrivateStyles`, `TestUIStudioDesignReusedLayerKeys`, `TestUIStudioLayerSession` |
| Enter a component and come back | The selected instance supplies inputs. A nested save checks ancestor contracts and sample data. Returning refreshes dependencies and preserves parent history. | `TestLayerExtractAndInstance`, `TestExtractedStyleIsolation`, `TestUIStudioComponentNavigation`, `TestUIStudioNestedSave` |
| Edit paint, themes and responsive states | A local override has the requested state and width condition. Theme tokens and links stay editable. A brush preview preserves source and a stamp preserves bindings. | `TestDesignThemes`, `TestUIStudioDesignScopes`, `TestUIStudioDesignPromotesInlineForState`, `TestUIStudioDesignSession`, `ui-design` |
| Author motion and inspect CSS | A preset is one undoable edit. Selecting its 70% marker loads the exact transform. Native capture measures animation time. The inspector reads the winning declaration and resolved variable. | `TestDesignMotionPresets`, `TestTimelineKeys`, `TestUIRenderVulkan`, `TestUIRenderPlayback`, `ui-design` |
| Play an interaction | A private worker holds scroll, focus and time across pauses. Missing input releases are reconciled on resume. A reference texture stays behind the UI and outside the measured tree. | `TestUIRenderPlayback`, `TestPlaybackResumeReleasesInputsDroppedDuringPause`, `TestUIRenderBackdrop`, `ui-design` |
| Execute the same workflow headlessly | The [example](../../examples/automation/ui_design.lua) checks the focused path, action and exact button widths at 480 and 481 logical pixels, and verifies the revision is unchanged. | `TestUIRenderPlaySession` |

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
.\kaijuengine.com.exe -integrationtest=ui-design
.\kaijuengine.com.exe -integrationtest=ui-studio
.\kaijuengine.com.exe -integrationtest=automation-editor
.\kaijuengine.com.exe -integrationtest=workspace-menu-ui
```

The Vulkan regression holds physical width at 320 pixels and changes logical width from 320 to 160. It checks the media rule by pixel color, half-viewport sizing by measured geometry, motion at 500 ms and a deliberately unsupported shadow blur only in the narrow layout. The live test changes a caption and its color, checks preview isolation, applies the proposal, rejects a stale second apply, checks Undo restores both values, then saves the asset.

Set `KAIJU_UI_STUDIO_SHOTS` to an existing output directory before running `ui-design` to retain the Design, Paint, Styles, theme, Motion, keyframe, drawing, Source, portrait and paused frames. The integration invokes toolbar controls through their event handlers, drives drawing and brush operations with mouse input, and exercises focus and activation with keyboard input. The image checks detect blank frames. Review these captures visually for spacing and legibility.

## Scope of the evidence

Design picking uses clipped axis-aligned boxes and estimates stacking. For obscured or transformed controls use Layers and check input in Play. State preview approximates simple matching rules. Play and `ui.play` exercise native controls and log simulated actions. Project callbacks require the game. Bindings use a construction-time sample. The preview backdrop is a project image. Ambiguous selectors, complex nested rules and shared external stylesheets still require source editing.
