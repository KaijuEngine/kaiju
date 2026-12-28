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

## Resize Stage panels

Drag the right edge of **Hierarchy**, the left edge of **Details**, or the
top edge of **Content**. The viewport adjusts as you drag. Release the
mouse to save that panel's size in your editor preferences across projects.

If the window gets too small, Stage temporarily reduces panel sizes to
keep the viewport usable. Enlarge the window to restore your preferred sizes.

## Saving across workspaces

A dot beside a workspace name indicates unsaved changes. Choose **File → Save all**
or press **Ctrl+Shift+S** (**Cmd+Shift+S** on macOS) to save pending documents
in tab order. The editor waits for background saves. Canceling a prompt or
encountering an error stops the sequence and leaves earlier saves intact.

Choose **Edit → Action palette** or tap **Space** to search commands, including
**Validate Authoring** and **Open Playtest Results**. When a command is
unavailable, search results explain why. Only available commands can run. Dragging with Space still pans the
viewport. Change the palette shortcut or Save All under **Settings → Shortcuts**.
The menus and palette show the active bindings.

## Editor log

Click a status bar counter to see errors, warnings or information. Click the
latest message for all levels. Each view retains its latest 100 messages.
Use **Search recent messages** to filter that view by message text, time or
field value. The search ignores case and leaves the counters unchanged.
**Collapse** groups consecutive duplicates. **Copy visible** copies the
displayed rows. Turn off **Auto-scroll** to read earlier rows as messages
arrive. Right-click a message with a trace and choose **Copy with stack trace**
to include the call stack. **Clear** resets all views and counters and keeps
the log files.

## Closing the editor

The window close button, Alt+F4 and **Close Editor** in the Kaiju logo menu
check for unsaved work across tabs. If everything is saved, the editor closes
immediately. Otherwise, the warning lists the affected workspaces and names
the documents when available.

- **Cancel** or Escape returns to editing with your changes intact.
- **Discard and Close** exits without saving the listed edits.
- **Save All and Close** saves each item and waits for background saves to
  finish. A new Stage needs a name. A [Lua draft](scripting/index.md) needs
  a file location.

If you cancel a save or a save fails, the editor stays open. Completed saves
remain on disk. Try closing again to see which edits still need attention.

## Stage View
The Stage View is the heart of the Stage Workspace, displaying your scene in either 3D or 2D mode. You can toggle between camera modes using the dimension toggle button.

Use **Create → Light** to place a light in Stage. Switch to the
[Lighting workspace](lighting/index.md) to preview shadows, fog, reflections
and camera effects from the same viewpoint.

### Camera Modes
- **3D Mode**: Full 3D perspective view with turntable-style and fly camera controls
- **2D Mode**: Orthographic X/Y view for 2D game development

### Select overlapping entities

Left-click a spot repeatedly to step through the entities under the pointer
from nearest to farthest. After the last entity, the next click selects the
first one again. You can pause between clicks. Moving to another spot or
changing the view starts over.

Right-click without moving the camera to open a scrollable list. Choose a
row to select that entity, or press **Escape** or click outside to cancel.
For example, if a fence hides a crate and a wall, choosing the crate makes
the next click at the original spot select the wall.

The list includes meshes, sprites and enabled markers, including sound
sources at the same position. Each entity appears once. Locked and inactive
entities are skipped. Stage uses the GPU for the visible hit and tests
stored geometry for deeper hits, so hidden animated or displaced surfaces
may differ from the current rendered pose.

Shift-click adds to the selection. Ctrl-click (Cmd-click on macOS) toggles
an entity. Drag a selection box to select visible entities.

### Navigation

Slide two fingers to pan. In 3D, hold Alt (Option on macOS) as you start the slide to orbit. Pinch to zoom toward the pointer. One finger still moves the pointer. The same pan and pinch controls work on 2D canvases, the material graph and image previews. Slide over a timeline to move through time or tracks, and pinch to change its time scale. Slide over a list to scroll it.

On a touchscreen, tap controls or drag with one finger. Place two fingers
over the view you want to navigate. Slide to pan, pinch to zoom around
their midpoint, or hold Alt (Option on macOS) when starting a slide to
orbit in 3D. The gesture stays with that view even if you cross a panel
boundary. A second finger cancels a pending tap but leaves an active drag
with its original finger. Lift both fingers before starting another action.

Under **Settings → Editor → Interface → Touchpad detection**, Automatic uses native gestures and keeps wheel zoom when the system reports wheel input alone. Prefer touchpad maps unidentified wheel movement to pan. Prefer mouse also keeps wheel zoom for precise scrolling from an unknown source. When a driver combines devices the override applies to both. It cannot restore missing gestures. These editor choices do not change a game's input map.

- **Mouse Controls**:
  - Hold the right mouse button in the 3D viewport to look around. The cursor hides and stays at the starting point until you release the button or the window loses focus.
  - Alt + Left-click and drag: Rotate camera (3D) or pan (2D)
  - Alt + Right-click and drag: Zoom along the view axis in 3D or pan in 2D
  - Scroll the mouse wheel to zoom in or out around the cursor in 3D and 2D. No modifier key is needed.
- **Keyboard Controls**:
  - Right-click + W/A/S/D: Move camera (when in fly mode)
  - Right-click + scroll wheel: Increase/decrease camera fly speed

### Inspect a navigation mesh

Choose the map icon beside the grid button or open **View mode → Navigation tools**.
The panel uses the current Stage, including unsaved component and transform edits.
Start with one **NavigationSettings** component and put **NavigationSurface** on
each floor or obstacle. See [navigation components](../engine/navigation.md)
for collision sources, water, agent profiles and links.

1. Wait for the preview to report **ready**. Choose a **Profile** to inspect
   the space available to that agent. Green indicates walkable surfaces and
   blue indicates swimming areas. **Slope preview** in the view menu is a
   separate geometric check that cannot tell you whether a route exists.
2. Choose **Probe path**. Click a start point and a destination on the mesh.
   A cyan line shows a route. Press **Esc** to cancel picking or **Clear path**
   to remove both points. For stacked floors, set **Min Y** and **Max Y** in
   metres. Set both to zero to restore all floors. **X-ray** reveals overlays
   behind scenery. The chevron collapses the panel while you work.
3. Select an entity with **NavigationSilhouette** and toggle **Disabled** in
   Details. A closed passage can produce a dashed, blocked path. Opening it
   reconnects the mesh and the probe updates. A red **NavigationCut** removes
   space permanently and can make the destination unreachable.
4. Use **Planner** to inspect search nodes, clearance, connectivity, portals
   and sectors. Use **Baker** for the detailed mesh and intermediate geometry.
   Heightfields, compact spans, contours, regions and tile cache data focus on
   a single tile. Set the probe start inside the tile you want to inspect.

**Bake** reuses unchanged tiles. **Rebuild** starts a fresh preview. **Clear**
discards the preview. Save the Stage to update the navigation asset used in Play.
For live agent paths, steering and pending updates, choose **Run with live preview**
in the view menu's **Live game and HUD** section, then enable **Play overlay**
in Navigation. See [navigation automation](../engine/automation_navigation.md)
to drive the same checks through Lua and MCP.

## Hierarchy Panel
Located on the left side, the Hierarchy Panel displays all entities in your scene as a tree structure. This panel allows you to:

- Select entities by clicking on them
- Drag and drop entities to reorder them in the hierarchy
- Search by part of a name or paste a complete entity ID. Matching rows and
  their parents appear even in collapsed branches. Clear the search to
  restore the previous expansion state.
- Combine the name or ID with filters such as `component:Camera locked:false`
  or `hidden:true`. The count beside **Hierarchy** shows selected entities
  over the total in the Stage, including rows hidden by filters.
- Open **Edit** to see which Stage operation **Undo** or **Redo** will apply.

### Entity Management
- **Selection**: Click on an entity name to select it
- **Multi-selection**: Hold `Ctrl` to select multiple entities
- **Parenting**: Drag entities onto others to create parent-child relationships

Right-click a hierarchy row to rename, duplicate or focus the selection.
**Copy hierarchy path** copies a slash-separated path such as `House/Door`.
Use Up and Down to navigate a context menu, Enter to run the highlighted
command and Escape to close it.
**Copy entity ID** targets the clicked row, including locked rows.
**Create child** adds an entity at the clicked parent's local origin with
zero rotation and unit scale, then selects it.

## Details Panel
The Details Panel, positioned on the right side, shows properties of the currently selected entity or entities. It provides:

- **Transform Controls**: Position, rotation, and scale inputs
- **Add component** attaches [Go or Lua gameplay](../engine/gameplay_components.md) and built-in components.
- **Shader Parameters**: Material and shader settings
- **Content References**: Links to assets and resources

Use **Find a component or property** to filter the attached components.
A component name shows all its exposed fields. Matching a field shows just
that property and its component heading. Clear the search to restore
collapsed groups.

### Editing transforms

Press Enter or leave a field to commit a number. Invalid input is highlighted
and the previous value is restored on submission. A dash marks axes with
different values. Editing one axis preserves the other axes on each object.
When a parent and its child are both selected, transform edits target the
parent so the child follows it once.

Right-click **Position**, **Rotation** or **Scale** to copy, paste or reset
the vector. Copy identifies the source when several roots are selected.
**Reset all transforms** restores local position and rotation to zero and
scale to one in a single undo step.

## Content Panel
At the bottom of the interface, the Content Panel serves as an asset browser where you can:

- Browse available assets by type and tags
- Search for specific content
- Drag assets directly into the scene
- Preview assets before placement

Use the **×** beside the shelf search to clear the search text, included
filters and Alt-click exclusions together.

### Texture Preview

Right-click a texture in either grid or list view and choose **Preview** at the top of the menu to inspect it in a large, read-only modal over a checkerboard background. The header shows the asset name, original pixel dimensions, and current zoom percentage.

| Control | Behavior |
| --- | --- |
| Mouse wheel | Zoom toward or away from the cursor |
| Left-click and drag | Pan the image within its bounds |
| **Fit** | Recenter and scale the entire texture into view |
| `Escape`, close button, or backdrop click | Close the preview and restore Stage focus |

The preview preserves the texture's original aspect ratio, configured filtering (`Nearest` or `Linear`), and alpha transparency, and automatically refits when the window resizes.

With an attached editor, run `kaiju.editor.actions.run("stage.previewTexture", {id="<asset-id>"})` to open the preview for a texture asset ID and `kaiju.editor.actions.run("stage.closeTexturePreview")` to close it.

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

Drag anywhere on the orientation widget in the upper right of the active 3D perspective pane to orbit around the current focus point. Click an axis tip or its shaft to snap to that view. Solid **X**, **Y** and **Z** tips show the positive sides. Outlined tips with a minus sign show the negative sides. Hover to see the view name and sign.

**+Z** gives the front view, **−Z** the back, **+X** the right, **−X** the left, **+Y** the top and **−Y** the bottom. When looking straight along an axis, click its center tip to flip to the opposite side. Snapping preserves distance and perspective. Fixed orthographic panes keep their own orientation.

The gizmo appears at the last selected entity in the active pane. Click **World** on the toolbar to switch to **Local**. World is the default. Local uses the last selected entity’s rotation, including its parents, for the whole selection. The axes stay fixed from press to release. This applies to Move, Rotate, Scale and Unified, including typed distances and increment snapping. The switch leaves the saved scene and inspector coordinates unchanged.

Move arrows point along **+X** (red), **+Y** (green), and **+Z** (blue) in the chosen space. Hover over an arrow to see its axis. When you look along an axis, a dot means the positive direction points toward you and a cross means it points away. Drag up to increase that coordinate or down to decrease it.

A camera looks along its **local −Z**. For example, a camera at (0, 0, 5) with zero rotation looks toward the origin. Dragging it along world +Z moves it farther from the origin. To aim a camera from the current viewpoint, right-click it in the hierarchy and choose **Align with view**. This sets its position and orientation and leaves its projection settings alone. For ordinary objects the same command aims local +Z down the view.

With a transform tool active, the gold **View −Z** marker shows the selected camera’s viewing direction in either space. For example, in Local mode the blue arrow points straight back from the lens.

Attached editor automation can use `kaiju.editor.actions.run("stage.setTransformSpace", {space="local"})` or `{space="world"}`. Use `kaiju.editor.actions.run("stage.orientView", {axis="+Z"})` for a signed view. Both actions operate on the editor without editing Stage data.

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
