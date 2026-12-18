# 2D reference scenes

`TestScene2D` generates fresh projects from the scripts here. See
[Seven editable 2D examples](../../../../docs/examples/2d.md) for the
playable examples, controls and the command to generate that subset.
The first seven fixtures use [create.lua](create.lua),
[compose.lua](compose.lua) and [artwork.lua](artwork.lua). Projects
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
.\kaiju-phase0.exe -integrationtest=sprite-workspace
.\kaiju-phase0.exe -integrationtest=sprite-renderer
.\kaiju-phase0.exe -integrationtest=stage-composition
.\kaiju-phase0.exe -integrationtest=sprite-layers
.\kaiju-phase0.exe -integrationtest=sprite-sorting
.\kaiju-phase0.exe -integrationtest=sprite-borders
.\kaiju-phase0.exe -integrationtest=sprite-parts
.\kaiju-phase0.exe -integrationtest=artwork-studio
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
| Mixed | `Content/Mixed.stage` | The foreground rail crosses a rotated block and a sphere in front of a harbor sprite. |
| Sprites | `Content/Sprites.stage` | A raw harbor background, flipped character and second region of `Content/Lights.sprite` share the camera frame. |
| Illustration | `Content/Illustration.stage` | Continuous placement at 16:9 and 4:3 with a fixed camera height. |
| Pan | `Content/Pan.stage` | A moving camera, repeating sky, fixed light and camera-relative light share a 320 × 180 pixel frame. |
| Artwork | `Content/Artwork.stage` | The dialogue and sign share a frame. Changing a character variation and reimporting the source changes its scarf. |

The first three scenes use editable stock primitives. Mixed also imports
`Harbor.png` and assigns it to a Sprite Renderer. Sprites uses three
independent Sprite Renderers and a camera. All use stock materials. Keep the
entity names `Sky`, `Frame` and `Beacon` stable across fixtures.

Use `-run '^TestScene2D$/^Sprites$'` for Gate 1. The test generates
[three small PNG sources](../../scene2d_sprites_test.go), imports them and
[slices the lights](sheet.lua) into two cells. In Details, it changes
Traveler's Opacity from 1 to 0, saves and reopens, restores 1, saves and
reopens again. Both editor and Play must show the gold second cell. The
coat must disappear against the water in the faded state and return in
the baseline. After capture the test expands the shelf and drags both a
raw texture and the first region onto Stage. It checks both bindings and
live validation, then discards those two extra entities.

Use `-run '^TestScene2D$/^(Illustration|Pan)$'` for Gate 2. Both scenes
use the same camera path. Illustration uses higher resolution artwork
with linear filtering. Pan uses the small sprites with nearest filtering.
The editor changes camera Height from 9 to 12 in Illustration and Pixels
Per Unit from 20 to 16 in Pan. It saves, reopens and restores each value,
then saves and reopens again. [composition_play.lua](composition_play.lua)
checks the edited and restored camera in Play. Compare `preview.png` against
`baseline/framing.png` and `aspect.png` against `baseline/aspect.png`.
The second size is 480 × 360 for Illustration and 800 × 480 for Pan.
The temporary edit's game frames are in `reframed/`. The final editor
capture is `editor.png`. An in-memory snap and undo check follows capture.

Both timelines seek to 0.01, 0.06 and 1 second. Illustration preserves each
fractional displacement in the view matrix. For Pan, check `subpixel.png`,
`pixel.png` and `moving.png` against `framing.png`. At 2× scale the world
light must move left by 0, 2 and 40 output pixels. The camera-relative
light stays put. The sun moves 20 pixels in one second. At 800 × 480 the
640 × 360 image stays centered with black bars on all four edges.

Use `-run '^TestScene2D$/^Artwork$'` for Gate 3. [The test](../../scene2d_artwork_test.go)
imports two independent images into Hero.sprite and gives its second layer
a new name and offset. It creates a frame with four-pixel insets on every
side. Dialogue.kui uses the frame's region in CSS and Sign uses the same
region with Nine Slice in Stage. The dialogue width changes from 320 to
400 and back. Check the four `dialogue-*.png` files for unchanged edge widths.

In Stage Details the test changes Traveler's variation from Dressed to Plain
and back across saves and reopens. It then updates the scarf source and
applies a reviewed reimport. The layer ID, name, offset and variation links
must survive. Compare `editor.png` with `artwork.png` inside `dressed/`,
`plain/` and `updated/` for a red, absent and blue scarf respectively. The
sign keeps its filled center and gold borders throughout. Run the three
standalone studio and parts tests above to exercise interactive editing,
inspector choices, picking and overrides.

Each run validates the blank project, creates the Stage, reads it in a live
editor, checks `project.validate`, inspects a component field, captures
the main camera and validates the saved project on disk. Story additionally
changes Width from 16 to 20 in Details, saves, reopens, restores 16 and
reopens again. Both widths are tested in Play. [play.lua](play.lua) seeks,
advances and pauses the Sweep timeline, then returns to time zero for capture.

- `preview.png` is the last 640 × 360 editor camera preview. For the first six projects, `baseline/framing.png`
  and `baseline/checkpoints.json` are the corresponding game frame and state.
  Story and Mixed retain the temporary game frame and projection in `wide/`. Sprites keeps the hidden character comparison in `faded/`.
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
