# Editor Plugins

**Lua extensions** add parameterized tools that load while the editor is running. **Native Go plugins** can access editor internals and register custom workspaces. Installing a native plugin rebuilds and restarts the editor.

## Try a Lua extension

1. Open **Settings → Plugins → Global folder**. Copy the entire [stairs example](../examples/extensions/stairs/main.lua) directory, including [plugin.json](../examples/extensions/stairs/plugin.json), into that folder. Each extension lives in its own subdirectory.
2. With the Scripting workspace enabled, tap **Space** outside a text field and search for **Create Stairs**. Choose **Lua / Create Stairs**.
3. Adjust the fields, then choose **Preview** to review the proposed changes. Choose **Accept** or **Discard**. **Run** applies the edits immediately. A single undo reverts the stage edits.
4. Edit the Lua file and save it. The editor checks for changes once a second. If the new definition fails validation, the previous working version remains available and Settings shows the error.

Global tools are available in all projects. **Enabled** takes effect without a rebuild. Disabling a global tool creates a local `.disabled` marker and removes the tool from the palette and automation help. Re-enabling restores the tool. Remove its directory to uninstall. Keep local preference markers out of source control.

## Create and test a tool

Use the editor executable in a terminal. These examples use `kaiju` as the executable name. From a Windows source checkout, use `.\kaijuengine.com.exe` from the repository root.

```sh
kaiju extension new block-row --id org.example.row --name "Block Row"
kaiju extension validate block-row
kaiju extension test block-row
kaiju extension preview block-row --params '{"count":6}' --out row.png
kaiju extension install block-row --project MyGame
```

**New** creates a fresh directory containing a working tool, `plugin.json`, and `tests/smoke.lua`. Omit the ID and name to derive them from the folder. For example, `block-row` becomes `local.block-row` and **Block Row**. Choose a unique ID before publishing. Open the directory in a Lua language server workspace to pick up `kaiju.d.lua`. The scaffold also includes `kaiju-api.md` and `kaiju-api.json`. Run `kaiju extension api --format lua`, `--format md` or `--format json` to print a fresh copy from your current editor.

**Validate** checks the manifest and loads the definition in a restricted VM. It returns the qualified command, input schema and example invocation as JSON. It skips the tool's execute callback.

**Test** runs each `tests/*.lua` file in a separate headless session with only the extension under test installed. Call `kaiju.editor.run_tool` once per script and use Lua assertions to check the result. The command prints a JSON report and exits with an error if any test fails or no tests are found. See the [stairs tests](../examples/extensions/stairs/tests/generation.lua) for an example.

**Preview** invokes the tool with defaults or the supplied parameters and reports changes as JSON. Only `--out` requires a Vulkan device. Omit it for a text-only preview. Test and preview start with an empty stage by default. Pass `--project MyGame` and optionally `--stage Main` to work on a private copy with project assets. Neither command saves the stage. Check the generated API reference for calls that need a live editor.

### Save a recording

[Record Stage actions](scripting/recording.md) in Scripting, then choose **Save as Extension** and enter a unique tool name. Kaiju wraps the script in a tool, writes it to the global folder and refreshes the command palette. Use **Global folder** to edit its source, [add parameters](scripting/tools.md#create-a-tool-for-this-session) or run its smoke test. A recording that references project materials needs those assets in the target project.

### Share a project extension

In **Settings → Plugins**, select **Install for this project only**, enter a local directory or public GitHub URL, then choose **Install Lua**. The CLI `extension install` command also installs for one project and defaults to the current directory. Keep your development copy separate. Installation copies the manifest and Lua entry file, leaving tests and generated references in the source directory.

Commit `Extensions/lua_<id>/` and `extensions.lock` together. The lock records the version, SHA-256 digest and any GitHub origin and resolved commit. An explicit installation enables that revision locally. On another machine, review the checked-in files and select **Enabled** in Settings. Each user's approval stays outside the project. A pinned ID takes precedence over a global tool with the same ID, even when the project copy is disabled or fails verification.

Kaiju skips a tool whose files disagree with its lock. To pin reviewed local changes, run `kaiju extension install MyGame/Extensions/lua_org.example.row --project MyGame`. To install a different release, first move the old installed folder outside the project, then install the desired revision. The installer refuses to overwrite differing files. To remove a project tool, remove its directory and its ID from the lock.

### Install from GitHub

In **Settings → Plugins → Lua extensions**, paste a public repository URL and choose **Install Lua**. Optionally append `@tag`, `@branch` or `@commit`. The installer resolves the revision once, fetches the root manifest and its Lua file from the same commit, validates them and stores the repository and commit locally. It never builds the repository. Duplicate IDs are rejected. To change an installed revision, back up local edits and remove the old directory first.

### Write your own

Put these two files in a new folder or at the root of a GitHub repository. Both files have a 64 KiB limit. Choose a unique lowercase dotted ID. Each segment starts with a letter and may contain letters, digits, underscores and hyphens. The maximum length is 96 characters.

`plugin.json`

```json
{
  "type": "lua",
  "apiVersion": 1,
  "id": "org.example.row",
  "name": "Block Row",
  "version": "1.0.0",
  "entry": "main.lua"
}
```

`main.lua`

```lua
return kaiju.editor.tool{
    name = "Build Row",
    parameters = {count = {type = "int", min = 1, max = 50, default = 4}},
    execute = function(p)
        local stage = kaiju.stage.current()
        for i = 1, p.count do
            stage:create("cube", {position = vec3(i, 0, 0)})
        end
        return p.count
    end
}
```

Define exactly one tool. Keep editor operations inside `execute` or `onEvent`. Each invocation uses a fresh, bounded Lua VM and may query state, edit the stage reversibly and work with temporary drafts. Tools cannot save the stage, launch programs or dispatch editor commands. The editor generates fields for `int`, `float`, `bool`, `string` and `material` (asset ID). Use **Edit Lua** to edit the invocation. Change the definition in the extension folder.

The Scripting workspace and clients attached to the editor through MCP share these tools. Search help for `tools.org.example.row` and execute `return kaiju.editor.run_tool("org.example.row.Build Row", {count=6})`. The tool key combines the extension ID and the local tool name. Standalone automation loads approved project tools at startup and skips global installations. See [MCP discovery](../engine/automation_mcp.md#discover-extension-commands) and [temporary tools](../engine/automation.md#register-a-reusable-tool).

---

## Add an editor interface

Try [Level Markers](../examples/extensions/markers/main.lua) by copying its [manifest](../examples/extensions/markers/plugin.json) and Lua file into the same subfolder of the global plugins folder. Open the **Markers** tab to set the height. In Stage, choose **Viewport / Place Marker** in the command palette and click an object. A cross marks the hit point. Press **Esc** to finish. Use **Tools → Level Design → Place Marker** for the standard form with Preview and Run.

These commands check the example from a repository checkout without installing it.

```sh
kaiju extension validate docs/examples/extensions/markers
kaiju extension test docs/examples/extensions/markers
kaiju extension preview docs/examples/extensions/markers
```

Add an optional `ui` table to an installed API v1 tool. The HTML and CSS stay inside the approved Lua file, so the GitHub installer and project lock cover the whole interface. The following tool works without a selection.

```lua
local function create(p)
    return kaiju.stage.current():create("cube", {name=p.label}).id
end

return kaiju.editor.tool{
    name="Create Block",
    parameters={label={type="string",default="Block"}},
    execute=create,
    ui={
        menu="Geometry", workspace="Blocks",
        html=[[
            <input id="label" type="text" />
            <button onclick="create">Create</button>
        ]],
        css=[[button { width: 160px; }]]
    },
    onEvent=function(e)
        if e.kind=="panel" and e.action=="create" then
            create(e.values)
            return {message="Created block",preferences=e.values}
        end
    end
}
```

| Field in `ui` | Where it appears |
|---|---|
| `menu="Geometry"` | A group under **Tools** |
| `contextMenu=true` | Right-click a selected Hierarchy entry |
| `inspector=true` | **Selection tools** in Details, hidden while pinned |
| `workspace="Blocks"` with `html` and optional `css` | A workspace tab with ID `lua.<extension ID>`, configurable under Settings → Workspaces |
| `viewport=true` | A separate **Viewport / …** palette action in Stage |
| `events={"selectionChanged"}` | Passive editor notifications |

The first three open the existing Scripting form. The tool reads the current selection at execution time with `kaiju.viewport.selection()`. Keep the Scripting workspace enabled for these actions. Menu and workspace names start with an ASCII letter, may contain letters, digits, spaces, underscores and hyphens, and have a 56-character limit.

Workspace, viewport and notification features require `onEvent(e)`. The editor owns registrations and cancels callbacks on replacement or disable. A failed definition keeps the previous working global tool. Each callback has a five-second deadline. Return a table or nothing. A failed callback discards pending stage edits. The normal `execute` function remains available to the CLI and MCP. Discovery reports the UI features without sending panel markup. Only the live host dispatches events.

### Workspace controls

Use a balanced fragment of `div`, `p`, `span`, `button` and `input` elements. A button's `onclick` takes one identifier. Inputs require a unique `id` and support text or checkbox values. Use `value`, `placeholder` or `checked` for initial contents. IDs, class names and actions start with an ASCII letter and allow letters, digits, underscores and hyphens up to 56 characters. Scripts, Go templates, external resources and inline styles are unavailable.

Use simple tag, class or ID selectors with optional `:hover`. The editor scopes rules to the panel. Supported properties include colors, font size and weight, text alignment, width, height, gap, padding, margin, border radius and flex layout. Use hex colors, keywords or nonnegative integer sizes in px or percent. Limits are 16 KiB of HTML, 128 elements, 12 nesting levels, 8 KiB of CSS and 64 rules.

Button clicks send `kind="panel"`, `action` and `values` keyed by input ID. IDs matching tool parameters inherit their defaults and validation. Other fields return strings or booleans. Return `message` for the panel status line (up to 1 KiB).

### Preferences and notifications

Every event receives `e.preferences`. Return `preferences={...}` from a panel or viewport click to replace the user-local settings. Use an empty table to reset them. Matching input IDs restore saved values when the panel is built. Store at most 64 string, number or boolean entries totaling 16 KiB. Keys follow the menu name rules. Each project installation has separate preferences from global installations and other projects.

Subscribe to these read-only notifications with `ui.events`. Repeated events of the same kind can be coalesced while the handler is busy. A returned message goes to the editor log and the active extension panel when idle.

| `e.kind` | Payload |
|---|---|
| `selectionChanged` | `e.ids` contains the latest selected entity IDs |
| `contentSaved` | `e.id` identifies the updated asset |
| `actionExecuted` | `e.id` and `e.source` identify the successful action and origin |

### Viewport tools

Activation sends a read-only `draw` event. Each left-click sends a `viewport` event with local `x`, `y`, `view`, ray `origin` and `direction`, plus `shift` and `ctrl`. A hit also supplies the entity ID in `hit` and world point in `position`. Vector inputs are three-element arrays. Each click can make one undoable batch of stage edits. Press **Esc**, click **Stop**, or leave Stage to release the viewport.

Return up to 256 editor-only line segments in `overlay`. For example, `return {overlay={{from=vec3(),to=vec3(0,2,0),color={1,0.5,0}}}}` draws a vertical orange line. RGB values range from zero to one and default to white. World coordinates must be within ±1,000,000. Omit `overlay` to retain the drawing or return `overlay={}` to clear it. The editor retains the geometry between clicks without running Lua every frame.

---

## Nightly updates

With enabled native plugins, **Editor updates** uses the new nightly's embedded
sources and your Go toolchain to build a replacement before the editor closes.
Keep the plugin folders available. Go may need network access to retrieve
dependencies. A failed compilation leaves the current editor installed.

The updater pins Git plugins to the versions compiled into the running editor,
including plugins installed from a branch or `@latest`. It checks local files
against the last successful build. If a revision is unknown or local sources
changed, review the changes and recompile from **Settings → Plugins** before
retrying. Disabled plugins stay disabled. Lua extensions load separately.

Startup checks plugin registration. Plugins run their `Launch` methods when a
project opens. If one fails after the update, you can [restore the previous
editor](../getting_started/start_with_editor.md#update-a-nightly-or-restore-the-previous-editor)
from the project picker.

## Native Go plugin folder layout

Each local native plugin lives in its own folder under the **plugins** directory (resolved by `editor_plugin.PluginsFolder`). Include the following files.

* `plugin.json` – a JSON configuration describing the plugin.
* `plugin.go` – the Go entry point that implements the `editor_plugin.EditorPlugin` interface.
* `go.mod` – the module declaration.

Click on the gorilla icon in the top left, then select **Create plugin project** to generate these files and a local `go.work` that connects the plugin to the editor's Go module. The generated `.gitignore` excludes `go.work` and `go.work.sum` because the editor path is specific to your machine.

The remaining sections describe native Go plugins.

---

## `plugin.json` schema

```json
{
	"Name": "My Awesome Plugin",
	"PackageName": "my_awesome_plugin",
	"Description": "A short description of what the plugin does",
	"Version": 0.001,
	"Author": "Your Name",
	"Website": "https://github.com/your/repo"
}
```

| Field | Type | Description |
|-------|------|-------------|
| **Name** | string | Human readable name shown in the *Plugin Settings* UI. |
| **PackageName** | string | The Go package name used for the plugin source files. Must be a valid identifier and unique across plugins. |
| **Description** | string | Short description displayed in the UI. |
| **Version** | number (float) | Plugin version – shown in the UI, not used by the engine. |
| **Author** | string | Author name. |
| **Website** | string (optional) | URL opened when the *Website* link is clicked in the UI. |

---

## `plugin.go` – the entry point

For a folder named `My Awesome Plugin`, **Create plugin project** generates an entry point like this.

```go
package my_awesome_plugin

import (
	"kaijuengine.com/editor"
	"kaijuengine.com/editor/editor_plugin"
)

// Match the module line in go.mod.
const pluginKey = "example.com/kaiju-my_awesome_plugin"

type Plugin struct {}

func init() { editor.RegisterPlugin(pluginKey, &Plugin{}) }

func (p *Plugin) Launch(ed editor_plugin.EditorInterface) error {
		// TODO: implement plugin behaviour
		return nil
}
```

### Required parts

1. **Package name** – keep the Go package name and `PackageName` in `plugin.json` in sync.
2. **`pluginKey`** – use the exact module path declared in `go.mod` so startup validation recognizes it.
3. **`init` function** – registers the plugin with the editor via `editor.RegisterPlugin`.
4. **`Launch` method** – receives an `EditorInterface` that gives access to the host, settings, events, project, history, etc. Implement your plugin logic here.

### `EditorInterface` methods

| Method | Returns | Description |
|--------|---------|-------------|
| `Host()` | `*engine.Host` | Low‑level host used for rendering, input, etc. |
| `BlurInterface()` / `FocusInterface()` | – | Called when the editor loses or gains focus. |
| `Settings()` | `*editor_settings.Settings` | Access to the editor's global settings. |
| `Events()` | `*editor_events.EditorEvents` | Subscribe to editor events (e.g., file opened, stage changed). |
| `History()` | `*memento.History` | Undo/redo history. |
| `Project()` | `*project.Project` | The currently loaded project. |
| `ProjectFileSystem()` | `*project_file_system.FileSystem` | File system abstraction for the project. |
| `StageView()` | `*editor_stage_view.StageView` | UI view of the current stage. |

---

## Creating a new plugin project

1. Install Go 1.27 or later and make sure the editor can find `go` on your `PATH`.
2. Click the Kaiju logo and choose **Create plugin project**. Create and select an empty subfolder directly inside the global plugins folder that opens.
3. Open the plugin folder in your IDE. Run `go build ./...` there to check the starter package. A successful build of a library package produces no standalone executable.
4. Implement `Launch` in `plugin.go` and update the description and author in `plugin.json`. The generated module path works locally. Before publishing, change both the `module` line in `go.mod` and `pluginKey` to your repository's module path, including any major version suffix such as `/v2`.
5. In **Settings → Plugins**, enable the new plugin and click **Recompile editor**. Open a project after the editor restarts to run `Launch`.

If you choose a folder elsewhere, move the plugin directory into the **Global folder** for automatic discovery. Each plugin needs a unique module path.

You can also invoke the function programmatically:

```go
import "kaijuengine.com/editor/editor_plugin"

err := editor_plugin.CreatePluginProject("C:/path/to/your/plugin")
```

---

## Enabling / disabling plugins

Plugins are listed in the **Plugin Settings** pane of the editor (accessed via the *Plugin Settings* button in the workspace UI). Each entry shows the name, description, author, version and a checkbox to enable the plugin.

Click **Recompile editor** after toggling a checkbox, editing plugin files or fixing a build failure. You can rebuild with the same plugins enabled. A successful build replaces and restarts the editor.

While iterating on an enabled Go plugin, you can also [rebuild through MCP](../engine/automation_mcp.md#rebuild-go-plugins-and-restart-the-editor). The action reopens the same project and workspace. It blocks if the editor detects unsaved changes, including in inactive tabs. Implement `editor_workspace.UnsavedWorkspace` for documents your plugin owns so Kaiju can report them. Private changes that your plugin does not expose are invisible to the editor.

---

## Loading plugins at runtime

Each compiled plugin registers itself in `init`. When a project opens, the editor calls its `Launch` method with the `EditorInterface`.

At startup, the editor offers to rebuild if an enabled plugin is missing or a local Go source, module file or `//go:embed` asset is newer than the editor binary. **Continue** keeps the current binary. If the startup build fails, the project picker reopens with an error. Check the log for compiler diagnostics, fix the plugin and retry from Settings.

---

## Example: a minimal "Hello World" plugin

```go
package hello

import (
		"fmt"
		"kaijuengine.com/editor"
		"kaijuengine.com/editor/editor_plugin"
)

const pluginKey = "github.com/yourname/kaiju-hello"

type Plugin struct{}

func init() { editor.RegisterPlugin(pluginKey, &Plugin{}) }

func (p *Plugin) Launch(ed editor_plugin.EditorInterface) error {
		// Print a message to the console when the plugin is loaded.
		fmt.Println("Hello from Kaiju editor plugin!")
		// You could also add UI elements, register shortcuts, etc.
		return nil
}
```

Corresponding `plugin.json`:

```json
{
	"Name": "Hello Plugin",
	"PackageName": "hello",
	"Description": "Prints a greeting when the editor starts.",
	"Version": 0.001,
	"Author": "Your Name",
	"Website": ""
}
```

Use the following `go.mod` alongside those two files. Enable the plugin in Settings and recompile the editor.

```go
module github.com/yourname/kaiju-hello

go 1.27.0
```

---

## Resolving editor imports

An editor built with `rawsrc` links the workspace to its checkout's `src` directory. A packaged editor extracts its matching sources into the local SDK cache. The game SDK omits the editor packages.

For an older plugin or a fresh clone, run these commands from the plugin folder with the path to a full Kaiju checkout.

```sh
go work init . /path/to/kaiju/src
go build ./...
```

If you have a packaged editor without a checkout, create a temporary plugin using **Create plugin project** and copy its `go.work` into the older plugin folder. The `.` entry resolves relative to that file.

If a workspace already exists, use `go work use` to add both modules or update the old editor path in `go.work`. Check `go env GOWORK` to see which file Go is using. Workspace mode must be enabled. The editor resolves the plugin from its own module during **Recompile editor**.

## Working with a locally built editor (or debugging)

For a manual build from the engine checkout, include both modules in the build's Go workspace and add a blank import in a local editor-only Go file under `src`. Use the path from the plugin's `go.mod`.

```go
//go:build editor

package main

import _ "github.com/yourname/kaiju-hello"
```

Remove the manual import when you return to managing plugins through Settings.

---

## Frequently asked questions

* **Do I need to rebuild the editor for every change?**
	Yes. Plugins are compiled into the editor binary. After editing source code you must click **Recompile Editor**.
* **Can a plugin be disabled without recompiling?**
	No. The `Enabled` flag is read at compile time. Disabling a plugin requires a recompilation.
* **Where are the compiled plugins stored?**
	They become part of the `kaiju.exe` binary generated by the `go build` task.

---

## Files to review for more details

| File | Description |
|------|-------------|
| `menu_bar.go.html` | Creating plugin project |
| `editor_plugin_manager.go` | Functions for creating plugin folders, config files, and entry point generation |
| `editor_plugin.go` | Definition of the EditorPlugin interface and EditorInterface methods |
| `settings_workspace.go.html` | HTML UI layout for the Plugin Settings workspace pane |
| `settings_workspace.go` | Go implementation handling plugin UI, toggling, and recompilation logic |
