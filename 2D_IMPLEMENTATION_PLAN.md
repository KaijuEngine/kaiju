# Kaiju 2D implementation plan

Track freeform, grid-based and mixed 2D/3D development in one roadmap. The first major target is **Phases 0–5**. It covers placing a single illustration, animating a scene and painting a multi-layer level. The remaining phases extend those workflows for production.

## Release milestones

| Milestone | Required phases | Demonstration |
| --- | --- | --- |
| 2D Foundations | 0–2 | Compose an illustrated scene and pan across pixel art |
| 2D Authoring | 3–4 | Animate a layered character, dialogue panel and camera |
| 2D Worlds | 5–6 | Paint an orthogonal, isometric or hexagonal world |
| 2D Gameplay | 7 | Play a platformer and interact with illustrated hotspots |
| 2D Rendering | 8 | Combine sprites, lights, shadows and editable effects |
| 2D Characters | 9 | Animate a deformable character with a reusable rig |
| 2D Ecosystem | 10–11 | Ship a narrative plugin and verify packaged examples |

## Working in parallel

Phase numbers describe delivery order. Effort is likely medium for phases 0 and 2, medium to large for 10, very large for 9 and large for the rest. Revisit estimates after the first demonstrations. **Work packages are the units of delegation.** Each package lists its direct prerequisites. Start independent packages together. A prerequisite is satisfied when its relevant interface and tests are integrated, even if the full phase demonstration is still pending. Prototype against an agreed fixture earlier if useful. Keep dependent tasks open until verified together.

1. The coordinating agent selects ready packages, checks local changes and assigns each subagent a package ID, owned files, required interfaces and acceptance tests. Record active assignments in the table below or in the coordinating task.
2. Give one agent ownership of each shared file per batch. In particular, coordinate Stage input, content registration, workspace registration, asset serialization and automation dispatch. Other agents can implement separate packages and supply registration changes to the owner.
3. Each subagent returns task IDs, changed paths, interface changes, test results, evidence and blockers. Keep unrelated changes intact. Flag conflicting assumptions before changing another package's contract.
4. The coordinator integrates shared changes, runs cross-package tests and updates this checklist. Keep one writer for this file. Check individual tasks only after verification. Check each phase gate after its demonstration and the common checks below pass.
5. Use package IDs for assignments and task IDs such as `1A.1` for progress reports. Keep task IDs stable. Append new IDs when splitting tasks. Record blockers, approved exceptions and remaining verification beside the affected item.

| Package | Agent | Owned paths | Status or blocker | Evidence / PR |
| --- | --- | --- | --- | --- |
| | | | | |

### Suggested first assignments

| Batch | Independent assignments | Coordinator focus |
| --- | --- | --- |
| First | 0A asset conventions, 0B Stage modes, 0C workspace navigation | Own 0D fixtures and integration, agree on shared interfaces |
| Once 0A is ready | 1A sprite runtime, 1B sprite documents, 7A physics evaluation | Lock reference and coordinate fixtures, reconcile shared types |
| As 1A and 1B land | 1C Sprite Studio, 1D Content integration, 2B camera tools as their dependencies land | Connect workspace actions, review editor and Play parity |
| After 1C | 2A freeform tools, 3A borders, 4A clips, 5A tile storage | Schedule by available slots and keep Stage changes serialized |

### Keep the UI simple

- **Stage** owns placement and spatial editing. Keep Hierarchy, viewport, Details and the shelf in predictable locations. A temporary tool can replace controls and must restore them on exit.
- **Sprite Studio** owns source artwork, regions, borders, layers, frame clips, tilesets, geometry and rigs. Show applicable modes and offer others through Add.
- **Animation** owns property tracks and multi-entity sequences. A single frame clip stays easy to edit inside Sprite Studio.
- **Content** owns importing and packing. **Material Studio**, **Lighting**, **UI**, **VFX** and **Settings** retain their existing responsibilities. Dialogue is an optional plugin.
- Freeform placement works with snapping off. Grid tools appear when invoked. Workspace presets only affect editor presentation. A project can mix sprites, tilemaps and meshes.

### Common checks for every phase gate

Apply the relevant checks to every package. Follow [AGENTS.md](AGENTS.md) and record the results with the gate. Report pre-existing issues separately. Leave a gate open if an in-scope check cannot run or needs an unapproved exception.

- Put portable edits in [authoring](src/editor/authoring). Expose shared operations through [automation](docs/engine/automation.md#extend-automation), with help, permission checks, error cases and tests in applicable headless, attached editor and game sessions.
- Test serialization, invalid inputs, undo/redo, cancellation, locked objects, duplication and reopening as applicable. Cover essential editor interactions in [integration testing](src/integration_testing). Preserve existing sprite APIs, timelines, UI documents and stages.
- For existing game fixtures, run `kaiju validate --project DIR` before edits and after the final save. Inspect live `project.validate` or File → Validate authoring, then recheck from disk. Record affected paths and editable/total material counts.
- Round-trip each changed asset kind in its actual authoring tool. Edit a meaningful value, save, reopen, confirm, restore, save and reopen. Check representative inspector edits in Play and compare editor and game captures for scene changes.
- Keep generated or imported art editable. Verify material graphs, exposed controls and instance responses in Material Studio. Keep scenery selectable in Stage, attach inspectable components and use typed Stage references with required components where applicable.
- Keep game rules, input schemes and example behaviors in the relevant project. Update documentation, record performance changes and link test commands, captures and approved exceptions.

## Phase 0 — Shared architecture and contextual editing

### 0A · Asset and coordinate contracts · Verified

- [x] **0A.1** Specify source pixels, UV origins, pivots, world units, pixels per unit, grid coordinates and deterministic sorting. Add conversion fixtures covering flipped and trimmed sprites.
- [x] **0A.2** Define versioned asset schemas and stable region, tile and layer IDs. Evaluate proposed `.sprite`, `.tileset`, `.anim`, `.sequence`, `.atlas` and `.rig` extensions against Content and export conventions.
- [x] **0A.3** Define rename, move, reslice, reimport and missing-reference behavior. Preserve matched IDs and report ambiguous replacements before applying changes.
- [x] **0A.4** Keep authored definitions under Content and rebuildable products in `.kaiju/`. Specify packaging, cache invalidation and compatibility tests.

### 0B · Stage interaction · Verified

- [x] **0B.1** Extend [InteractiveViewportTool](src/editor/editor_stage_manager/editor_stage_view/editor_stage_view.go) with optional toolbar, Details, shelf, overlay and shortcut contributions.
- [x] **0B.2** Define input ownership, focus loss, brush transactions, cancellation, undo, selection changes, workspace switches and cleanup.
- [x] **0B.3** Exercise the lifecycle with a small test tool, including pinned Details, collapsed panels and maximized view. Restore prior tools, focus and shelf state.

### 0C · Workspace navigation · Verified

- [x] **0C.1** Extend the [workspace registry](src/editor/editor_workspace_registry/registry.go) and Settings with customizable General, 2D, Visual Novel and Pixel Art visibility presets.
- [x] **0C.2** Support opening a specific asset or subregion through Content, Details and the command palette. Distinguish hidden tabs from disabled workspaces.
- [x] **0C.3** Restore selection, camera, active layer, brush and unsaved drafts when returning from related assets. Define safe behavior if the target was deleted.

### 0D · Integration fixtures · Verified

- [x] **0D.1** Establish illustrated story, pixel adventure and mixed 2D/3D test projects, with baseline validation, captures, repeatable play checks and representative performance measurements.
- [x] **0D.2** Define shared test data and ownership for registration, schema changes, editor actions, automation and packaged SDK checks.

### Phase acceptance

- [x] **Gate 0** — Demonstrate tool activation and restoration, asset identity across changes and unchanged ordinary Stage interaction.

#### Phase 0 evidence

- **0A** — [Asset contracts and test commands](docs/engine/2d_assets.md). Coordinate tests passed with standard and F64 builds. Reimport preserved unique matches and flagged ambiguity. A PNG retained its Content ID across a rename, move, edit, cache rebuild, Go export and debug/archive reads. The six document types have contracts here. Their individual importers land in later phases.
- **0B** — [Stage tool integration](src/integration_testing/integration_test_stage_interactive_tool.go) and `stage-fly-focus` passed on Vulkan. Verified Escape, focus, shelf filters, pinned and collapsed panels, maximized view and ordinary navigation. Unit tests covered one undo per stroke, cancellation and resuming a test brush on its saved layer.
- **0C** — [Workspace presets and asset visits](docs/editor/settings.md#workspaces). Tested hidden and disabled workspaces, draft protection, subregion targeting, deleted targets, camera and selection recovery. The attached `automation-editor` test opened a saved UI document from Stage and returned. The future Sprite Studio destination was exercised with a test workspace.
- **0D** — [Reference projects, ownership and reproduction steps](src/integration_testing/testdata/scene2d/README.md). All three fresh projects passed initial, live and final disk validation. Each uses stock primitives with **0/0** editable/total project materials. Story's camera Width changed in Details from 16 to 20, survived saving and reopening, then returned to 16 on another save and reopen. Play verified both projections and timeline playback. No authoring exceptions.

Windows Vulkan baseline with the checkout as the custom SDK. Each run retains camera previews, game screenshots, checkpoints and profiles under its own ignored `.cache/scene2d-*/` directory. The editor and Play comparison uses normalized RGBA RMS at 640 × 360, with a limit of 0.025. Recording times cover eight editor frames and are observations for this machine.

| Saved source | Entities | Editor vs Play RMS | Maximum recording time (ms) |
| --- | ---: | ---: | ---: |
| Story/Content/Story.stage | 18 | 0.01159 | 1.237 |
| Pixel/Content/Pixel.stage | 69 | 0.00000 | 1.199 |
| Mixed/Content/Mixed.stage | 8 | 0.01226 | 1.223 |

## Phase 1 — First-class sprites and Sprite Studio

### 1A · Sprite runtime and Stage components · Needs 0A

- [x] **1A.1** Audit [existing sprite APIs](src/engine/systems/visual2d/sprite), including clip serialization and playback. Separate drawing from entity ownership so a renderer uses the authored Stage entity and transform.
- [x] **1A.2** Implement a Sprite Renderer component with texture or region, size, pivot, tint, opacity, flips, draw mode, sorting layer, order and material overrides.
- [x] **1A.3** Verify parenting, activation, teardown, picking, bounds, transparency, camera culling and legacy Go-created sprites.

### 1B · Sprite documents · Needs 0A

- [x] **1B.1** Implement document loading, validation, saving, reference resolution and repeatable runtime conversion.
- [x] **1B.2** Implement single-image, rectangle, grid and transparency-based slicing. Support margins, offsets, spacing, whitespace trimming and preserved pivots.
- [x] **1B.3** Add batch naming, duplication, pixel density and region edits with undo and safe reslice previews.

### 1C · Sprite Studio · Needs 0C, 1B

- [x] **1C.1** Register the workspace with a region list, zoomable source canvas and Details. Add transparency, pixel grid, selection guides, numeric editing and region previews.
- [x] **1C.2** Connect slicing and pivot tools to the shared document operations. Keep unfinished edits intact during navigation.

### 1D · Content and Stage handoff · Needs 1A, 1B

- [x] **1D.1** Create sprite definitions from textures, expand regions in Content, generate thumbnails and report references or missing regions.
- [x] **1D.2** Support dragging a single image or region onto Stage and reopening its definition from Details. Verify references in packaged builds.

### Phase acceptance

- [x] **Gate 1** — Import a background, character and sprite sheet. Place them freely, change properties, save, reopen and run the scene.

#### Phase 1 evidence

- **1A** — [Sprite Renderer](docs/editor/stage.md#sprite-renderer) and [Vulkan integration test](src/integration_testing/integration_test_sprite_renderer.go). Verified draw order, GPU picks, hierarchy visibility, movement out of view and back, detach and teardown. Legacy clip, binding, bounds and renderer tests passed. Picking uses the trimmed rectangle, including any transparent pixels inside it. Custom materials control blending and must use vertex color for tint and opacity.
- **1B** — [Document format](docs/engine/2d_assets.md) and [authoring tests](src/editor/authoring/sprite_test.go). Checked four slice modes, stable IDs, trim, pivot retention, undo, conflicts, stale writes and deterministic conversion. [Automation tests](src/editor/automation/sprite_test.go) verify read access, save permissions, removal confirmation and rollback after script failure.
- **1C** — [Sprite Studio](docs/editor/sprite_studio.md) and [live workspace test](src/integration_testing/integration_test_sprite_workspace.go). Created `Content/Pair.sprite` from `Content/Pair.png`, sliced two regions, opened the second from Details, changed Pivot X from 16 to 7, checked undo and redo, saved, reopened, restored 16, saved and reopened. A competing visit preserved the draft and returning restored Stage selection.
- **1D** — [Scene test and reproduction steps](src/integration_testing/testdata/scene2d/README.md). Expanded the shelf and dragged a full image and an individual region in 2D view. Verified thumbnail crops, reference searches, GUID changes and missing-region diagnostics. The [archive test](src/editor/project/sprite_archive_test.go) follows the Stage binding through the region to its texture in a release package and rejects a missing region.
- **Gate 1** — Imported `Content/Harbor.png`, `Content/Traveler.png` and `Content/Lights.png`. Saved the second region of `Content/Lights.sprite` and two free-positioned whole images in `Content/Sprites.stage`. The blank project, live Stage and reopened files passed validation with four final entities, five components and **0/0** editable/total project materials. All surfaces use stock materials. No authoring exceptions.

Traveler's Opacity changed in Details from 1 to 0 and back to 1 across saves and reopens. Play showed the same change and played the Beacon timeline. A Windows Vulkan run measured editor vs Play RMS **0.00097** hidden and **0.00101** restored at 640 × 360. Maximum command recording times over eight editor frames ranged from 1.360 to 3.555 ms hidden and 1.561 to 1.917 ms restored across two runs. The final local run in `.cache/scene2d-334738929/` includes `sprite-workspace.png`, `Sprites/preview.png`, `Sprites/production.png`, both Play checkpoints and the final render profile.

## Phase 2 — Freeform composition and cameras

### 2A · Stage composition · Needs 0B, 1A

- [x] **2A.1** Add rectangle selection, resize and pivot handles, edge and center alignment, equal distribution, overlap cycling and optional alpha-aware picking.
- [x] **2A.2** Add guides and independent snapping to edges, centers, camera bounds, rotations and grids. Preserve unrestricted positioning.
- [x] **2A.3** Implement named sorting layers, groups, optional Y sorting and sort origins. Support locking, isolation and draw order inspection.

### 2B · Cameras and backgrounds · Needs 0A, 0D

- [x] **2B.1** Extend the [orthographic camera](src/engine_entity_data/engine_entity_data_camera/camera_entity_data.go) with reference size, fit policies, aspect previews, safe areas and framing guides.
- [x] **2B.2** Add optional pixel-perfect projection, integer scaling, overscan, letterboxing and independent camera and sprite snapping. Keep simulation transforms continuous.
- [x] **2B.3** Add editable parallax, repeating backgrounds and camera-relative placement. Test camera motion and resizing across aspect ratios.

### Phase acceptance

- [x] **Gate 2** — Compare an illustrated composition at multiple aspect ratios with a moving pixel-art scene. Verify smooth freeform placement and stable pixel alignment.

#### Phase 2 evidence

- **2A.1–2** — [Compose in Stage](docs/editor/stage_composition.md) appears in 2D view. [Vulkan input checks](src/integration_testing/integration_test_stage_composition.go) exercised the toolbar, rectangle selection, overlap cycling, alpha picking, resize, pivot, alignment, undo, guides and rotation and camera snapping. The test invokes menu choices through shared callbacks. [Layout tests](src/editor/composition/) cover equal gaps and independent snapping. Alpha picking reads source pixels and falls back to the rectangle if decoding fails.
- **2A.3** — [Layer controls](docs/editor/stage.md#sprite-layers-and-draw-order) and [live menu tests](src/integration_testing/integration_test_sprite_layers.go) cover order inspection, lock, undo, redo and isolation. Locks persist on existing members. Isolation is temporary. [GPU picking and sorting](src/integration_testing/integration_test_sprite_sorting.go) tracked moving sprites and excluded locked or hidden ones.
- **2B.1–2** — [Camera controls](docs/engine/camera2d.md) and [framing tests](src/engine_entity_data/engine_entity_data_camera/framing_test.go) cover reference sizes, aspect policies, paused resizes, snapping and overscan. [Vulkan checks](src/editor/automation/camera_framing_test.go) sampled both sides of all four letterbox edges in production and geometry captures. Safe area and thirds guides remain in Stage. [Automation tests](src/editor/automation/composition_test.go) check headless and attached layout operations, locks and rollback.
- **2B.3** — With one world unit of camera travel, the world light moved 40 output pixels, the repeating sky moved 20 and the camera-relative light stayed fixed. Repetition uses the default sprite material. Stage bounds describe one tile.
- **Gate 2** — [All six reference projects](src/integration_testing/testdata/scene2d/README.md) passed on Windows Vulkan. The new `Content/Illustration.stage` and `Content/Pan.stage` each have five entities, six components and **0/0** editable/total project materials. All surfaces use stock materials. Blank projects, live Stage and reopened files passed validation. No authoring exceptions.

In Details, changed Illustration Height from 9 to 12 and Pan Pixels Per Unit from 20 to 16. Saved, reopened, restored each value, saved and reopened again. Play confirmed both projections. [The same camera path](src/integration_testing/testdata/scene2d/composition_play.lua) preserved the simulation positions 0.01, 0.06 and 1. Illustration showed those fractional displacements. Pan displayed 0, 0.05 and 1 with integer scaling. The 800 × 480 production capture kept the 640 × 360 picture centered.

| Scene | Output sizes | Editor vs Play RMS, edited | RMS, restored |
| --- | --- | --- | --- |
| Illustration | 640 × 360 and 480 × 360 | 0.00507 and 0.00501 | 0.00614 and 0.00634 |
| Pan | 640 × 360 and 800 × 480 | 0.01250 and 0.01232 | 0.00265 and 0.00174 |

Local evidence is in `.cache/scene2d-1655607828/` under each scene, including `editor.png`, `preview.png`, `aspect.png`, the Play checkpoints and `Pan/production.png`. The Compose test writes `.cache/integration_test_stage_composition.png`.

## Phase 3 — Scalable and layered artwork

### 3A · Nine-slicing · Needs 1A, 1B, 1C

- [x] **3A.1** Extract reusable source-pixel guide math and interactions from [UI canvas slicing](src/editor/editor_workspace/ui_workspace/canvas_paint.go). Preserve existing CSS and per-element overrides.
- [x] **3A.2** Implement Borders mode with draggable and numeric guides, independent axes, stretch, repeat, mirrored repeat, center fill, resize preview and minimum-size feedback.
- [x] **3A.3** Use the same region-relative borders in world sprites and UI. Verify trimmed and packed regions, small destinations, inherited values and overrides.

### 3B · Layers and variations · Needs 1A, 1C

- [x] **3B.1** Compose layers from independent images or regions with offsets, pivots, visibility, tint, opacity and order.
- [x] **3B.2** Author named variations in Sprite Studio. Expose variation and layer choices in Stage Details, preserving stable references on reimport.

### 3C · Artwork import · Needs 1B, 1D

- [x] **3C.1** Import independent images and Aseprite export metadata, including tags and timing. Evaluate direct source import separately.
- [x] **3C.2** Import layered PSD artwork into the 3B model, retaining names, offsets and document coordinates. Report unsupported effects and blending modes.
- [x] **3C.3** Preview reimport differences and verify manually authored overrides survive changed source art.

### Phase acceptance

- [x] **Gate 3** — Reuse a border definition on a dialogue box and world object. Change a character variation, update the source and verify both consumers after reopening.

#### Phase 3 evidence

- **3A** — [Sprite borders](docs/editor/sprite_borders.md) and [live studio test](src/integration_testing/integration_test_sprite_borders.go). Dragged a Sprite Studio guide from 8 to 5 pixels, checked undo and redo, then saved, reopened, edited to 9, restored 5 and reopened. UI Studio changed one element's local slice from 5 to 9 and back through Paint while a second panel inherited the sprite. Sampling tests covered packed and trimmed sources, small destinations, independent repeat modes and hollow centers. [World rendering tests](src/engine_entity_data/engine_entity_data_sprite/parts_test.go) also covered flips and local overrides.
- **3B** — [Sprite Studio layers](docs/editor/sprite_studio.md#compose-a-character) and [live layer test](src/integration_testing/integration_test_artwork_studio.go). Changed Offset X from 48 to 42 and back, renamed Dusk to Moonrise and back, checked visibility, undo, redo and persistence. [Stage tests](src/integration_testing/integration_test_sprite_parts.go) exercised Variation, Layer, source reload, stable selections, picking and seam-free filtering.
- **3C** — [Artwork imports](docs/engine/artwork_import.md) and [import tests](src/editor/authoring/artwork_test.go). Verified independent textures, Aseprite JSON timing and tags, layered 8-bit RGB PSD files, warnings, stale previews, override retention and reimport. Direct Aseprite source decoding was evaluated and deferred. Use exported JSON and a sheet. Unsupported PSD effects and blend modes are reported. [Automation tests](src/editor/automation/artwork_test.go) checked permissions and rollback. [Archive checks](src/editor/project/sprite_archive_test.go) covered hidden textures, UI references and missing regions.
- **Gate 3** — [All seven projects](src/integration_testing/testdata/scene2d/README.md) passed on Windows Vulkan. In the new project, `Content/Dialogue.kui` and Sign in `Content/Artwork.stage` both used the box region from `Content/Frame.sprite`. Dialogue width changed from 320 to 400 and back across saves and reopens. Both horizontal borders stayed four pixels wide. Details switched Traveler from Dressed to Plain and back. After updating `Content/Scarf.png`, reimport preserved the Ribbon layer ID, offset and variation links in `Content/Hero.sprite`.

The blank project, live Stage and final files passed validation with three entities, three components and **0/0** editable/total project materials. All surfaces use stock materials. No authoring exceptions. The 640 × 360 editor vs Play RMS values were **0.00070** dressed, **0.00068** plain and **0.00070** after reimport. The final production and Play PNGs matched byte-for-byte. Maximum command recording time over eight final editor frames was 2.617 ms. Local evidence is in `.cache/scene2d-954010196/Artwork/` and `.cache/` contains `artwork-studio.png`, `artwork-preview.png`, `integration_test_sprite_borders.png` and `integration_test_ui_borders.png`.

## Phase 4 — Animation and sequencing

### 4A · Frame animation · Needs 1A, 1C

- [x] **4A.1** Add an Animate mode with region drag-and-drop, per-frame holds, FPS, looping, ping-pong, onion skinning and playback preview.
- [x] **4A.2** Add frame events and attachment points. Verify existing sprite sheets and imported Aseprite timing against runtime playback.

### 4B · Typed tracks · Needs 0A, 0C

- [x] **4B.1** Extend [transform timelines](docs/engine/automation_animation.md) while retaining existing per-entity clips, sampling, playback and automation.
- [x] **4B.2** Define animatable field bindings, interpolation for continuous values and stepped keys for discrete values. Handle missing bindings and conflicts with physics or gameplay.
- [x] **4B.3** Implement the Animation workspace with target list, Stage preview, timeline, keyframe inspector, scrubbing and non-destructive preview restoration.
- [x] **4B.4** Connect sprite region, tint, opacity, variation, material, camera, light, audio and explicitly animatable component properties as their owning features land.

### 4C · Scene sequences · Needs 4B

- [x] **4C.1** Add reusable clips, typed multi-entity bindings, nested sequences with cycle detection, playback speed, Bézier paths, audio and event tracks.
- [x] **4C.2** Define event behavior for seeking, replay and looping. Test duplication, rebinding and restoration after interrupted previews.

### 4D · UI presentation · Needs 0D

- [x] **4D.1** Add Unicode-aware text reveal that preserves full layout, with rich text, localization and instant completion checks.
- [x] **4D.2** Support animated portraits, fades and transitions in UI. Check responsive layouts, keyboard and controller navigation.

### Phase acceptance

- [x] **Gate 4** — Play a walk and jump clip. Then show an illustrated entrance, expression change, camera move, sound and dialogue reveal driven by authored tracks.

#### Phase 4 evidence

The tagged regression run passed in 47 packages, including editor automation, Stage, renderer, runtime, archive and SDK tests. The [Animation workspace](docs/editor/animation.md) stays hidden on existing layouts. [Sprite Studio](docs/engine/sprite_animation.md) owns frame clips. [Typed sequences](docs/engine/sequence.md) and [UI presentation](docs/editor/ui_presentation.md) coordinate the scene.

- Live Vulkan test `sprite-clips` authored Walk and Jump in `Content/Runner.sprite`, changed FPS from 4 to 8 and back, and reopened each save. Stage Details changed ClipSpeed from 1 to 2 and back in `Content/Motion.stage`. Playback verified frame color, the Step event, a world-space Hat attachment and an independent tint update. The saved fixture passed validation with one component and 0/0 editable/total project materials.
- `sequence-runtime` exercised light, material, variation, tint, opacity and audio changes while preserving a running voice. Unit tests covered Aseprite timing, existing transform clips, nested cycles, duplication, rebinding, decimal boundaries, silent seeking, replay, looping and conflicts with gameplay and physics.
- `ui-presentation` checked grapheme reveal, rich text, localization, portrait animation, transitions, keyboard and simulated gamepad navigation at 1280 × 720 and 460 × 680. UI Studio operations changed the speaker in `Content/Line.kui` from Traveler to Guide and back, reopening the saved document each time.
- [TestScene2D/Sequence](src/integration_testing/scene2d_sequence_test.go) created a disposable project with `Content/Sequence.stage`, `Traveler.sprite`, `Traveler.png`, `Harbor.png`, `Chime.wav` and `Line.kui`. Animation changed the camera endpoint from X = 1 to 2 and back. Undo, redo, save, reopen, scrubbing, interrupted preview restoration and both Play runs passed. The blank project, live Stage and reopened files validated with no issues. The final Stage had eight entities, eight components and **0/0** editable/total project materials. No authoring exceptions.

The generated game played both sprite clips, then moved the camera and character along authored tracks, switched expression, started the greeting sound and revealed the line. The 640 × 360 Stage and Play captures differed by **0.00516 RMS** in both runs. Bright dialogue pixels increased from **0** to **335** to **612**. Local evidence is in `.cache/scene2d-4206399778/Sequence/`, including `workspace-check.png`, `preview.png` and the `edit/` and `check/` Play checkpoints. Additional captures are in `.cache/sprite-clips*.png` and `.cache/integration_test_presentation_*.png`.

## Phase 5 — Tilemaps and painting

### 5A · Grid model and runtime · Needs 0A, 1A

- [x] **5A.1** Define a grid parent and editable layer components with rectangular cells, configurable size, origin, local transforms, layer sorting and visibility.
- [x] **5A.2** Implement sparse cell storage, negative coordinates, per-cell inspection, serialization and chunk bounds. Keep cells individually editable and generated meshes disposable.
- [x] **5A.3** Cull and batch compatible visible chunks, rebuild only changed regions and preserve transparent draw order alongside freeform sprites.

### 5B · Tileset documents · Needs 1B, 1C

- [x] **5B.1** Add Tileset mode to Sprite Studio. Define tiles by stable sprite region, name, offset, pivot, allowed transforms, metadata and optional collision reference.
- [x] **5B.2** Add palette previews and validation for missing regions, duplicate IDs and reimport changes.

### 5C · Painting · Needs 0B, 0C, 5A, 5B

- [x] **5C.1** Add Paint Tiles to layer Details. Temporarily show brush tools, settings and a Tile Palette in the existing shelf. Preserve navigation and the previous Content state.
- [x] **5C.2** Implement hover preview, brush, eraser, picker, flood fill with finite bounds, rectangle, multi-cell stamps, rotation and flips.
- [x] **5C.3** Add region selection, move, duplicate, copy and paste. Record one changed-cell transaction per stroke. Test fast drags, cancellation, locked layers and chunk boundaries.
- [x] **5C.4** Open the selected tile in Sprite Studio and return to the same layer, camera and brush. Escape restores ordinary Stage controls.

### Phase acceptance

- [x] **Gate 5** — Paint, undo and reopen a multi-layer level with freeform props. Move its parent and inspect individual cells. Confirm tile controls disappear outside painting.

#### Phase 5 evidence

The tagged regression run passed in 22 packages, including Stage, Sprite Studio, automation, rendering, archive validation, the game driver and the exported SDK. [Tilesets](docs/editor/sprite_tilesets.md) share regions in a `.sprite` file. A collision key references project data. Collider generation remains in Phase 7. [Paint Tiles](docs/editor/tile_painting.md) uses the existing Content shelf. The editor and [Lua operations](docs/engine/automation_tiles.md) use the same stroke calculations.

- Live Vulkan test `sprite-tileset` checked eight thumbnails, selection, undo and redo, blocked invalid reslicing, saved and reopened tile metadata, and restored the pivot and allowed transforms.
- `tilemap-runtime` verified [chunk rendering](docs/engine/tilemap.md), culling, visibility, a one-chunk mesh update, empty chunk removal and transparent ordering across a chunk boundary. `stage-interactive-tool` verified cancellation, focus and restoration of Stage controls.
- [TestScene2D/Tiles](src/integration_testing/scene2d_tiles_test.go) created a disposable project with `Content/Tiles.stage`, `Terrain.sprite`, `Terrain.png` and `Traveler.png`. The [live editor test](src/integration_testing/integration_test_tile_paint.go) returned from Sprite Studio with the same camera, brush and layer. One stroke painted three rotated flowers across zero. Undo removed all three and redo restored them. Picker, flips, rectangle, selection, copy, paste, duplicate, move, erase, bounded fill and cancellation passed. Escape restored the Content filter.

Stage Details moved the grid from X = 0 to 1 and back, saving and reopening each change. Play confirmed the world-space cell centers, 231 ground cells and 11 flowers. The freeform character stayed in place. The 640 × 360 Stage and Play captures differed by **0.00134 RMS** after moving and **0.00132 RMS** after restoring. The existing freeform Sprites scene passed both comparisons. The blank project, live Stage and reopened files validated with no issues. The tile scene had five entities, five components and **0/0** editable/total project materials. No authoring exceptions. Local evidence is in `.cache/scene2d-2936610307/Tiles/` and `.cache/sprite-tileset.png`.

## Phase 6 — Advanced tilesets and world building

### 6A · Terrain and brushes · Needs 5B, 5C

- [x] **6A.1** Author neighbor rules for corners, edges and transitions, with deterministic weighted variants, previews and missing-rule diagnostics.
- [x] **6A.2** Add line, ellipse, replace, connected selection, pattern, scatter and reusable brush presets. Add animated tiles using 4A clips.
- [x] **6A.3** Place ordinary Stage entities with brushes and convert individual cells to editable entities while preserving appearance and transforms.

### 6B · Grid projections · Needs 5A

- [x] **6B.1** Implement shared forward and inverse conversions for isometric, staggered, diamond and hexagonal layouts, including configurable spacing and orientation.
- [x] **6B.2** Verify picking, painting, neighbors, sorting, culling, runtime queries and automation against identical coordinate fixtures.

### 6C · Large worlds · Needs 5A

- [x] **6C.1** Add on-demand chunk loading, streaming, boundary visualization, large-region edits, layer isolation and navigation metadata.
- [x] **6C.2** Measure incremental rebuilds, dirty neighbor updates and memory use across chunk boundaries.

### Phase acceptance

- [x] **Gate 6** — Paint and reopen orthogonal, isometric and hexagonal scenes. Verify terrain transitions, seeded variations and streamed edits.

#### Phase 6 evidence

All 25 affected packages passed the tagged regression run, including automation discovery, SDK export, archives and rendering. Advanced tools remain in [Paint Tiles](docs/editor/tile_painting.md) under **More** and **Presets**. Brushes are saved per project and tileset in `.kaiju/tile-brushes.json`. [Sprite Studio](docs/editor/sprite_tilesets.md) owns terrain rules and references existing frame clips.

- Live Vulkan test `sprite-terrain` verified transition previews, missing rules, weighted variants, undo, redo, save, reopen and restore. A tile stepped from green to orange while keeping its mesh. Animated cells share the layer clock. Events and attachments remain on sprites.
- [Shared coordinate fixtures](src/engine_entity_data/engine_entity_data_tilemap/testdata/projections.go) covered nine orientation and layout combinations, including negative addresses. Projection tests and `tilemap-runtime` verified picking, neighbor sets, cell centers, sorting and culling in the editor, game driver and [automation](docs/engine/automation_tiles.md).
- [Live brush tests](src/integration_testing/integration_test_tile_advanced.go) exercised shapes, connected selection, replace, pattern, saved scatter presets, clear, entity placement and conversion. The captures before conversion, after conversion and after redo were byte-identical. Template placement preserved child hierarchies in both Lua sessions. The restored five-entity `Content/Tiles.stage` passed validation and Play checks in `.cache/scene2d-950867926/Tiles/`.
- `tile-streaming` loaded 3 of 259 chunks, rebuilt two affected meshes at a terrain boundary and rebuilt none for a distant edit. Camera and parent movement revealed the edit. The 260 occupied cells used 2,080 bytes of packed records. Resident mesh payload varied from 0 to 1,824 bytes in this fixture. [Streaming measurements](docs/editor/tile_streaming.md) exclude allocator overhead. Stage reads the complete file at startup, then expands compact in-memory records on demand. Paint mode retains a full editable cell map.

[Gate 6](src/integration_testing/scene2d_world_tiles_test.go) created separate disposable Orthogonal, Isometric and Hexagonal projects with `Content/Meadow.png`, `Content/Meadow.sprite` and a Stage named for each projection. Painting water updated the adjoining shore, undo and redo restored it, and a seeded repaint changed zero cells. A distant edit survived save and reopen, then was restored and reopened again. The blank projects, live Stages and saved files validated with no issues. Each Stage had three entities, three components and **0/0** editable/total project materials. No authoring exceptions.

The 640 × 360 Stage and Play captures differed by **0.00482 RMS** for orthogonal, **0.00367** for isometric and **0.00465** for hexagonal in both runs. Local captures are in `.cache/scene2d-3529662382/` under each projection, including `terrain.png`, `check-preview.png` and `check/marsh.png`.

## Phase 7 — Physics, collision and interaction

### 7A · Physics decision · Needs 0A

- [x] **7A.1** Compare constrained Box3D bodies and a dedicated 2D approach using equivalent contact, query, determinism, tilemap performance and portability tests.
- [x] **7A.2** Document the choice and query interfaces. Preserve desktop CGO-free builds and existing native binding conventions.

### 7B · Shapes and hotspots · Needs 0B, 1A

- [x] **7B.1** Define editable rectangles, circles, capsules, polygons, edges and chains with shared geometry checks, handles, alpha tracing and simplification.
- [x] **7B.2** Support pointer hit tests and lightweight spatial queries without simulation. Test overlapping sprites, illustrated hotspots and transformed shapes.

### 7C · Simulation and composite collision · Needs 7A, 7B, 5A, 5B

- [x] **7C.1** Integrate bodies, triggers, masks, collision layers, one-way surfaces and diagnostics using the selected physics approach.
- [x] **7C.2** Author reusable tile shapes and paint independent collision layers. Merge compatible outlines, remove internal edges and rebuild affected boundaries while preserving source shapes.
- [x] **7C.3** Test seams, holes, transformed layers, moving bodies and cell edits across chunk boundaries.

### Phase acceptance

- [x] **Gate 7** — Play a platformer over merged terrain. Verify clickable illustrated regions without requiring a physics simulation.

#### Phase 7 evidence

- [Physics comparison and decision](docs/engine/physics2d.md) covers replay, contact timing, rays and 512 separate versus merged floor cells. The dedicated XY solver uses the existing fixed clock. On Windows amd64, a merged step and ray took 537 ns with XY and 10,249 ns with constrained Box3D. Box3D was faster on separate cells. Windows ran with CGO disabled. The comparison cross-compiled for Linux amd64 and macOS arm64. Dynamic bodies require a convex closed shape, rotation is authored and extreme speeds can tunnel.
- [Shape editing](docs/engine/shape2d.md) and [automation](docs/engine/automation_shapes.md) share geometry checks. The live `shape-studio` test traced the largest outline, dragged a handle, undid and redid the change, saved and reopened the Stage, then retraced, saved and checked the restored points and priority. The trace reports omitted islands and holes.
- [Tile collision](docs/editor/tile_collision.md) passed the Sprite Studio edit, undo, redo, save, reopen and restore cycle. Stage hid the artwork for a collision-only layer, painted 42 cells to 45, checked the boundary change from four edges to eight, and restored the original layer. `tilemap-runtime` verified offscreen collision, edits, parent movement, activation and teardown. Changed chunks regenerate their edges before the exposed boundaries are stitched together. Arbitrary crossing custom polygons can retain internal edges.
- [Gate 7](src/integration_testing/scene2d_physics_test.go) created two disposable projects under `.cache/scene2d-1732999749/`. The blank projects, live Stages and saved files passed validation. Each used **0/0** editable/total project materials. No authoring exceptions. The inspector edits below survived save and reopen, affected Play, and were restored and rechecked in both Stage and Play.
- `Platformer/Content/Platformer.stage` had six entities and eleven components. The [project runner](src/integration_testing/testdata/scene2d/runner.go) crossed the chunk seam over 42 cells merged into one rectangle. The game driver verified the ground ray, trigger entry, jump, exit, landing and re-entry with Jump changed from 6 to 9 and back. Stage camera versus Play RMS was 0.00095.
- `Hotspots/Content/Hotspots.stage` had three entities and six components. A [project click handler](src/integration_testing/testdata/scene2d/hotspot.go) moved the rotated, scaled, traced foreground sprite, exposing the lower-priority region. Shift changed from 4 to 5 and back. The driver observed zero bodies and zero physics ticks. Stage camera versus Play RMS was 0.00643.
- The CGO-free editor regression run passed 31 packages. To repeat the two Play fixtures, build the editor with `debug,editor,filedrop,rawsrc`, set `KAIJU_SCENE2D_EDITOR` to its absolute path and run `go test -tags="debug,editor,filedrop,rawsrc" -count=1 -timeout=15m -run "^TestScene2D$/^(Platformer|Hotspots)$" ./integration_testing` from `src`.

## Phase 8 — Rendering, lighting and materials

### 8A · Material Studio and VFX · Needs 1A, 1B

- [x] **8A.1** Add editable sprite graph presets for unlit, lit, normal mapping, palette swaps, outlines, silhouettes, masks, dissolves, wipes, distortion and pixel effects.
- [x] **8A.2** Verify exposed parameters and per-instance responses on sprites, layers and tiles. Support sprite regions, animated effects, trails and 2D sorting in VFX.

### 8B · Lighting and camera passes · Needs 1A, 2B

- [x] **8B.1** Add contextual global, point, cone and polygon lighting, layer filtering, normal maps, shadow casters, occlusion shapes and soft shadows.
- [x] **8B.2** Integrate pixelation, grain, grading, bloom, vignettes and transitions through the existing Lighting camera passes. Preserve pass order and unrelated settings.

### 8C · Diagnostics · Needs 1A, 5A

- [x] **8C.1** Add Stage views for draw order, overdraw, batches, atlas usage, geometry, collision and light contributions as each data source becomes available.
- [x] **8C.2** Profile transparent ordering, seams and material changes in mixed sprite, tile, VFX and mesh scenes.

### Phase acceptance

- [x] **Gate 8** — Reopen and tune sprite material graphs. Compare Stage, Lighting previews and Play for a lit mixed scene and a pixel-art scene.

#### Phase 8 evidence

- [Sprite materials](docs/engine/sprite_materials.md) include eleven editable graphs. The Vulkan `sprite-material` test changed wipe progress from 0.5 to 0.75 and back in Material Studio, saved and reopened the graph, and checked independent sprite and tile responses and atlas edges. Layer and tile overrides use stable IDs. Mixed brushes preview the shared defaults.
- [Ordered VFX](docs/engine/vfx_materials.md#sort-an-effect-with-sprites) reuse the particle and ribbon simulation. This opt-in mode uses source-over blending and world depth testing. The `sprite-lighting` test checked [2D lighting](docs/engine/lighting2d.md) with point, cone and polygon lights, layer filtering, normal maps and moving occluders. The green channel measured 174 in direct light, 0 in hard shadow and 77 in partial shadow.
- [Stage diagnostics and profile](docs/editor/diagnostics_2d.md) cover seven contextual views. Overdraw estimates projected coverage before depth and alpha rejection. The Vulkan `mixed-2d-profile` fixture passed 1,280 seam samples, reversed the dominant color at the overlap and reproduced the original frame on restore. Material binding changes rose from 2 to 98 and returned to 2. Median GPU times ranged from 95.4 to 98.8 µs on one RTX 4080 SUPER.
- [Gate 8](src/integration_testing/scene2d_rendering_test.go) created disposable projects under `.cache/scene2d-2713827264/`. Both passed blank project, live Stage and saved project validation with **1/1** editable/total project materials per finished scene. No authoring exceptions. Each project used `Content/Harbor.material`, `Content/Beacon.vfx`, `Content/Lights.sprite`, `Content/Quay.sprite`, four PNGs, its own Stage and `database/lighting.json`.
- `LitHarbor/Content/LitHarbor.stage` had nine entities and ten components. Editing the reopened graph's `lightMix` from 1 to 0 changed Play by 0.10549 RMS. Changing point light intensity from 2 to 0 in Details changed it by 0.11518. `PixelHarbor/Content/PixelHarbor.stage` had six entities and six components. Changing `blocks` from 24 to 8 changed Play by 0.04636 RMS. Moving the beacon's X offset from 0 to 1 in VFX changed it by 0.02497. Each edit survived save and reopen. Restoring each value reproduced its original Play frame with zero RMS difference.
- Stage and Lighting game camera previews differed from Play by at most 0.01031 RMS for LitHarbor and 0.02405 for PixelHarbor at 640 × 360. The six [camera passes](docs/engine/lighting.md#full-screen-camera-passes) retained their order and grain seed. Lighting saved, reopened and restored transition progress from 0 to 0.65 and back. A separate half-wipe check verified both sides of the image.
- The Windows regression run passed 44 packages with CGO disabled. To repeat the two Play fixtures, build the editor with `debug,editor,filedrop,rawsrc`, set `KAIJU_SCENE2D_EDITOR` to its absolute path and run `go test -tags="debug,editor,filedrop,rawsrc" -count=1 -timeout=15m -run "^TestScene2D$/^(LitHarbor|PixelHarbor)$" ./integration_testing` from `src`.

## Phase 9 — Advanced character animation

### 9A · Sprite geometry and rigs · Needs 3B, 7B

- [x] **9A.1** Add optional Geometry and Rig modes with mesh generation, manual triangulation, vertex editing, bone hierarchies and attachment points.
- [x] **9A.2** Implement automatic weighting, weight painting, normalization and deformation previews. Preserve layer and region bindings on reimport.

### 9B · Rig animation · Needs 4B, 9A

- [x] **9B.1** Add bone and mesh deformation tracks, IK, constraints, blending, additive animation, reusable poses and parameter-driven deformation.
- [x] **9B.2** Test runtime bounds, sorting, attachment motion, interpolation and recovery from invalid bindings.

### Phase acceptance

- [x] **Gate 9** — Animate articulated motion and facial deformation. Confirm simple variation editing remains available without rig controls.

#### Phase 9 evidence

- [Sprite Studio](docs/editor/sprite_rig.md) keeps Geometry and Rig optional. In the live [rig-studio test](src/integration_testing/integration_test_rig_studio.go), mouse drags changed vertices and weights, undo and redo restored strokes, and the preview showed textured deformation. The test saved `Content/Ribbon.sprite`, changed a bone key from 35° to 20° and back, and reopened each save. Switching to Layers revealed the variation editor and hid rig controls. Validation passed with **0/0** editable/total project materials.
- [Reimport checks](src/editor/authoring/artwork_test.go) preserved mesh IDs through Aseprite reordering and updated the canvas origin after a layer pivot change. A smaller replacement that clipped a hidden mesh failed validation. [Archive checks](src/editor/project/sprite_archive_test.go) sampled a packaged attachment and rejected a stale pose. [Lua previews](docs/editor/sprite_studio.md#preview-a-rig) covered grid generation, normalization, automatic and sparse manual weights, stale revisions and removal confirmation.
- [Runtime](docs/engine/sprite_rig.md) and [sequence](docs/engine/sequence.md) tests covered interpolation, local rotation limits, one- and two-bone IK, pose parameters, blending, additive offsets and conflicting clocks. The Vulkan `sprite-rig` test checked transparent draw order, moving bounds and attachment positions, 2× playback and rollback after an invalid clip. `sprite-renderer`, `sprite-clips`, `sprite-layers`, `sprite-tileset` and `sequence-runtime` also passed.
- [Gate 9](src/integration_testing/scene2d_rig_test.go) used `.cache/scene2d-1100887062/Puppet/`. The blank project, live Stage and saved project passed validation. The final Stage had four entities, four components and **0/0** editable/total project materials. No authoring exceptions. The fixture saved `Content/Puppet.stage`, `Content/Puppet.sprite`, `Content/Harbor.sprite`, the two source PNGs and `database/lighting.json`.
- Stage Details showed the background variation without rig fields. On Hero, Rig Time changed from 0 to 1 second and back across saves and reopens. Play verified hand motion inside the bounds, the glove and smile pixels at three samples, and the sequence clock. Stage versus Play RMS was 0.01158 at 1 second and 0.01207 at rest. The inspector edit changed Play by 0.02482 RMS. The restored frame matched the sequence's start exactly.
- The prepared two-bone, 300-vertex evaluator took 28–36 µs per sample with nine allocations and 3,872 bytes per operation on a Windows Ryzen 9 7900X. This measures CPU sampling alone. Sprite Studio previews one region or layer at a time. Use Stage for the complete composition. A vertex supports four bone influences.
- The CGO-free Windows regression run passed 47 packages. From `src`, build the editor with `debug,editor,filedrop,rawsrc`, set `KAIJU_SCENE2D_EDITOR` to its absolute path and run `go test -tags="debug,editor,filedrop,rawsrc" -count=1 -timeout=15m -run "^TestScene2D$/^Puppet$" ./integration_testing`. Run the editor from the repository root with `-integrationtest=rig-studio` and `-integrationtest=sprite-rig` for the isolated editor and GPU checks.

## Phase 10 — Optional narrative tools and examples

### 10A · Graph editing · Needs 0C

- [x] **10A.1** Audit reusable graph tooling. Provide typed ports, connections, groups, comments, navigation, search, copy/paste, undo, validation and serialization where needed.
- [x] **10A.2** Verify existing graph editors remain independent of narrative-specific types.

### 10B · Dialogue plugin · Needs 10A, 4C, 4D

- [x] **10B.1** Implement an optional Dialogue workspace with lines, choices, conditions, character and portrait references, voice assets and sequence triggers.
- [x] **10B.2** Add localization tables, script import/export, previews, branch visualization, missing-reference checks and unreachable-node detection.
- [x] **10B.3** Keep relationships, routes, inventory, progression, controls and save rules in project components. Test enabling and disabling the plugin.

### 10C · Example projects · Needs 0D

- [x] **10C.1** Publish the illustrated story and point-and-click examples as their dependencies land. Include editable UI, sequence and hotspot examples.
- [x] **10C.2** Add pixel platformer, top-down RPG, card game, isometric and mixed-dimension examples. Document project-owned behaviors and expected Play results.

### Phase acceptance

- [x] **Gate 10** — Follow a branching scene with animation, voice and localized UI. Open an unrelated project without the plugin and verify its workspace layout.

#### Phase 10 evidence

- [Shared graph tools](src/engine/systems/graph) and [dialogue playback](docs/engine/dialogue.md) passed default, F64 and editor tests. Import checks and Material Studio, VFX and Animation regressions verified graph independence. Playback prepares a snapshot once and indexes nodes and characters by ID. No project rules run inside the workspace.
- The [Dialogue editor](docs/editor/dialogue.md) is opt-in under Settings → Plugins. [Two project sessions](src/editor/editor_dialogue_test.go) verified tab order and palette registration across enable, disable and opening an unrelated project with the previous layout. [Automation](src/editor/automation/dialogue_test.go) covered permissions, disabled plugins, stale revisions, cancellation, paths, missing references, translations and script exchange. The live `-integrationtest=dialogue-studio` checked portrait pixels, language fallback, conditional branches, diagnostics and unsaved edits. It changed the opening line, saved, reopened, restored and reopened again. See local captures `.cache/dialogue-flow.png` and `.cache/dialogue-player.png`.
- [Generate and play the seven examples](docs/examples/2d.md). All passed blank, live and saved validation with **0/0** editable/total project materials. They use built-in materials and editable Stage objects. No authoring exceptions. Local results under `.cache/` include `scene2d-1458909741/{Mixed,Isometric,Platformer,Hotspots}`, `scene2d-1079376983/RPG` and `scene2d-457996650/Cards`. Inspector edits changed jump height, hotspot movement, delivery height and card timing in Play. Camera and tile edits survived cold reopen. Stage and game comparisons for these six examples stayed below 0.015 RMS. RPG and Cards reset to their opening captures.
- [Gate 10](src/integration_testing/scene2d_story_test.go) saved `Content/Dialogue.stage`, `Content/Letter.kui`, the harbor, traveler and voice sources, `src/gameplay/dialogue/Main.dialogue` and `src/gameplay/story.go`. The UI speaker survived edit and restore across fresh sessions. The inspector changed Director → Letters from 1 to 0 and back to 1. Play hid the unavailable choice, then showed French responses, started the English voice clip and animated the traveler from x = −3 to −1. Compare `check-preview.png`, `check/start.png`, `check/wait.png` and `check/reply.png` in `.cache/scene2d-2484289394/Dialogue/`. Stage and Play differed by 0.00381 RMS above the UI. Click and keyboard choices produced identical results and returning restored the opening UI exactly. The separate Animation round trip passed in `.cache/scene2d-1542582799/Sequence/`.

## Phase 11 — Optimization and production readiness

### 11A · Atlas pipeline and rendering · Needs 1A, 1B

- [x] **11A.1** Add Content atlas definitions, padding, extrusion, incremental repacking and stable source mapping. Test filtering, borders and region references across repacks.
- [x] **11A.2** Profile batching, instancing, material reuse, visibility, transparency, GPU memory and camera motion using the baseline scenes.

### 11B · Editor scale · Needs 0D, 5C

- [x] **11B.1** Virtualize large palettes and region lists. Profile background imports, incremental previews, history size, save/load times and repeated workspace switches.
- [x] **11B.2** Verify responsive editing during large fills, reimports and streaming. Record measurements against the baseline and resolve regressions.

### 11C · Runtime and release · Needs 0D

- [ ] **11C.1** Define measured performance budgets by target platform. Track streaming, collision, animation, layered sprites, quality settings and resource lifetime as features land.
- [x] **11C.2** Exercise source moves, renames, missing references, reimport, clean cache rebuilds, archive loading, SDK export and packaged games.
- [x] **11C.3** Run all three reference projects through final validation, authoring round trips, Play checks and capture comparisons. Record limitations and compatibility notes.

### Phase acceptance

- [ ] **Gate 11** — Verify all earlier gates, package and run the examples on supported targets, compare performance with baseline measurements and link the release evidence.

#### Phase 11 evidence

- [Content atlases](docs/engine/sprite_atlas.md) pack one page per definition. The [Vulkan round trip](src/integration_testing/integration_test_sprite_atlas.go) changed the blue region pivot from 12 to 7, saved, repacked with padding 1 → 3, verified its relocated region retained the ID and pivot, restored 12 and reopened. Filtering, extrusion, borders, stale sources, incremental updates and packaged output passed. Local capture in `.cache/sprite-atlas.png`. Original assets remain independent until the packed sheet is assigned.
- [Editor scale](docs/editor/scale_2d.md) and [interactive test](src/integration_testing/integration_test_editor_scale.go) covered 4,096 tiles and regions, five workspace round trips, 1,024-frame imports and a 65,536-cell fill. The fill completed across 28 rendered frames with 3.62 ms maximum frame interval. Its history fell from 6,291,456 to 26,624 bytes. Undo and import application still ran synchronously in 23–36 ms. Cold edits measured 14.82/19.24 µs within/across chunks against 59/116 µs in Phase 6, with 24 additional temporary bytes per dirty page. See `.cache/editor-scale-{palette,tail,regions}.png`.
- [Profiling](docs/engine/performance_2d.md) exercised eight saved scenes, camera pans, batching, blending, material changes, presets, animation, collision, streaming and unload/reload. The final Windows RTX 4080 SUPER run (`.cache/profile2d-2907688153`) and Ubuntu WSL llvmpipe run (`.cache/profile2d-2036583810`) passed the opt-in budgets. Maximum per-pass p95 Vulkan times were 0.091 ms and 13.445 ms respectively. Peak tracked buffer/image requests were 306.63 and 293.08 MiB. WSL uses software rendering. **11C.1 remains open** for native Linux hardware, macOS and Android performance baselines.
- [Recovery tests](src/editor/project/project_database/content_database/sprite_lifecycle_test.go) exercised source renames and moves, explicit relinking, a clipped reimport and restoration after a fresh index build. Archive loading, managed SDK export and documented examples passed. The integrated suite passed 53 tested packages and 21 standalone Vulkan checks. All 20 [scene fixtures](src/integration_testing/scene2d_test.go) passed across the initial run and targeted reruns. Local projects under `.cache/scene2d-2937369982` and `.cache/scene2d-509668752` include Stage previews, saved sources and Play checkpoints. LitHarbor and PixelHarbor had 1/1 editable/total project materials each. The remaining fixtures had 0/0. No authoring exceptions.
- The final three reference projects (`.cache/scene2d-88646205`) passed blank, live Stage and saved validation. Frame → Width survived 16 → 20 → 16 through the inspector, saves and fresh launches. Play checked both projections and the Beacon timeline. Story, Pixel and Mixed restored Stage-to-Play RMS values were 0.01159, 0.00000 and 0.01088. Eight-frame recording maxima measured 1.226, 1.569 and 1.526 ms against Phase 0 values of 1.237, 1.199 and 1.223 ms. Pixel and Mixed maxima increased. Mixed now includes a harbor sprite. Use the longer per-pass samples above for timing gates.
- [Release procedure and per-project comparisons](docs/engine/release_2d.md) cover nine clean copies. Each launched from a release executable and `game.dat` alone with a test-only capture hook. Windows amd64 matched Play exactly. Linux amd64 under WSL measured RMS 0.00193–0.01647. See `packages/*/release.png` under the local `.cache/release2d-` directories numbered 3940305097, 3597079029, 1330616530 and 3186811789. Android packaging now creates the build directory and skips local Gradle and CMake outputs.
- **Gate 11 remains open.** The nine macOS ARM64 binaries were cross-compiled without a Mac to run them. All nine unsigned Android packages contained the archive and ARM64 library. A signed Story test copy failed at startup on the API 31 x86-64 emulator with an unsupported ARM translation instruction. A diagnostic x86-64 build reached Vulkan and received `VK_ERROR_FEATURE_NOT_PRESENT`. No physical ARM64 device was available. Native launches, frame comparisons and target performance measurements are still required.
