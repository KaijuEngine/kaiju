# 2D reference scenes

`TestScene2D` creates a fresh Story, Pixel and Mixed project for each run. Its
input is [create.lua](create.lua), shared by editor and game checks. Projects
use the checkout as a custom SDK. Run from the repository root on a desktop
with Vulkan. The test opens editor and game windows and keeps the generated
projects under a unique `.cache/scene2d-*/` directory. It never overwrites an
existing project or reviewed baseline.

```powershell
Set-Location src
go build -tags="debug,editor,filedrop,rawsrc" -o ../kaiju-phase0.exe ./
$env:KAIJU_SCENE2D_EDITOR = (Resolve-Path ../kaiju-phase0.exe).Path
go test -count=1 -timeout=15m -v -tags="debug,editor,filedrop,rawsrc" -run '^TestScene2D$' ./integration_testing
Set-Location ..
.\kaiju-phase0.exe -integrationtest=stage-interactive-tool
.\kaiju-phase0.exe -integrationtest=stage-fly-focus
.\kaiju-phase0.exe -integrationtest=automation-editor
```

Use `-run '^TestScene2D$/^Pixel$'` to isolate one fixture. With the editor
variable unset the test skips, keeping ordinary package tests headless.
The standalone automation-editor test also writes its normal screenshots in
the current directory.

## Shared data and expected checks

| Project | Stage source | Scene invariant |
| --- | --- | --- |
| Story | `Content/Story.stage` | The traveller overlaps the shore. The sun and reflection sit behind the moving mark. |
| Pixel | `Content/Pixel.stage` | A grid with negative coordinates, a gap, a raised ledge and a small walker preserves sharp pixel edges. |
| Mixed | `Content/Mixed.stage` | The foreground rail crosses a rotated block and a sphere in front of the flat backdrop. |

These Phase 0 scenes use editable stock primitives and the built-in basic
material. There are no project materials. Introduce sprite regions and tile
layers as their authoring tools land, keeping a legacy primitive regression
case. Keep the entity names `Sky`, `Frame` and `Beacon` stable across fixtures.

Each run validates the blank project, creates the Stage, reads it in a live
editor, checks `project.validate`, inspects the camera Width field, captures
the main camera and validates the saved project on disk. Story additionally
changes Width from 16 to 20 in Details, saves, reopens, restores 16 and
reopens again. Both widths are tested in Play. [play.lua](play.lua) seeks,
advances and pauses the Sweep timeline, then returns to time zero for capture.

- `preview.png` is the last 640 × 360 editor camera preview. `baseline/framing.png`
  and `baseline/checkpoints.json` are the corresponding game frame and state.
  Story retains the temporary game frame and projection in `wide/`.
- The test checks the horizontal projection coefficient against 2 / Width
  and compares editor and game images using normalized RGBA RMS. It writes
  `diff.png` on a mismatch over 0.025. This permits small antialiasing
  differences. Both images must also show the warm Beacon against the sky at
  the expected location, so a pair of empty frames fails.
- `profile.json` contains the final eight-frame editor render profile.
  Compare `result.metrics.recordMaxMS` on the same machine and build tags.
  This measures the maximum command recording time in that sample. It is
  neither a frame-rate estimate nor a cross-machine performance budget.

## Ownership for parallel work

| Owner | Authoritative files and handoff |
| --- | --- |
| Asset contracts (0A) | Own [coordinate and version contracts](../../../../docs/engine/2d_assets.md) and reimport fixtures. Supply a golden document, migration decision and local-ID rules for each schema change. |
| Stage tools (0B) | Own viewport input, transaction handling, Stage panel contributions and the interactive-tool test. Provide the tool activation and resume hooks to navigation. |
| Navigation (0C) | Own workspace registration, Settings and action definitions. Provide action IDs, parameters, target capabilities and failure cases to the integration owner. |
| Integration (0D) | Own these scenes, shared editor action grants and help tests, live automation tests, acceptance evidence and the roadmap. Review cross-package edits and run the combined checks. |
| Content and SDK integration (0A in this batch) | Own importer and package registration changes, debug and archive readback, and SDK export checks. Run the focused commands in the asset contract before integration. |

Future batches should assign one writer per shared registry or dispatch file.
Keep scenario code here and production tools independent of fixture names.
Update expected captures only after reviewing the source edits in Stage and
Play. Link the run directory and measurements in the coordination record.
