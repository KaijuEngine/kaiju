---
title: Stage Workspace | Kaiju Engine Editor
description: The Stage Workspace is the primary editing environment in the Kaiju Engine Editor, offering tools for creating, manipulating, and organizing 3D and 2D scenes.
keywords: stage, workspace, kaiju, editor, 3D, 2D, scene, game development
---

# Stage Workspace
The Stage Workspace is the primary editing environment in the Kaiju Engine Editor, providing a comprehensive interface for creating, manipulating, and organizing 3D and 2D scenes. It serves as the main viewport where developers can visually construct game levels, place entities, and fine-tune their properties in real-time.

## Overview
The Stage Workspace consists of several integrated panels and tools that work together to provide a complete scene editing experience:

- **Stage View**: The central 3D/2D rendering area where entities are displayed and manipulated
- **Hierarchy Panel**: A tree view showing the scene's entity structure
- **Details Panel**: Property editor for selected entities
- **Content Panel**: Asset browser for adding content to the scene
- **Transform Tools**: Gizmos for moving, rotating, and scaling entities
- **Camera Controls**: Navigation tools for viewing the scene from different angles

## Stage View
The Stage View is the heart of the Stage Workspace, displaying your scene in either 3D or 2D mode. You can toggle between camera modes using the dimension toggle button.

### Camera Modes
- **3D Mode**: Full 3D perspective view with turntable-style and fly camera controls
- **2D Mode**: Orthographic X/Y view for 2D game development

### Navigation
- **Mouse Controls**:
  - Hold the right mouse button in the 3D viewport to look around. The cursor hides and stays at the starting point until you release the button or the window loses focus.
  - Alt + Left-click and drag: Rotate camera (3D) or pan (2D)
  - Alt + Right-click and drag: Pan camera
  - Mouse wheel: Zoom in/out
- **Keyboard Controls**:
  - Right-click + W/A/S/D: Move camera (when in fly mode)
  - Right-click + scroll wheel: Increase/decrease camera fly speed

## Hierarchy Panel
Located on the left side, the Hierarchy Panel displays all entities in your scene as a tree structure. This panel allows you to:

- Select entities by clicking on them
- Drag and drop entities to reorder them in the hierarchy
- Search for specific entities using the search bar

### Entity Management
- **Selection**: Click on an entity name to select it
- **Multi-selection**: Hold `Ctrl` to select multiple entities
- **Parenting**: Drag entities onto others to create parent-child relationships

## Details Panel
The Details Panel, positioned on the right side, shows properties of the currently selected entity or entities. It provides:

- **Transform Controls**: Position, rotation, and scale inputs
- **Add component** attaches [Go or Lua gameplay](../engine/gameplay_components.md) and built-in components.
- **Shader Parameters**: Material and shader settings
- **Content References**: Links to assets and resources

## Content Panel
At the bottom of the interface, the Content Panel serves as an asset browser where you can:

- Browse available assets by type and tags
- Search for specific content
- Drag assets directly into the scene
- Preview assets before placement

## Sprite Renderer

In 2D view, drag a texture, a layered [Sprite Studio](sprite_studio.md)
asset or an individual region from Content onto the Stage. Select the new entity to edit its Sprite
Renderer in Details. It uses the entity's ordinary transform and parent, so
you can move, rotate and scale artwork freely without a grid.

- **Texture** displays one whole image at 100 pixels per world unit, with
  a centered pivot. Clear **Texture** to use **Sprite** and **Region**.
  Region stores a stable ID. A single-region sprite without layers can omit the ID.
- **Size** is the untrimmed width and height in world units. Zero preserves
  the native size on that axis. **Simple** stretches the axes independently.
  **Fit** scales uniformly inside the requested size.
- **Override Pivot** enables a custom pixel position from the untrimmed
  image's top left. **Flip X** and **Flip Y** reflect around the pivot.
  Stage bounds enclose all visible parts. Default picking includes transparent
  pixels inside each part. Spaces between parts and hollow centers pass through.
- **Tint** multiplies the texture color. **Opacity** multiplies its alpha.
- **Material** can override the default with a compatible unlit or Material
  Studio surface. Its first sampler receives the sprite texture. Use UV0
  for the region and vertex color for tint and opacity in a custom graph.
  The graph controls blending, depth and render pass. Ordering applies
  within a pass.

For automation, use the `sprite` component kind. `stage.bounds` measures the
transformed artwork, including trims and flips. A production capture uses the
same renderer as Play. Project validation reports missing region, layer and
variation IDs.

### Layered artwork

Drop the parent sprite to display a composition. In Details, leave **Region**
at **Composition** and choose a **Variation** to change the visible layers.
**Default visibility** uses the individual visibility settings from Sprite Studio.
Choose a single **Layer** to view it alone, even if hidden. Select **All visible
layers** to return to the variation. Selecting a specific region clears the
composition choices. Undo restores them together.

The first region sets the canvas size and pivot. Each layer places its own
pivot at its offset from the canvas's top left, in source pixels. Changing
**Size**, flipping the artwork or overriding the canvas pivot moves all parts
together. Entity tint and opacity multiply each layer's own values. One
composition appears as a single object in Stage draw order. Renaming a layer
or variation preserves the selection when its ID stays the same.

### Resizable frames

Select a single region with [borders](sprite_borders.md) and choose **Nine Slice**
in **Draw Mode**. Change **Size** to resize the frame in world units. It keeps
the source borders at their native width until the opposing sides no longer fit,
then compresses them proportionally on that axis. Trimmed margins stay transparent.

**Override Borders** changes the insets on this entity in top, right, bottom,
left order in source pixels. Repeat, mirror and center fill still come from the
region. For a raw texture or a region without borders, enable the override and
set all four insets. This uses stretch and a filled center. The separate
**Repeat X** and **Repeat Y** background controls apply only to single,
unsliced images with the default material.

### Sprite layers and draw order

In 2D, click **Inspect sprite draw order and layers** in the Stage toolbar.
The menu lists layers from front to back. Open a layer to see its sprites
in draw order and select an unlocked sprite. **Lock layer** locks the current
members together as one undoable edit. Save Stage to keep their locks.
**Isolate this layer** temporarily hides sprites in other layers in the editor.
Use **Show all sprite layers** to restore them.

- **Sorting Layer** gives the layer a numeric priority. Higher numbers draw
  later. **Layer Name** distinguishes layers at the same priority, in
  alphabetical order. An empty name appears as Default.
- **Order** places a sprite within a layer. For a multi-part character,
  give the parts the same **Sorting Group** and **Group Order**. The group
  draws together at that priority, with **Order** arranging the parts.
  Different groups tied at one priority sort by name.
- **Sort Y** breaks an order tie by drawing the lower point in front.
  Set **Sort Origin** to the offset from the pivot to the character's feet
  in local units. Moving or rotating the parent moves that point too.
  A sprite with Sort Y off uses a comparison height of zero. The persistent
  entity ID breaks remaining ties.

### Backgrounds and sprite snapping

**Parallax** controls the fraction of camera movement visible on each axis.
Leave both values at 1 for ordinary world art. Set X to 0.5 and Y to 0 for a
distant skyline that scrolls at half speed horizontally and follows vertical
camera movement. **Camera Relative** follows both axes, treating the world
position as an offset from the camera center.

Enable **Repeat X** or **Repeat Y** on the default material to fill the
camera view along that axis. The sprite size defines one tile. The renderer
draws the copies on one quad per view and preserves the pattern as the camera
moves or changes aspect. Stage bounds still describe the authored tile.

**Pixel Snap** rounds the displayed pivot to the sprite's source pixel grid
even when camera sprite snapping is disabled. When the camera snaps all
sprites, its pixels per unit take precedence. Each camera computes these
effects independently. Gameplay and saved transforms stay continuous.

## Sound and music

Drag a WAV sound or an Ogg or MP3 music track from **Content** into Stage.
Double-clicking the asset places it at the camera focus. You can also use
**Create → Sound** or **Create → Music** and choose the file in **Details**.
For a sound that moves with a character, attach **PlaySoundEntityData** to
the character through **Add component**.

Use the play and stop icons in the component header to audition the current
asset. Each audition reads the asset again and uses the source's **Volume**
and **Loop** settings. It plays immediately at the center of the stereo field
so you can check the clip independently of gameplay. Starting another
audition or leaving Stage stops the previous one.

- **Volume** multiplies the game’s sound or music level. Zero silences the
  source and one uses the full category level.
- **Trigger** is an optional, case-sensitive event name. Leave it empty for
  autoplay. Retriggering restarts the source. Separate entities can play the
  same clip independently.
- **Delay Seconds** holds a sound for the given amount of simulation time.
- **Radius** sets the distance in world units where a sound fades to silence.
  A positive radius shows a ring around the selected source and enables
  stereo positioning relative to the primary camera.
  Zero makes the sound global. Music is always global.

For example, import a ruby pickup cue and a looping score, then create both
sources with [Stage automation](../engine/automation.md).

```lua
local stage = kaiju.stage.current()
stage:create("sound", {name="CueRuby", fields={
    SoundId="Content/Audio/ruby.wav", Trigger="ruby", Volume=0.85
}})
stage:create("music", {name="Score", fields={
    MusicId="Content/Audio/velvet.ogg", Loop=true, Volume=0.7
}})
```

In Go, import `kaijuengine.com/engine_entity_data/engine_entity_data_audio`
as `stageaudio`. Call `stageaudio.Trigger(cueEntity, "ruby")` when the player
collects a ruby. The function returns whether a matching source was found.
Playback starts after gameplay updates. Destroying the entity stops its voice.

With an attached editor and a source selected in Stage, run
`kaiju.editor.actions.run("stage.previewAudio")` to audition the first audio
component and `kaiju.editor.actions.run("stage.stopAudio")` in a separate
script to stop it. The creation actions are `stage.spawnSound` and
`stage.spawnMusic`. Headless scripts can create and edit sources without
opening an audio device.

## Transform Tools

Choose **Move** (`W`), **Rotate** (`E`), **Scale** (`R`), or **Unified** (`T`) with the pointer over the viewport. You can also use the Stage toolbar. The active tool stays selected when you clear the selection. Choose **Select** or toggle the same tool again to hide it.

The gizmo appears at the last selected entity in the active pane. Red, green, and blue represent world X, Y, and Z. Hover near a shaft or ring to see which handle will respond. In perspective, an axis facing the camera has a dot or cross at its end. Drag it vertically.

| Tool | Handles |
| --- | --- |
| Move | Drag an arrow or its shaft along an axis. Drag a colored square in its plane, or the white center parallel to the screen. A ruler and the original bounds show displacement. |
| Rotate | Drag a colored ring around its axis. Drag the outer white ring for view rotation, or scrub the center horizontally. Hold `L` as you grab the center for trackball rotation. Moving farther from the center gives finer angular control on the rings. |
| Scale | Drag a box or shaft along an axis, a plane handle along two axes, or the center diamond diagonally up and right to grow uniformly. The opposite direction shrinks the selection. |
| Unified | Arrows move, arcs rotate, and boxes scale. The center and planes move by default. Hold `L` when grabbing either to scale. |

### Precision and placement

- Hold `Q` before grabbing to expand the tool. Press `B` to bring the handles to the pointer for one drag. The tether points back to the actual pivot.
- Hold `I` and drag directly on a selected mesh to choose the closest projected axis from your initial direction.
- Hold `K` and drag the center to place a temporary pivot on a vertex, edge, corner, origin, or surface. It stays when you change tools. Press `Escape` outside a drag or change selection to reset it.
- Press `X`, `Y`, or `Z` during a drag to constrain it. Repeat the key to return to the center operation. With Move or Scale, `Shift` plus an axis excludes it.
- Press `Shift` after grabbing for fine adjustments. Holding it **before** starting a Move drag leaves a duplicate at the original position.
- Hold `Ctrl` (Command on macOS) for increment snapping. Set increments under **Settings → Editor → Snapping**. Zero uses 1 m, 15°, and 0.1× respectively.
- During Move, hold `N` to preview and snap to nearby centers, edges, vertices, origins, or equal gaps. Hold `U` to place on a surface instead. Add `A` to align the last selected object's up axis with the surface normal. Scroll for height or hold `R` while scrolling for rotation. Keep placement keys down through release.
- Type a distance, angle in degrees, or scale factor during a drag. Try `25cm`, `360/7`, or `*1.5`. Use Backspace to correct or Delete to clear. Enter or release commits a valid preview in one undo step. Escape cancels. An incomplete expression cancels on release.
- Adjust size, line thickness, hit radius, opacity, and animation under **Settings → Editor → Transform gizmos**.

Nonuniform world scaling of a rotated object uses the lengths of its stretched local axes. The transform stores rotation and scale without shear. Surface placement uses resident mesh geometry, which can be coarser than the visible detail on streamed assets.

## Contextual viewport tools

An active tool takes the place of the transform controls until you choose
**Stop** or press **Escape**. Its buttons can also appear in the Details
and Content headers. A pinned inspector keeps showing the pinned entity.
Collapsed and maximized layouts stay as you left them. Tool shortcuts
yield to text entry and fly navigation. Leaving Stage closes the tool.

For a native tool, implement `editor_stage_view.InteractiveViewportTool`
and pass it to `StageView.BeginInteractiveTool`. Check the result before
allocating preview resources. Return true from `UpdateViewportTool` to
consume pointer input. The optional `ViewportToolControls()` method returns
`ToolControls` with short, labeled actions for `Toolbar`, `Details` and
`Shelf`, plus an optional overlay update. Supply a `hid.KeyPress` on
an action to claim that exact shortcut while active. Reserve Escape and
Space for the editor. Release drawings and callbacks in `StopViewportTool`.

For a brush, pass one mutable before/after memento to `BeginToolStroke`
on left press. Only preview edits if the call succeeds. Update the final
values through release, when Stage adds the memento as one undo step.
Call `CancelToolStroke` for a no-op. Leaving the viewport, losing focus,
changing selection or stopping the tool rolls the preview back. Set
`SelectionBound` to also close the tool on a selection change.

To resume after visiting a related asset, implement
`ViewportToolResume() func() editor_stage_view.InteractiveViewportTool`.
Capture settings such as the layer ID and brush by value. Recheck the
target when the factory runs and return nil if it is unavailable. An
in-progress stroke cannot be resumed.

## Hotkeys

| Key | Action |
|-----|--------|
| `Tab` | Toggle between 3D/2D camera modes |
| `W` | Move tool |
| `E` | Rotate tool |
| `R` | Scale tool |
| `T` | Unified transform tool |
| `Alt+W` | Wireframe move |
| `Alt+E` | Wireframe rotate |
| `Alt+R` | Wireframe scale |
| `F` | Focus camera on selection |
| `Delete` | Delete selected entities |
| `Ctrl+D` | Duplicate selected entities |
| `Ctrl+Z` | Undo |
| `Ctrl+Y` | Redo |

## First-Time Developer Experience (FTDE)
When opening the Stage Workspace for the first time, you'll see a welcome prompt that introduces you to the basic concepts and provides guidance on getting started with scene creation.
