# Choosing a project engine

New projects use a shared, versioned copy of the runtime source. Choose **File → Project engine** to see or change the selection. The editor refreshes component discovery after a switch. Rebuild the game to use the new engine.

| Mode | Runtime source | What to keep in version control |
| --- | --- | --- |
| Managed | A shared SDK identified by the SHA-256 digest of the exported runtime files | `engine.json` with its exact version |
| Embedded | An editable copy in the project's `kaiju/` directory | `engine.json` and the complete `kaiju/` tree |
| Custom | A local Kaiju repository or its `src/` module | `engine.json` with a project-relative path when sharing a checkout layout |

Managed SDKs live in the OS user cache under `Kaiju/SDKs/<version>`. Set `KAIJU_SDK_ROOT` to choose a different parent directory, for example on a build machine. A packaged editor stores the runtime version in its source archive so it can locate an installed SDK without unpacking the bundled sources again. A raw-source editor computes the version from its local sources. The version covers the exact file paths and bytes, so different checkouts or line endings can produce different pins.

Keep managed SDK files unchanged. If the pin is missing, Kaiju can restore it from an editor with the same runtime. For an older pin, copy the matching SDK directory from another machine or use the matching editor. Kaiju reports a modified or unavailable SDK. Selecting managed again explicitly picks the current editor's SDK.

New exports omit debugger executables, including numbered copies such as `__debug_bin.exe123`. Older SDKs keep their original pins. Leave any such files in those SDKs until you switch the project to a new version.

Kaiju records a successful install or full verification in the local user cache under `Kaiju/SDKVerification`. On subsequent opens it checks the paths, sizes, modification times and file modes against that record. A missing record or a change triggers a full SHA-256 check. A same-size edit with a preserved modification time can escape the metadata check. Set `KAIJU_VERIFY_SDK=1` before launching the editor or a build to force a full check when resolving the SDK.

To start in a freshly cloned repository, select the clone's root folder in **New Project**. The folder can contain a `.git` directory and nothing else. Kaiju preserves that directory even when applying a project template. The same rule applies to `-newproject`.

## Switching from the command line

Close the project in the editor before switching its engine from the command line. These PowerShell examples use the editor executable.

```powershell
$project = 'C:\Games\Demo'
.\kaijuengine.com.exe "-newproject=$project" -projectname=Demo

# Make a private copy of the pinned runtime.
.\kaijuengine.com.exe "-engineproject=$project" -enginemode=embedded

# Work against an engine checkout. Relative paths start at the project root.
.\kaijuengine.com.exe "-engineproject=$project" -enginemode=custom "-enginepath=..\kaiju"

# Return to the SDK provided by this editor.
.\kaijuengine.com.exe "-engineproject=$project" -enginemode=managed
```

The same mode flags work with `-newproject`. Add `-engineversion=<digest>` to select a particular managed SDK. Use `-engineproject` to repair a missing custom checkout or pin even if the project cannot open. A custom checkout must have the `kaijuengine.com` module and support the game bootstrap's title and archive settings.

Switching away from embedded leaves the private copy on disk. Selecting embedded again reuses it, including local modifications. When no private copy exists, switching from managed copies the pinned runtime. Switching from custom creates a copy of the editor's runtime. Keep custom changes in the checkout.

## Opening, building and upgrading

When you create a blank project, the inspector starts with the built-in components. The editor skips the initial Go source scan and background build. Adding a component through the editor triggers discovery. The first Play or Build compiles the game and may take longer while Go populates its cache.

After cloning, open the project or run an editor build to generate the local `go.work` and `src/kaiju_config.gen.go`. The workspace connects the game's `src/go.mod` to the selected engine for Go tools and IDEs. The editor maintains the engine's `use` entry and preserves unrelated workspace modules and replacements. The generated Go file initializes the game title and archive key. Keep it and the local workspace out of version control. An exported project template omits these files, the engine selection, project settings and embedded runtime. The new project selects its own engine.

Projects without `engine.json` retain their legacy embedded layout. Review older `.gitignore` files before committing an embedded fork, as older templates ignored `kaiju/`. Legacy engines that require `kaiju/build/title.go` keep using that file. If you customized its declarations, maintain those values yourself.

Run `-upgradeproject=<path>` to refresh stock assets and update a managed project to this editor's runtime. Existing embedded and custom sources stay in place. The upgrade preserves game code, dependencies and IDE settings. A missing embedded folder can be restored from the editor. Keep a backup of any local engine changes.

[Headless Lua and MCP](automation_mcp.md) use the same engine selection. Read-only component inspection constructs a temporary workspace, including when the project-local `go.work` has yet to be generated. It requires a local Go toolchain and cached dependencies.
