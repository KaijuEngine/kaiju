---
title: Getting started with the Kaiju editor
description: Create a Kaiju project, place a cube and a camera in Stage, preview the shot and run your first scene.
keywords: Kaiju Engine, editor, getting started, Stage, camera, tutorial, game development
---

# Getting started with the editor

Build a small scene with a cube and a camera, then run it in a game window. You'll use the shapes that come with Kaiju, so you can follow along without importing assets or writing code.

## Get the editor {#installing-the-editor}

[Download the editor](https://github.com/KaijuEngine/kaiju/releases){.md-button .md-button--primary}
[Build from source](../engine/build_from_source.md){.md-button}

Kaiju is portable. Under **Assets** on the releases page, download the executable for your system. On Linux and macOS, open a terminal in the download folder and make the file executable before launching it.

| System | Launch the editor |
| --- | --- |
| Windows | Double-click `kaiju.exe`. |
| Linux | Run `chmod +x kaiju-linux`, then `./kaiju-linux`. |
| macOS | Run `chmod +x kaiju-macos`, then `./kaiju-macos`. |

You'll need a Vulkan driver to run the editor ([MoltenVK on macOS](../engine/build_from_source.md#macos-development)) and [Go 1.27 or newer](https://go.dev/dl/) to build your game. If the editor won't launch, check the [platform prerequisites](../engine/build_from_source.md#prerequisites).

## Update a nightly or restore the previous editor

Download the first signed nightly manually. Keep it in a writable folder outside
your project. Close other copies of the same editor before restarting.

1. Choose **Editor updates** on the project picker or **Help → Editor updates** in an open project.
2. Choose **Check for updates**, review the build and select **Download**. Kaiju verifies the signed release and matches your operating system and CPU. A nightly may lack a Mac build.
3. Choose **Restart and update**. Resolve the usual unsaved work prompt. Cancelling leaves the installed editor in place.

Kaiju checks that the new editor starts before reopening your project once.
Project and SDK upgrades still require confirmation. If startup fails, the
updater restores the previous editor. After 60 seconds without a response,
you can keep waiting or restore the previous version.

To undo an update later, choose **Roll back** in **Editor updates**. This
works offline and restores the executable with its compiled plugins. Changes
to the project, SDK, settings and plugin source folders remain on disk.

Keep the adjacent `<executable>.kaiju-update` folder with the editor. If
power loss interrupts replacement, close all editor instances and run
`Recover.exe` on Windows or `./Recover` on Linux and macOS from that folder.
It checks the pending operation and backup before restoring. If it reports
an unknown file, keep the folder and download a separate copy.

Source builds, unsigned nightlies and read-only installations offer a link
to releases. See [native plugin updates](../editor/plugins.md#nightly-updates)
if the editor asks you to rebuild a plugin first.

## Create a project {#launching-the-editor}

1. In the project picker, choose **New project**.
2. Enter `FirstGame` as the **Project name**. Under **Project folder**, browse to an empty folder. Kaiju puts the project files directly in that folder.
3. Leave **Template** set to **No template** and click **Create project**.

To reopen your project later, choose **Continue** or select it from the recent projects list. Use **Open folder...** to browse to a project that isn't listed.

Click **×** beside **Continue** or a recent project to remove it from the list. Its files stay on disk.

## Build your first stage

A **stage** is a scene in your game. Each object in the scene is an **entity**. In the [Stage workspace](../editor/stage.md), the **Hierarchy** lists the entities and **Details** shows the properties of the selected one.

1. Choose **Create → Cube (texturable)**. Kaiju selects the new **Cube** in the Hierarchy.
2. In **Details → Transform**, set **Position** to `0, 0, 0`. Enter the values in the X, Y and Z fields from left to right.
3. Set **Rotation** to `15, 30, 0` degrees so you can see three faces of the cube. Move the pointer over the viewport and press **F** to frame the selection.
4. Choose **Create → Camera**. Set its **Position** to `0, 0, 4` and leave **Rotation** at `0, 0, 0`. Kaiju makes the first camera you create the main game camera.
5. Press **Shift+V** over the viewport and choose **Pin preview 16:9**. The inset shows the cube from the game camera.

Try changing the camera's **Position Z** from `4` to `3`. The cube should look larger in the preview. You can orbit the editor view with **Alt+left drag** to see how the camera and cube line up without changing the shot.

## Save and run

Choose **File → Save stage** (**Ctrl+S**) and name the stage `Main`. Then press **F5** or choose **File → Run current stage**. Kaiju builds the game and opens a separate window. Look for the same view of the cube you saw in the inset.

The first stage you save becomes the game's **entry point**. When you have more than one stage, you can change it in [Settings → Project → Entry point stage](../editor/settings.md#general-settings).

Games use **Vulkan** by default. For a Windows x64 game, you can select [**D3D12**](../engine/direct3d12.md#build-and-run-a-game) in **Settings → Project → General → Renderer**. Leave Settings to save the choice, then press **F5**.

Choose **File → Build…** or press **Ctrl+B** (**Cmd+B** on Mac) to build the game from its entry point. The editor selects your current platform first. It starts in Debug and remembers your last choice of Debug or Release.

- **Build** creates the game files.
- **Build & Open** also opens the folder containing the finished build.
- **Build To...** lets you choose an output folder for this build only. If the folder contains files, the editor asks before replacing matching build files. For a standalone desktop build, choose **Release**. Debug builds still read assets from the project and must run with the project root as the working directory.
- **Build & Run** starts the game after a successful build. For Android Debug on Windows, it installs and launches the APK on a connected device.

The dialog shows progress and closes on success. If opening the folder or launching the game fails, you can retry that step without rebuilding.

On a Mac, select [**iOS** or **iOS Simulator**](../engine/build_from_source.md#building-ios-apps-in-the-editor) to build an app with Xcode. **Build & Run** installs and launches it on a paired device or a running simulator.

Select **Web** and click **Build** to [export a WebGPU game](../engine/webgpu.md) to `build/web`. Web uses Release without changing your preferred configuration. Your desktop renderer selection stays in effect for Play.

| Shortcut | What runs |
| --- | --- |
| **F5** | The stage open in the editor, in debug mode |
| **Ctrl+F5** | The game from its entry point, in debug mode |
| **Ctrl+Shift+F5** | The game from its entry point, in release mode |

## Editor controls

Use these defaults with the pointer over the Stage viewport. On macOS, use **Cmd** in place of **Ctrl**. You can change bindings in [Settings → Shortcuts](../editor/settings.md#shortcuts).

| Control | Action |
| --- | --- |
| **F** | Frame the selected entity |
| **Alt+left drag** / **Mouse wheel** | Orbit in 3D / zoom |
| **Right mouse button + WASD** | Hold the button to look around and use the keys to fly in 3D |
| **W**, **E**, **R** | Move, rotate or scale the selection |
| **T** | Show all three transform tools together |
| **X**, **Y**, **Z** | Constrain a drag to one axis |
| **Ctrl+D** | Duplicate the selection |
| **Ctrl+Z** / **Ctrl+Y** | Undo / redo |
| **C**, **H**, **D** | Toggle Content, Hierarchy or Details |

## Create a project from the command line {#launch-parameters}

To skip the project picker, run these commands in PowerShell from the folder containing the Windows release. The first creates a new project in an empty folder. If you already created it, use just the second command with your project path.

```powershell
.\kaiju.exe -newproject="C:\Games\FirstGame" -projectname="FirstGame"
.\kaiju.exe -openproject="C:\Games\FirstGame"
```

To start from a project template, add `-projecttemplate="C:\Games\Starter.zip"` to the first command. See [Choosing a project engine](../engine/project_engines.md) for more options.

## What to try next

- [Make the cube spin](../engine/gameplay_components.md) with a gameplay component and adjust its speed in **Details**.
- [Import a model](../editor/content/workspace.md) and drag it from **Content** into the scene.
- [Adjust the lighting](../editor/lighting/index.md) and compare the result in the camera preview.

## Video tutorials

<iframe src="https://www.youtube.com/embed/videoseries?list=PLHjh1dPXJAPE" title="Kaiju Engine Tutorials" loading="lazy" style="width: 100%; aspect-ratio: 16 / 9; border: 0;" allow="accelerometer; autoplay; clipboard-write; encrypted-media; gyroscope; picture-in-picture; web-share" referrerpolicy="strict-origin-when-cross-origin" allowfullscreen></iframe>

[Watch the Kaiju Engine Tutorials playlist on YouTube](https://www.youtube.com/playlist?list=PLHjh1dPXJAPE)
