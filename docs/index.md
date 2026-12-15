---
title: A game engine for artists and AI agents
description: Build 2D and 3D games in Kaiju's visual editor. Shape a scene by hand, ask an AI agent to make precise edits through MCP, and review the result before saving.
keywords: Kaiju Engine, game engine, Go, Lua, Vulkan, 2D, 3D, game editor, MCP, AI-assisted game development
---

<!-- Replace the src with the next showreel's permanent URL. -->
<video class="index-showreel" controls playsinline preload="metadata" aria-label="Kaiju Engine showreel"
    src="https://github.com/user-attachments/assets/6e30fd8a-aad2-4a20-9493-c4695eea6119">
    <a href="https://github.com/KaijuEngine/kaiju#readme">Watch the Kaiju Engine showreel on GitHub</a>
</video>

# A game engine for artists and AI agents {#kaiju-engine .index-title}

Shape a level in Kaiju's **visual editor**. Ask an **AI agent** to arrange a dozen columns or adjust a single keyframe. Review the change in the same scene, refine it by hand and decide what to save.

[Start with the editor](getting_started/start_with_editor.md){.md-button .md-button--primary}
[Connect an AI agent](engine/automation_mcp.md#choose-a-connection){.md-button}
{: .index-actions }

[Make a game in Go](getting_started/start_without_editor.md) · [Build from source](engine/build_from_source.md) · [Download a release](https://github.com/KaijuEngine/kaiju/releases)

## Art + AI development

Kaiju is an open source **2D and 3D game engine** written in Go and powered by Vulkan. Use the [Stage workspace](editor/stage.md) to place models, [edit materials](editor/material_studio.md) and [preview particle effects](editor/vfx.md). You can build and ship a game without an AI connection.

When you connect an agent through Kaiju's built-in **Model Context Protocol (MCP) server**, it can see your unsaved work and run Lua scripts in the open editor.

### Fine-tune a moving platform

Say you've animated a platform between two docks. The timing feels right, but halfway across, the platform blocks the player's view. To try this yourself, [create the moving platform](engine/automation_animation.md#create-a-moving-platform), open the **Lift** stage and [connect your agent](engine/automation_mcp.md#local-model-clients). Then ask for one change.

> Inspect the animation on Lift. Lower the middle keyframe by half a unit. Keep both docks, the endpoints and the two-second crossing time unchanged. Show me the new keyframe values and leave the stage unsaved.

At one second, the platform should now be at `(0, 0.5, 0)`. Review the motion in the editor, fine-tune it by hand or undo the entire Lua edit in one step.

### What else can an agent do?

| Task | Example |
| --- | --- |
| [Build a level](engine/automation.md#try-a-stage) | Arrange 12 columns in a courtyard and adjust the same columns by name on later runs. |
| [Import a mesh](engine/automation_assets.md#import-and-place-a-mesh) | Inspect a model before importing it, then place it in the scene. |
| [Design a HUD](engine/automation_ui.md#create-and-preview-a-hud) | Preview changes to the HTML and CSS before saving. |
| [Test gameplay](engine/automation_mcp.md#run-a-gameplay-test) | Replay input and step through a debug game one tick at a time. |

You can also run [Lua scripts](engine/automation.md) from the command line against a saved project. Run `.\kaijuengine.com.exe guide` in PowerShell or `./kaijuengine.com guide` on Linux and macOS for an offline walkthrough. Agents can start with the [documentation index](llms.txt).

## Game development in Go and Lua

The Kaiju editor is itself a game running on Kaiju. Write gameplay in **Go or Lua** and give artists controls they can adjust as they build a level.

- [Write a gameplay component](engine/gameplay_components.md). The Spinner example exposes rotation speed in the inspector so an artist can tune each object independently.
- [Extend the editor with Lua](editor/plugins.md#try-a-lua-extension). The Create Stairs tool lets a designer adjust the step count, rise and depth, then preview the staircase. Lua extensions reload when you save them.
- [Choose a project engine](engine/project_engines.md). Pin a shared SDK, keep an editable copy with your game or work from a local checkout.

## Performance and profiling

The [Jungle Ruins benchmark](engine/jungle_ruins_benchmark.md) measures how Kaiju renders a Blender scene with over 8 million placements. Explore frame timings and Go allocation counts, repeat the tests on your hardware or [record a Go execution trace](engine/performance_profiling.md) to investigate a slowdown in your own game.

## Build Kaiju from source

Develop on Windows, Linux or macOS and ship to those platforms or Android. Desktop builds need **Go 1.27+** and a Vulkan driver at runtime. With `CGO_ENABLED=0`, you can build without a C compiler. Android packaging requires the NDK.

[Check platform prerequisites](engine/build_from_source.md#prerequisites) · [Clone and build Kaiju](https://github.com/KaijuEngine/kaiju#build-kaiju-from-source)

**Upgrading a project?** The editor is under active development. Check the [breaking changes](https://github.com/KaijuEngine/kaiju#breaking-changes) before opening an older project.

## Join the community

[Kaiju blog](blog/index.md) · [GitHub](https://github.com/KaijuEngine/kaiju) · [Discord](https://discord.gg/8rFPEu8U52) · [Brent Farris on X](https://twitter.com/ShieldCrush) · [Sponsor Kaiju](https://github.com/sponsors/BrentFarris)
