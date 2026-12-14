![Kaiju Engine](https://github.com/KaijuEngine/kaiju_media_files/raw/refs/heads/master/docs/index.md/kaiju_engine_text_wide_logo.png)

# Kaiju Engine

Kaiju was traditionally coded over the past 10 years to create 2D/3D games, I now build on my design and learnings with AI acceleration. My goal, someone who dabbles in art as a hobby, is to create an engine that gives control for artists, and AI acceleration to developers.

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

The editor executable doubles as a command-line tool. Run `.\kaijuengine.com.exe guide` in PowerShell or `./kaijuengine.com guide` on Linux and macOS for an offline walkthrough. See the [Lua API and examples](docs/engine/automation.md), [automation skill](agent_skill/kaijuengine-automation/SKILL.md) and [documentation index for agents](docs/llms.txt).

## Game development in Go and Lua

The Kaiju editor is itself a game running on Kaiju. I originally ported my C engine to Go (Golang) because I liked how straightforward it was to write and read. Today you can follow a call from your gameplay code into the engine in the same language.

- **Write a gameplay component.** The [Spinner example](docs/engine/gameplay_components.md) exposes rotation speed in the inspector. An artist can tune each object while the programmer controls how it moves.
- **Build a reusable editor tool.** The [Create Stairs Lua extension](docs/editor/plugins.md#try-a-lua-extension) lets a level designer set the step count, rise, depth, width and material, then preview the staircase. Lua extensions hot reload. Native Go plugins can add entire workspaces.
- **Customize the engine.** [Choose a project engine](docs/engine/project_engines.md) to pin a shared SDK, keep an editable copy of the runtime with your game, or work directly from a local Kaiju checkout.

[kaiju-editor-plugins.mp4](https://github.com/user-attachments/assets/4c7b7c65-f77b-47de-8d45-175dcb421afa)

## Visual tools for artists and level designers

Use the [Stage workspace](docs/editor/stage.md) to arrange a scene, edit individual objects and switch between 2D and 3D views. Kaiju watches your project's [Content folder](docs/editor/content/workspace.md) for changes as you work in other art tools.

[Watch the Kaiju editor introduction on YouTube](https://www.youtube.com/watch?v=cmjX_M6lEZE)

[editor.mp4](https://github.com/user-attachments/assets/d45511a2-2e22-4f47-a738-4affdd1cfc45)

### 2D game development

Switch to an orthographic view to position sprites and lay out a level on the X/Y plane. Animate sprites with sprite sheets and flipbooks.

[2d.mp4](https://github.com/user-attachments/assets/a3b1b53f-43ce-47bc-b1a7-1aa43c25e1a0)

### 3D rendering with Vulkan

Import [binary FBX models from Blender](docs/engine/fbx_importer.md) and use turntable or fly camera controls to compose a scene. Preview physically based materials and real-time shadows.

[3d.mp4](https://github.com/user-attachments/assets/7b5b1eb3-06ba-4827-8399-525b40d1cf09)

### Particle systems and visual effects

Combine emitters in the [VFX workspace](docs/editor/vfx.md) and tune effects like drifting smoke and falling rain in the live preview.

[particle_systems.mp4](https://github.com/user-attachments/assets/09331b78-f426-47c1-ba62-b1b896f5259a)

### Skeletal animation and keyframes

Play skeletal animations from imported meshes or [keyframe an object's position, rotation and scale](docs/engine/automation_animation.md#edit-and-inspect-a-timeline) directly in a stage.

[animation](https://github.com/user-attachments/assets/4e9bb101-cb09-40c3-bb03-f2a1207a04f9)

### Game UI with HTML and CSS

Build menus and HUDs in Go or use [HTML and CSS templates](docs/engine/ui/writing.md) for layout and styling. Kaiju renders the UI itself and binds events to Go functions.

[ui.mp4](https://github.com/user-attachments/assets/468b64c9-fb30-4b8a-83cf-1c7feee1a119)

### Physics and spatial audio

Use [Box3D physics](docs/engine/physics_constraints.md) for rigid bodies, collision queries and joints. Play music and position sound effects in 3D with `host.Audio()`. See [audio backends and platform support](src/soloud/README.md).

[physics.mp4](https://github.com/user-attachments/assets/3bd43af8-169e-405b-bd6a-44fbfc939afd)

### Live GLSL shader updates

Edit a GLSL shader and see the result in the running scene.

[live_shader.mp4](https://github.com/user-attachments/assets/4b715014-ccc7-49f4-9740-d717a820665b)

## Performance and profiling

The [Jungle Ruins benchmark](docs/engine/jungle_ruins_benchmark.md) measures how Kaiju handles a Blender scene with over 8 million placements. It includes hardware details, frame timings, Go allocation counts and instructions for repeating the tests. To investigate a slowdown in your own game, [record a Go execution trace](docs/engine/performance_profiling.md).

[development_velocity.mp4](https://github.com/user-attachments/assets/36bd06e8-dbe0-40ae-ab6a-8e8515949942)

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

<img width="1280" height="720" alt="Kaiju Engine running on multiple desktop platforms" src="https://github.com/user-attachments/assets/75e56325-54aa-4133-8902-f1fd987c44f3" />

### Breaking changes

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

[Discord](https://discord.gg/8rFPEu8U52) · [GitHub](https://github.com/KaijuEngine/kaiju) · [Brent Farris on X](https://twitter.com/ShieldCrush) · [Mailing list](https://www.freelists.org/list/kaijuengine) · [Sponsor Kaiju on GitHub](https://github.com/sponsors/BrentFarris)

## Star history

[![Star History Chart](https://star-history.dera.page/svg?repos=KaijuEngine/kaiju&type=Date)](https://star-history.dera.page/#KaijuEngine/kaiju&Date)
