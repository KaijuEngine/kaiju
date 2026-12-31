
---
title: Settings Workspace | Kaiju Engine Editor
description: The Settings Workspace provides a centralized interface for configuring project-specific and editor-wide settings in the Kaiju Engine Editor.
keywords: settings, workspace, editor, kaiju, configuration, project settings, plugin settings
---

# Settings Workspace
Open **Settings** in the workspace bar. Choose **Project**, **Editor**, **Workspaces**, **Shortcuts**, or **Plugins** in the sidebar. In a narrow window, the categories move above the inspector.

- Press **Ctrl+F** (**Cmd+F** on macOS) to search across categories by setting name, description, workspace, plugin, action ID, or key combination. Clear the search to return to the previous category.
- Click a group header to collapse or expand its fields. Select a subsection in the sidebar to expand it and scroll to it.
- Hover over a project or editor setting or focus its input to read the description at the bottom of the inspector.

## Project Settings
Project Settings are specific to the current project and affect how the project is built, run, and configured.

### General Settings
- **Name**: The display name of the project.
- Choose the **Entry point stage** by name. Select **None** to clear it. The project stores the stage ID.
- **Renderer** selects **Vulkan** (the default) or [**D3D12**](../engine/direct3d12.md#build-and-run-a-game) for Windows x64 games. Leave Settings to save, then use Play or rebuild the game. The editor keeps its own renderer. [Web exports](../engine/webgpu.md) use WebGPU automatically.
- **Archive Encryption Key**: Optional key for encrypting archived builds.
- **Web archive chunk size** sets the maximum size of each compressed content file in [web builds](../engine/webgpu.md#hosting). Enter a positive whole number of MB. New and existing projects default to 64 MB. The project stores overrides in `WebChunkSizeMB`.
- **Always package** keeps assets selected dynamically at runtime. Enter comma-separated content IDs, paths or stock names. For example, `Music/*.wav, UI/Pause.kui, OpenSans-*.bin` keeps the tracks directly in Music, the Pause document and the matching font faces. Each entry must match. Use forward slashes. The project stores this list in `KeepAssets`.

### Release content

In **Content**, right-click one or more assets and choose **Always package**. To include every source in a folder, open **Folder settings**, check **Always package this folder and its subfolders** and save. New imports inherit the folder rule. The editor stores both kinds of rules in the folder’s `.kaiju.json` manifest. An individual rule follows its file when renamed or moved. Embedded variants use their source file.

In **Settings → Project**, click **Show always packaged content** to review the current expression and all explicit rules. Search by path, ID or rule and filter by source. A row can have multiple badges. Hover to see the exact expressions, ancestor folders or Go export. Double-click to reveal a project asset, or right-click to edit a folder rule, remove the individual rule or copy a path. Stock files have no Content entry.

The count includes each explicit match once. Dependencies and ordinary Stage references can still keep an asset in the archive after its last explicit rule is removed. Malformed or unmatched expressions appear as warnings here and block release packaging.

Desktop, Android and Web releases start with the entry Stage, lighting profiles, explicitly exported content, references from game Go source and **Always package**. The packer follows dependencies through child assets, materials, UI, fonts and renderer resources. It retains runtime fallbacks and license files. The build log reports the number of project and stock entries included and stock entries skipped. Debug builds retain access to the full content database.

The scan recognizes Go string literals and SDK asset constants, skips comments and test files, and conservatively includes references in inactive game code. A name assembled from variables, supplied by a network service or loaded by an external package can escape static discovery. Add such assets to **Always package** or expose them in Content. Check a release build after changing runtime lookups.

For text, the packer combines referenced families with reachable CSS weights and styles. It keeps all sizes of a selected face so display scaling can change at runtime. To retain a family for runtime styling, match its `.bin` files. The matching atlases and glyph masks follow automatically.

### Android Settings
- **Root Project Name**: The name used for the Android project root.
- **Application Id**: The unique identifier for the Android application (e.g., com.example.myapp).

## Editor Settings
Editor Settings control the behavior and appearance of the Kaiju Engine Editor itself. These settings are global and persist across projects.

### Display
- On Windows x64, **Editor renderer (restart required)** selects **Vulkan** (default) or [**D3D12**](../engine/direct3d12.md#choose-the-editor-renderer) for all editor windows. Leave Settings to save, then restart the editor. Play and game builds keep using **Project → General → Renderer**.
- **Refresh Rate**: Target frame rate for the editor (default: 60 FPS).
- Enable **Use battery refresh rate** to set a separate frame rate on battery power.

### Interface

Use **Settings → Editor → Interface → UI scale** to resize the editor's text, icons and controls across projects. You can also search Settings for **font size**. This preference leaves game UI unchanged.

- **Automatic** follows the display scale and is the default.
- Choose **100% to 300%** in steps of 25 percentage points for a fixed size. For example, 175% sets the editor to 175% even if the desktop uses 150%.
- Choose **Custom** and enter a whole percentage such as **160**. Press Enter or leave the field to apply it. Press Escape to cancel an edit.

The editor updates immediately and saves your choice when you leave Settings. If the controls are hard to reach, launch with `KAIJU_UI_SCALE=1` to force 100%. Choose **Automatic**, leave Settings, then restart without the variable. While the variable is set, it overrides the saved value.

Adjust **UI scroll speed**, show or hide the viewport grid, and choose whether to show first-time tips.

### Viewport Display

In Stage, click the grid icon to toggle the grid. Click the arrow beside it to open **Viewport Display**. The same controls are available from the View menu. Use **Save grid defaults** to keep the current grid between sessions. **Restore grid** retrieves those preferences.

- **Editing** is the Stage default. It keeps the sky, fog, sun shafts, exposure, bloom and color grading. It skips the full-screen camera pass stack so lens distortion cannot move objects away from their selection outlines and click targets. The adaptive grid gets lighter over dark areas and darker against the bright sky. The red, green and blue axes represent X, Y and Z.
- **Modeling** helps you judge shapes and silhouettes against neutral gray. It keeps the grid and helpers and disables fog, sun shafts and all camera effects.
- **Production** hides the grid and editor helpers and restores the authored environment. To export an image without the editor, use a [production capture](../engine/automation.md#viewport-display).

In **Environment**, **Camera effects** controls all post-processing. With it on, check **Camera passes** to preview the stack from Lighting, including effects such as lens distortion and film grain. Distortion moves the displayed image while picking still uses the original projection. **Reset environment** restores the Editing defaults.

Adaptive spacing uses one scale across each pane and blends between steps of 1, 2 and 5 as you zoom. Lines fade together toward the horizon. Choose **Fixed** for a constant distance, or **Snap** to follow the translation increment. Changing the display leaves transform snapping untouched. Each pane projects its grid onto the corresponding world plane. Raised objects hide the grid while a floor on the plane still shows it.

**Lighting always shows the authored environment**, including unsaved lighting edits. Its display panel still lets you adjust the grid and markers. Switching back to Stage restores your temporary environment overrides. Those overrides stay out of the project and expire when you close the editor.

#### World markers

Open **Viewport Display → Markers** in Stage or Lighting. Turn on **Helpers** and **Show markers**, then choose which lights, cameras and effects to show. Icons stay the same size when zooming and remain readable in fog and bright sky. The default size is 24 logical pixels. Choose a size from 12 to 96.

Use **Behind geometry** to decide how walls and other surfaces affect icons.

| Mode | When geometry blocks the marker |
| --- | --- |
| Ghost (default) | Fade the icon to 25% opacity so its location remains visible. |
| Visible | Keep the icon at full strength. |
| Hidden | Hide the icon. |

**Save marker defaults** keeps the size, visibility, filters and occlusion mode in your editor preferences. **Restore markers** retrieves them. The shared **Helpers** toggle only affects the current session.

### File Browser
Kaiju opens its own file browser by default. Choose **Use System Browser…** in the browser header to open your system's picker in the current folder. Cancelling that picker returns you to Kaiju with your selection intact.

**Recent folders** in the sidebar lists the last five folders you selected or opened files from, including selections made through the system picker. Click a folder to navigate there or hover to see its full path. **Clear** removes the list without affecting recent projects.

An arrow badge marks symbolic links. You can browse linked folders and select linked files using the link's own path. File filters match the link name. The browser skips links whose targets are missing, inaccessible or cyclic.

Enable **Use System File Browser** to open system dialogs directly for subsequent requests, including project selection at startup. Kaiju still opens when the requested mode is unavailable. For mixed file and folder imports on systems that require separate dialogs, use the header button to choose **Select Files…** or **Select Folder…**. Linux requires KDialog or Zenity for system dialogs.

### External Editors
Configure paths to external applications for editing different file types:

- **Code Editor**: Path to your preferred code editor (default: "code" for VS Code).
- **Image Editor**: Path to image editing software.
- **Mesh Editor**: Path to 3D mesh editing software.
- **Audio Editor**: Path to audio editing software.

### Camera
Set **View distance** to control how far the editor camera sees in world units. The default is 10,000. Enter a value from 1 to 10,000 to bring the far clipping plane closer. Values outside that range restore the default. The setting persists across projects. Game cameras and their pinned previews use their own clipping planes.

- **Zoom Speed**: Speed of zooming in/out (default: 120).
- **Fly Speed**: Movement speed when flying (default: 10).
- **Fly X/Y Sensitivity**: Mouse sensitivity for camera rotation (default: 0.2).

### Snapping
Grid snapping increments for precise placement:

- **Translate Increment**: Snapping distance for position changes.
- **Rotate Increment**: Snapping angle for rotations.
- **Scale Increment**: Snapping factor for scaling.

### Build Tools
Paths to required build tools:

- **Android NDK**: Path to Android Native Development Kit (auto-detected if possible).
- **Java Home**: Path to Java installation (auto-detected from JAVA_HOME or common locations).

### MCP
Enable [MCP](../engine/automation_mcp.md) to expose the open project at `http://127.0.0.1:39393/mcp`. Use the eye button to reveal the key. Rotating it invalidates the previous key. Changing connection settings restarts the session and clears pending drafts.

[Lua automation](../engine/automation.md) can edit the stage with undo support by default. Grant saving, building and launching separately. The save grant covers stages, [UI sources](../engine/automation_ui.md) and [project imports](../engine/automation_assets.md). The same permissions apply to the local Scripting workspace when the listener is off. Building through an editor action also needs permission to save. Launching a build needs all three grants.

## Workspaces
Enable optional workspaces and use the arrows to reorder the workspace tabs. Required workspaces stay enabled. Changes take effect immediately.

## Shortcuts
Search for an action or key combination. Click a binding to replace it, **+** to add another, or **×** to clear the action’s shortcuts. The curved arrow restores that action’s defaults. If another action uses a default key, review the assignments before confirming.

**Reset** restores the whole shortcut profile. **Export** asks before overwriting an existing file. **Import** asks before replacing customized shortcuts.

## Plugin Settings
The Plugin Settings section manages [Lua extensions and native Go plugins](plugins.md). Use **Install Lua** for a public GitHub extension repository. Select **Install for this project only** to pin a local directory or GitHub extension in [extensions.lock](plugins.md#share-a-project-extension). Review shared project extensions before enabling them. Approvals are local to each user and revision.

### Managing Plugins
- **Global folder** opens the plugins directory in your file browser. Copy a local extension here for automatic reload across projects.
- **Recompile Editor** applies changes to native Go plugins.

### Plugin List
Each available plugin is displayed with:

- **Name**: Plugin name.
- **Description**: Brief description of the plugin's functionality.
- **Author**: Plugin author.
- **Version**: Plugin version.
- **Website**: Link to plugin website (if provided).
- **Enabled**: Checkbox to enable or disable the plugin.

## Saving Changes
Lua tools appear in the command palette once loaded. For native Go plugins, use **Recompile Editor** after toggling plugin states.

## Technical Notes
- Editor settings are stored in a JSON file in the user's application data directory.
- Project settings are stored in the project's config file.
- Some settings have automatic detection (e.g., Android NDK and Java Home paths).
- Native Go plugin changes require editor recompilation to take effect.
