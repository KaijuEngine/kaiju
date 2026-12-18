# Kaiju 2D and animation follow-up plan

Continue the [original 2D implementation plan](2D_IMPLEMENTATION_PLAN.md) in two implementation phases. The first makes authoring reliable whether a developer or an AI makes the edit. The second puts those workflows in developers’ hands and verifies the release on each target.

| Phase | Deliverable | Decision |
| --- | --- | --- |
| 12 | Reliable editing and complete MCP access to 2D and animation | Can an AI and a developer take turns building the same project without losing work? |
| 13 | Developer onboarding, distribution, regression coverage and hardware qualification | Which builds can developers safely try, and which targets are ready for production? |

## How to run the work

- Assign packages to subagents. Run 12A–12E together as slots allow. The domain owners in 12A–12D implement and test their MCP coverage alongside their fixes. 12E owns the shared contract, coverage inventory and cross-workspace tests. Agree on shared interfaces and fixture IDs first.
- Split 12B across Content and Sprite Studio, Animation and playback, and rendering and effects when agents are available. Give each owner the corresponding rows of the MCP inventory. Use separate fixture projects for concurrent edits.
- Start the example, CI and hardware setup in 13A–13D in parallel as capacity allows. Use the integrated Phase 12 build for final acceptance. Plan one integration review per phase.
- Give shared files one writer, especially the editor action registry, Stage manager, automation dispatch, session descriptors and CI workflows. The coordinator owns integration, checklist updates and release decisions.
- Treat the review findings as regression cases to reproduce. Check a task only after its implementation and verification are integrated. Record the build, test commands, results, evidence paths and remaining limitations under the phase. If a reported defect is already fixed, demonstrate the passing case.
- Follow [AGENTS.md](AGENTS.md) and the [original common checks](2D_IMPLEMENTATION_PLAN.md#common-checks-for-every-phase-gate). Preserve existing projects, public APIs, layouts, typed references and project-owned gameplay. Keep Stage spatial, Sprite Studio asset-focused and Animation responsible for coordinated tracks. Keep Dialogue optional.

## Phase 12 — Reliable editing and MCP coverage

### 12A · Workspace commands, drafts and live Stage history

Own the editor shell, history, Stage binding lifecycle and attached editor adapter.

- [ ] **12A.1** Route menus, shortcuts, action palette and automation actions through the same workspace-aware Save, Undo and Redo handlers. Keep explicitly named Stage commands unambiguous. Test Sprite Studio, Dialogue, Animation, Material Studio and VFX with an unrelated Stage edit waiting underneath.
- [ ] **12A.2** Account for dirty documents, previews and pending work on close, project or document replacement, Save, Play and build. Offer appropriate save, discard, wait or cancel choices. Preserve drafts across ordinary workspace switches. Never silently run stale content or report a successful save while a required write is pending.
- [ ] **12A.3** Preserve binding identity or resolve current bindings by stable identity when applying Stage changes. Refresh affected renderers, selection, Details and previews on create, change, removal, Undo and Redo. Prevent failed history operations from advancing the saved position.
- [ ] **12A.4** Starting from a saved Stage, make a manual edit, edit the same object through attached MCP, undo twice, redo twice and reopen. Check visible output, values and dirty state after each step for tile strokes, shapes, sprites and sequence changes. Include repeated component types, locks and deleted targets.

### 12B · Animation, sprite rigs and material fidelity

Own Sprite Studio animation and rig tools, Animation, sequence validation and runtime playback.

- [ ] **12B.1** Preserve inherited versus overridden material parameters across scrub, playback, stop, cancellation and save. Compare saved data before and after preview. Change a Material Studio graph default after reopening and verify only inheriting instances update.
- [ ] **12B.2** Resolve Self and explicit entity IDs before checking overlapping tracks. Align editor, automation and runtime ownership checks for sequences, timelines, tweens and physics, including dynamic 2D bodies. Diagnose conflicts before playback and cover valid combinations.
- [ ] **12B.3** Use named, searchable selectors for regions, layers, variations, materials, rig clips, poses and cues where applicable. Preserve stable IDs and report missing references. Animate an expression from a freshly imported sheet without typing an internal ID.
- [ ] **12B.4** Match Sprite Studio, Stage and Play for layers inheriting a region mesh, layer-specific overrides, offsets, deformation, attachments and bounds. Reimport the artwork and verify weights, poses, tracks and assignments survive.

### 12C · Tile editing, large worlds and collision

Own tile authoring, grid runtime, shapes and 2D physics. Connect background work to 12A.

- [ ] **12C.1** Preserve effective layer and tile material settings, parameters, responses, appearance, animation, sorting and world transforms when converting a cell to an entity. Preserve collision or explicitly block unsupported conversions before removing the cell. Compare renders and contacts through Undo, Redo and reopen.
- [ ] **12C.2** Make pending fills observable and cancellable. Test Save, Play, layer changes, Undo, New Stage and close during large edits. Reject stale results and commit successful operations once. Measure visible, streamed and collider-heavy fills across chunk boundaries against the [editor baseline](docs/editor/scale_2d.md).
- [ ] **12C.3** Handle concavity in either position of a trigger pair. Test a static sensor in the empty notch of a moving L-shaped body, then move into actual contact. Cover reversed ordering, masks, holes, seams and one-way surfaces. Keep illustrated hotspots usable without simulation.

### 12D · Dialogue, localization and release dependencies

Own the optional Dialogue workspace, narrative runtime and Content dependency graph.

- [ ] **12D.1** Collect packaged dialogue dependencies, including script-only portraits, regions, textures, voice and music. Report missing dependencies with the script and node before export. Verify an embedded script reaches a later branch with working media from the archive alone, without dummy Stage bindings.
- [ ] **12D.2** Prevent deleted and recreated choices or nodes from inheriting stale translations. Preserve intentionally shared keys. Exercise copy/paste, import/export, fallback locales, Undo, Redo and save/reopen.
- [ ] **12D.3** Verify plugin enable, disable and reopen with drafts and saved files. Keep project rules in project components. Check that unrelated projects retain their layout and disabled operations are unavailable through MCP.

### 12E · Complete MCP coverage and developer handoff

**Every 2D and animation operation a developer can perform must have a discoverable MCP equivalent.** A developer must be able to inspect and refine AI-authored work in the normal editor. An AI must also be able to continue from the developer’s latest edits.

#### Coverage inventory and implementation

- [ ] **12E.1** Inventory the original phases 0–11, existing animation tools, workspace actions, inspectors, context menus, importers and runtime controls. Map each meaningful operation to its MCP method or reproducible sequence, supported sessions, permissions, inputs, outputs, editor location and passing test. Include existing capabilities and missing operations. Maintain the inventory alongside the automation docs.
- [ ] **12E.2** Close every coverage gap in the table below. For each applicable feature cover discovery, inspection, creation, targeted editing, duplication, deletion, validation, preview, persistence and recovery. Provide equivalent semantic operations for gestures such as painting weights or moving keys. Document session restrictions and test them. Any unsupported authoring outcome keeps this task open.

| Owner | Surface | Required outcomes |
| --- | --- | --- |
| 12A | Stage and workspaces | Inspect active workspace, selection, tools and drafts. Open, focus, frame, arrange, parent, sort, lock and edit objects. Restore context. Configure snapping, freeform layout, cameras, pixel alignment, parallax and viewport diagnostics. |
| 12B | Content and Sprite Studio | Import and relink artwork, slice sheets, edit pixels-per-unit, pivots, trim, nine-slice borders, layers and variations. Preview reimport differences, inspect references, pack and repack atlases while retaining IDs and overrides. |
| 12B | Animation and UI | Author frame clips, transform timelines, typed tracks, curves, keys, nested sequences, events, camera moves, audio, portraits, text reveal and transitions. Inspect embedded clips and existing playback controls. Sample, scrub, seek, play, pause, step and restore. |
| 12B | Geometry and rigs | Generate and edit meshes, triangles, bones, attachments, weights, poses, constraints, IK, blend and additive settings, deformation keys and parameter responses. Inspect evaluated poses and bounds. |
| 12B | Rendering | Edit material graphs, instance controls and responses, sprite effects, trails, lights, occluders, shadows, layer filters and ordered camera passes. Inspect batching, overdraw, atlas usage and lighting contributions. |
| 12C | World building | Author tilesets, projections, terrain rules, animated tiles, brushes and presets. Pick, paint, fill, transform, select, move, copy, convert and inspect cells, chunks, streaming and navigation metadata. |
| 12C | Interaction and physics | Edit and trace shapes, query hotspots, configure bodies, masks, triggers and composite tile collision. Inspect generated outlines, contacts and simulation state. |
| 12D | Graphs and narrative | Edit nodes, ports, links, groups, comments, localized branches, characters and media cues. Search, validate, preview choices and inspect playback with project-provided flags. |

#### Shared automation contract

- [ ] **12E.3** Follow [Extend automation](docs/engine/automation.md#extend-automation). Keep `inspect`, `help`, `execute` and `capture` stable. Reuse [authoring operations](src/editor/authoring), session descriptors and existing Lua APIs. Expose schemas, units, valid choices, stable IDs, revisions, actionable errors and runnable examples. Support bounded reads and batched edits for large assets.
- [ ] **12E.4** Support saved-project authoring headlessly, unsaved state and visible workspace edits through the attached editor, and runtime inspection and playback through the game driver. Start with `inspect` using `{"query":"session"}`. Advertise only supported operations. Test real connections for all three modes.
- [ ] **12E.5** Classify operations as `Read`, `Draft`, `Edit`, `Save` or `Command`. Separate preview, apply, save and launch. Respect grants, locks, revisions and plugin state. Reject stale writes with recovery guidance. Exercise denied calls, invalid references, cancellation, disconnects and rollback. Preserve unrelated edits and make each logical Stage edit one undoable transaction.
- [ ] **12E.6** Return changed IDs, paths and diagnostics. Let the developer reveal the affected asset, entity, track, node or cell in its workspace and see updates without restarting. Preserve their current context unless navigation is requested. Keep source art, graphs, components, fields and references editable. Direct file patching, flattened imagery and hidden game logic do not satisfy authoring coverage.

#### End-to-end handoff tests

- [ ] **12E.7** Use only the public MCP tools for the AI side. Build the following scenes through a saved-project session and continue in a real attached editor. Test discovery from help, including a new project's generated IDs. An offline backend labeled as an editor does not establish live coverage.

| Scenario | AI authors | Developer changes in the editor |
| --- | --- | --- |
| Illustrated story | Layered character, expression keys, camera shot, nine-sliced dialogue UI, localized voice branch and hotspot | Change a variation, retime a key, resize the panel and edit a translated choice |
| Grid world | Painted terrain, animated tiles, streamed chunks, composite collider and moving actor | Repaint across a boundary, convert a decorated cell and adjust a collision outline |
| Mixed scene | Rigged sprite beside a mesh, material responses, lights, VFX and coordinated animation | Paint a weight, move an attachment, tune a graph control and scrub the sequence |

- [ ] **12E.8** For each scenario, validate the baseline, inspect live `project.validate`, capture the editor, make the developer edits, have MCP read the unsaved changes and apply a second compatible edit. Exercise conflicts, Undo and Redo. Save, cold reopen, verify Play through the driver, restore intended values and validate from disk. Compare captures at matching checkpoints and record editable/total material counts.
- [ ] **12E.9** Publish the coverage inventory, help examples and runnable handoff scripts. Update both repository automation skills. Add a regression check for newly introduced editor capabilities missing a mapping or test.

### Phase 12 acceptance

- [ ] **Gate 12** — All packages pass on one integrated build. Every inventory entry has evidence for applicable sessions. All three handoffs survive developer edits, saving, reopening and Play. No unresolved silent data loss, stale previews or unapproved authoring exceptions remain.

**Evidence** — Record the build, inventory, fixtures, validation results, captures and unresolved findings here.

## Phase 13 — Developer distribution and release qualification

### 13A · Onboarding and examples

- [ ] **13A.1** Surface General, 2D, Visual Novel and Pixel Art presets during onboarding. Keep existing layouts intact. Demonstrate how to find Sprite Studio, Animation and optional Dialogue, enter and exit temporary tools and return to the prior selection.
- [ ] **13A.2** Make all [seven editable examples](docs/examples/2d.md) available from the distributed editor or as ready-to-open projects. Remove the need to run integration tests or retain a source checkout. Include editable source assets, project-owned behavior, expected Play results and a short guided edit for each.
- [ ] **13A.3** Publish quick starts for freeform, grid and mixed projects, including an MCP-assisted edit followed by manual refinement. Check ordinary 3D projects remain uncluttered with Dialogue disabled.

### 13B · Distributed editor, SDK and packaged gameplay

- [ ] **13B.1** On a clean machine, install the distributed editor, create a project with its managed SDK, open the examples, edit, save, restart, run and package without a custom engine path. Test a copy of an older project, SDK pinning, explicit upgrade, backup and recovery.
- [ ] **13B.2** Repeat the [nine release comparisons](docs/engine/release_2d.md) with clean caches. Add LitHarbor, PixelHarbor and Puppet. Exercise later gameplay checkpoints including localized choices, voice, UI navigation, collision, streaming, deformation and material responses. Verify the release works without loose Content, a checkout or the game driver.

### 13C · Continuous regression coverage

- [ ] **13C.1** Add fast 2D, animation, persistence, MCP contract and SDK tests to pull-request CI. Schedule the full scene suite, real attached handoffs, Vulkan checks, archive tests and performance comparisons on suitable runners. Detect skipped or missing required tests.
- [ ] **13C.2** Retain reproducible logs, frame comparisons, validation reports and timing data by build and platform. Track intermittent failures separately. Require a clean integrated run for release qualification.

### 13D · Hardware and rollout decisions

- [ ] **13D.1** Establish measured [performance budgets](docs/engine/performance_2d.md) on Windows discrete and integrated graphics, native Linux hardware, Apple Silicon and physical ARM64 Android. Measure frame times, memory, streaming, collision, animation, layered art, quality presets, resource lifetime and editor responsiveness where applicable.
- [ ] **13D.2** Run packaged examples on each supported target. Compare frames and interaction, including Android touch, scaling, suspend/resume and audio. Record OS, hardware, drivers, supported configurations and failures. Keep cross-compilation, emulation and software-renderer evidence separate from native results.
- [ ] **13D.3** Once the Developer preview criteria below pass, pilot with developers building a visual novel, platformer and top-down RPG on new or copied projects. Record time to first playable scene, confusing workflows, failed handoffs and recovery issues. Resolve blocking findings and publish limitations before widening the beta.
- [ ] **13D.4** Publish a per-platform readiness table. Reconcile [11C.1 and Gate 11](2D_IMPLEMENTATION_PLAN.md#phase-11--optimization-and-production-readiness) against the evidence. Update the original checkboxes only when their criteria pass. Keep unverified targets explicitly open.

### Phase 13 acceptance

- [ ] **Developer preview** — Gate 12 passes. The Windows distribution, examples, managed SDK, packaged gameplay and regression checks pass. Publish installation, recovery and known limitations for the pilot.
- [ ] **Public beta** — Pilot blockers are resolved. Each advertised platform has independent installation, gameplay and performance evidence. Publish the supported platform list and feedback process.
- [ ] **Gate 13** — All packages pass, original Gate 11 is closed and a clean release candidate passes the complete suite. Record the production decision and link the evidence.

**Evidence** — Record build and SDK versions, CI runs, packaged comparisons, platform measurements, developer feedback and rollout decisions here.
