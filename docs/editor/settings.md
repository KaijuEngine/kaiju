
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
- **Archive Encryption Key**: Optional key for encrypting archived builds.

### Android Settings
- **Root Project Name**: The name used for the Android project root.
- **Application Id**: The unique identifier for the Android application (e.g., com.example.myapp).

## Editor Settings
Editor Settings control the behavior and appearance of the Kaiju Engine Editor itself. These settings are global and persist across projects.

### Display
- **Refresh Rate**: Target frame rate for the editor (default: 60 FPS).
- Enable **Use battery refresh rate** to set a separate frame rate on battery power.

### Interface
Adjust **UI scroll speed**, show or hide the viewport grid, and choose whether to show first-time tips.

### File Browser
Kaiju opens its own file browser by default. Choose **Use System Browser…** in the browser header to open your system's picker in the current folder. Cancelling that picker returns you to Kaiju with your selection intact.

Enable **Use System File Browser** to open system dialogs directly for subsequent requests, including project selection at startup. Kaiju still opens when the requested mode is unavailable. For mixed file and folder imports on systems that require separate dialogs, use the header button to choose **Select Files…** or **Select Folder…**. Linux requires KDialog or Zenity for system dialogs.

### External Editors
Configure paths to external applications for editing different file types:

- **Code Editor**: Path to your preferred code editor (default: "code" for VS Code).
- **Image Editor**: Path to image editing software.
- **Mesh Editor**: Path to 3D mesh editing software.
- **Audio Editor**: Path to audio editing software.

### Camera
Settings for the editor's camera controls:

- **Zoom Speed**: Speed of zooming in/out (default: 120).
- **Fly Speed**: Movement speed when flying (default: 10).
- **Fly X/Y Sensitivity**: Mouse sensitivity for camera rotation (default: 0.2).

#### Tuning camera movement
If the viewport camera feels too fast, too slow, or difficult to aim, start by
adjusting these values before changing project content or input devices:

1. Open the Settings workspace from the main editor menu.
2. Select **Editor Settings** in the left panel.
3. Find the **Camera** group.
4. Lower **Fly Speed** when the camera jumps past small objects or when working
   on tightly scaled scenes.
5. Raise **Fly Speed** when navigating large stages, terrain, or imported meshes.
6. Lower **Fly X/Y Sensitivity** when small mouse movements rotate the viewport
   too aggressively.
7. Raise **Fly X/Y Sensitivity** when the viewport requires excessive mouse
   movement to turn.
8. Use **Zoom Speed** to tune scroll-wheel and zoom-drag behavior separately
   from free-flight movement.
9. Close the Settings workspace after editing; editor settings are saved when
   the workspace closes.

For repeatable troubleshooting, change one camera value at a time and relaunch
or reopen the editor workspace if the current viewport still feels stale. This
makes it easier to distinguish a persisted editor preference from a scene scale,
mouse DPI, or platform input issue.

### Snapping
Grid snapping increments for precise placement:

- **Translate Increment**: Snapping distance for position changes.
- **Rotate Increment**: Snapping angle for rotations.
- **Scale Increment**: Snapping factor for scaling.

### Build Tools
Paths to required build tools:

- **Android NDK**: Path to Android Native Development Kit (auto-detected if possible).
- **Java Home**: Path to Java installation (auto-detected from JAVA_HOME or common locations).

### Web API
Enable the Web API, set the port, or rotate the API key. Use the eye button to reveal or hide the key. Rotating it invalidates the previous key.

## Workspaces
Enable optional workspaces and use the arrows to reorder the workspace tabs. Required workspaces stay enabled. Changes take effect immediately.

## Shortcuts
Search for an action or key combination. Click a binding to replace it, **+** to add another, or **×** to clear the action’s shortcuts. Use **Reset**, **Export**, and **Import** to manage your shortcut profile.

## Plugin Settings
The Plugin Settings section allows you to manage editor plugins.

### Managing Plugins
- **Open folder** opens the plugins directory in your file browser.
- **Recompile Editor**: Button to recompile the editor with current plugin settings (only needed when plugin enable/disable state changes).

### Plugin List
Each available plugin is displayed with:

- **Name**: Plugin name.
- **Description**: Brief description of the plugin's functionality.
- **Author**: Plugin author.
- **Version**: Plugin version.
- **Website**: Link to plugin website (if provided).
- **Enabled**: Checkbox to enable or disable the plugin.

## Saving Changes
Settings are automatically saved when you close the Settings Workspace. For plugin changes that require recompilation, use the "Recompile Editor" button after toggling plugin states.

## Technical Notes
- Editor settings are stored in a JSON file in the user's application data directory.
- Project settings are stored in the project's config file.
- Some settings have automatic detection (e.g., Android NDK and Java Home paths).
- Plugin changes require editor recompilation to take effect.
