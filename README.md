https://github.com/user-attachments/assets/6e30fd8a-aad2-4a20-9493-c4695eea6119

<!-- ![Kaiju Engine](https://github.com/KaijuEngine/kaiju_media_files/raw/refs/heads/master/docs/index.md/kaiju_engine_text_wide_logo.png) -->

# Kaiju Engine

Kaiju was traditionally coded over the past 10 years to create 2D/3D games, I now build on my design and learnings with AI acceleration. My goal, someone who dabbles in art as a hobby, is to create an engine that gives control for artists, and AI acceleration to developers.

**[Documentation](https://kaijuengine.com/)**

## Art + AI Development

**Why waste your tokens building engines, when you can build games?**

Stop wasting your time and tokens having your AI generate complete games. Instead, build off a constantly improving game engine like Kaiju and spend more of your time and tokens making your actual games. Kaiju aims to not just be a toy game demo/showcase engine, it aims to be a complete end-to-end, high performance, modern game engine to create actual completed games. We build the power/performance, the renderer, the tools, and the infrastructure; you build your games.

Kaiju is aiming to be the Blender of game engines. The entire system is scriptable and has a built-in Model Context Protocol (MCP) server. You have tools to fine tune your creations and you have the raw power to change anything about the engine with just a single prompt.

## An open source 2D and 3D game engine written in Go

Kaiju pairs a **Vulkan renderer** with a **visual game editor**. Write gameplay in Go or Lua, build levels by hand, and connect an AI coding agent through the built-in **Model Context Protocol (MCP) server**. You can use the editor and ship your game without an AI connection.

[Start with the editor](docs/getting_started/start_with_editor.md) · [Make a game in Go](docs/getting_started/start_without_editor.md) · [Connect an MCP client](docs/engine/automation_mcp.md#choose-a-connection) · [Build from source](#build-kaiju-from-source)

**Project status** — The editor is under active development. If you're upgrading an existing project, read the [breaking changes](#breaking-changes) first.

## AI-assisted game development with MCP and Lua

Say you've animated a platform between two docks. The timing feels right, but the platform rises too high and blocks the player's view. To try this in Kaiju, [create the moving platform](docs/engine/automation_animation.md#create-a-moving-platform), open the Lift stage in the editor and [connect your agent](docs/engine/automation_mcp.md#local-model-clients). Then ask it to make one change.

> Inspect the animation on Lift. Lower the middle keyframe by half a unit. Keep both docks, the endpoints and the two-second crossing time unchanged. Show me the new keyframe values and leave the stage unsaved.

At one second, the platform should now be at `(0, 0.5, 0)`. An attached agent can see your unsaved edits. Kaiju groups the stage changes from a successful Lua script into one undo step. You can fine-tune the motion yourself or undo the change to restore the original path.

### What can an AI agent do in Kaiju?

| Task | How it works |
| --- | --- |
| [Edit a level](docs/engine/automation.md#try-a-stage) | Run a Lua script in the editor or headlessly against a saved project. The [courtyard example](docs/examples/automation/courtyard.lua) places 12 columns in a circle and updates them by name on later runs. |
| [Import game assets](docs/engine/automation_assets.md#import-and-place-a-mesh) | Inspect a mesh before importing it, then place it in a scene. |
| [Design a game HUD](docs/engine/automation_ui.md#create-and-preview-a-hud) | Edit HTML and CSS, render a draft in the editor, and review the image before saving the source files. |
| [Test gameplay](docs/engine/automation_mcp.md#run-a-gameplay-test) | Pause a debug game, replay input and step the simulation. The [platform test](docs/examples/automation/check_platform.lua) checks the original one-unit rise and verifies that pausing stops the lift. |
| [Configure crash reporting](docs/engine/crash_reporting.md) | Let desktop players review a crash report and open a GitHub issue draft or send it to your HTTPS endpoint. |

The editor executable doubles as a command-line tool. Run `.\kaijuengine.com.exe guide` in PowerShell or `./kaijuengine.com guide` on Linux and macOS for an offline walkthrough. See the [Lua API and examples](docs/engine/automation.md), [automation skill](agent_skill/kaijuengine-automation/SKILL.md) and [documentation index for agents](docs/llms.txt).

## Game development in Go and Lua

The Kaiju editor is itself a game running on Kaiju. I originally ported my C engine to Go (Golang) because I liked how straightforward it was to write and read. Today you can follow a call from your gameplay code into the engine in the same language.

- **Write a gameplay component.** The [Spinner example](docs/engine/gameplay_components.md) exposes rotation speed in the inspector. An artist can tune each object while the programmer controls how it moves.
- **Build a reusable editor tool.** The [Create Stairs Lua extension](docs/editor/plugins.md#try-a-lua-extension) lets a level designer set the step count, rise, depth, width and material, then preview the staircase. Lua extensions hot reload. Native Go plugins can add entire workspaces.
- **Customize the engine.** [Choose a project engine](docs/engine/project_engines.md) to pin a shared SDK, keep an editable copy of the runtime with your game, or work directly from a local Kaiju checkout.

## Performance and profiling

The [Jungle Ruins benchmark](docs/engine/jungle_ruins_benchmark.md) measures how Kaiju handles a Blender scene with over 8 million placements. It includes hardware details, frame timings, Go allocation counts and instructions for repeating the tests. To investigate a slowdown in your own game, [record a Go execution trace](docs/engine/performance_profiling.md).

## Build Kaiju from source

Develop on Windows, Linux or macOS and target those platforms or Android. Desktop builds need **Go 1.27+** and a Vulkan driver at runtime. With `CGO_ENABLED=0`, you can build without a C compiler. Android packaging requires the NDK. See the [platform prerequisites](docs/engine/build_from_source.md#prerequisites).

Clone the repository with its font generation tools and build the desktop editor using the commands for your shell.

**Linux and macOS**

```sh
git clone --recurse-submodules https://github.com/KaijuEngine/kaiju.git
cd kaiju/src
CGO_ENABLED=0 go build -tags="debug,editor,filedrop" -o ../ ./
cd ..
./kaijuengine.com guide
```

**Windows PowerShell**

```powershell
git clone --recurse-submodules https://github.com/KaijuEngine/kaiju.git
cd kaiju/src
$env:CGO_ENABLED = "0"
go build -tags="debug,editor,filedrop" -o ../ ./
cd ..
.\kaijuengine.com.exe guide
```

Run the executable without `guide` to open the editor. If you cloned without submodules, run `git submodule update --init --recursive` from the repository root to fetch the content tools.

### Breaking changes

**2026-12-29 — Vulkan handles** ([#994](https://github.com/KaijuEngine/kaiju/pull/994))

Only code that uses Vulkan handles directly needs updating. Non-dispatchable handles such as images, image views and fences now use `uint64` so Go’s garbage collector won’t treat GPU IDs as pointers. Replace `view != nil` with `view != 0` or `view != vk.NullImageView`. Keep using `nil` for instances, physical devices, devices, queues and command buffers.

`gpu_types.GpuHandle.Handle` and the surface argument to `GPUPhysicalDevice.RefreshSurfaceCapabilities` now use `uint64`. If you access the embedded field on `gpu_types.Queue` or `GPULogicalDevice` directly, use `DispatchHandle` in place of `GpuHandle`. The promoted `Handle` field and methods are still available.

**2026-12-11 — Project Content layout** ([`27dc09542`](https://github.com/KaijuEngine/kaiju/commit/27dc095427130dcc6103d9d3f0198f173646b269))

Projects using the old Content database and separate configuration folders are incompatible with this version. **There is no automatic migration.** Create a new project and place your source files directly in `Content/`.

Commit the source files and each folder’s `.kaiju.json` manifest to preserve identities and inherited settings. Leave the generated `.kaiju/` cache out of version control. See the [Content workspace guide](docs/editor/content/workspace.md) for details.

## Documentation and contributing

Read the [Kaiju documentation](docs/index.md), [editor development notes](src/editor/README.md) or [AGENTS.md](AGENTS.md). The engine is available under the [MIT License](LICENSE).

To preview the documentation locally, run these commands from the repository root.

```sh
pip install mkdocs mkdocs-material
mkdocs serve -w ./docs
```

## Join the community

[Brent Farris on X](https://twitter.com/ShieldCrush) · [Discord](https://discord.gg/8rFPEu8U52)
