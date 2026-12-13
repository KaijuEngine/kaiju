# Editor Plugins

**Lua extensions** add parameterized tools that load while the editor is running. **Native Go plugins** can access editor internals and register custom workspaces. Installing a native plugin rebuilds and restarts the editor.

## Try a Lua extension

1. Open **Settings → Plugins → Open folder**. Copy the entire [stairs example](../examples/extensions/stairs/main.lua) directory, including [plugin.json](../examples/extensions/stairs/plugin.json), into that folder. Each extension lives in its own subdirectory.
2. With the Scripting workspace enabled, tap **Space** outside a text field and search for **Create Stairs**. Choose **Lua / Create Stairs**.
3. Adjust the fields, then choose **Preview** to review the proposed changes. Choose **Accept** or **Discard**. **Run** applies the edits immediately. A single undo reverts the stage edits.
4. Edit the Lua file and save it. The editor checks for changes once a second. If the new definition fails validation, the previous working version remains available and Settings shows the error.

Tools are installed for all projects. **Enabled** takes effect without a rebuild. Disabling creates a local `.disabled` marker and removes the tool from the palette and automation help. Re-enabling restores the tool. Remove its directory to uninstall. Keep local preference markers out of source control.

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

Define exactly one tool. Keep all editor operations inside `execute`. Each invocation uses a fresh, bounded Lua VM and may query state, edit the stage reversibly and work with temporary drafts. Tools cannot save, launch programs or dispatch editor commands. The editor generates fields for `int`, `float`, `bool`, `string` and `material` (asset ID). Use **Edit Lua** to edit the invocation. Change the definition in the extension folder.

The Scripting workspace and clients attached to the editor through MCP share these tools. Search help for `tools.org.example.row` and execute `return kaiju.editor.run_tool("org.example.row.Build Row", {count=6})`. The tool key combines the extension ID and the local tool name. Standalone sessions do not load editor installations. See [automation](../engine/automation.md#register-a-reusable-tool) for temporary tools.

---

## Native Go plugin folder layout

Each local native plugin lives in its own folder under the **plugins** directory (resolved by `editor_plugin.PluginsFolder`). Include the following files.

* `plugin.json` – a JSON configuration describing the plugin.
* `plugin.go` – the Go entry point that implements the `editor_plugin.EditorPlugin` interface.
* `go.mod` – the module declaration. Add this file after running **Create Plugin Project**.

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

When a new plugin project is created via **Create Plugin Project** (see below) a stub file is generated from the constant `editorPluginGo` in `editor_plugin_manager.go`. The stub looks like this:

```go
package rename_me

import (
	"kaijuengine.com/editor"
	"kaijuengine.com/editor/editor_plugin"
)

// Match the module line in go.mod.
const pluginKey = "github.com/example/my-plugin"

type Plugin struct {}

func init() { editor.RegisterPlugin(pluginKey, &Plugin{}) }

func (p *Plugin) Launch(ed editor_plugin.EditorInterface) error {
		// TODO: implement plugin behaviour
		return nil
}
```

### Required parts

1. **Package name** – replace `rename_me` with the `PackageName` from `plugin.json`.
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

The editor UI provides a **Create plugin project** command (found under the *Kaiju engine logo* popup). Internally it calls `editor_plugin.CreatePluginProject(path)` which:

1. Creates an empty folder.
2. Writes a default `plugin.json`.
3. Writes the stub `plugin.go`.

You can also invoke the function programmatically:

```go
import "kaijuengine.com/editor/editor_plugin"

err := editor_plugin.CreatePluginProject("C:/path/to/your/plugin")
```

---

## Enabling / disabling plugins

Plugins are listed in the **Plugin Settings** pane of the editor (accessed via the *Plugin Settings* button in the workspace UI). Each entry shows the name, description, author, version and a checkbox to enable the plugin.

After toggling a checkbox you must click **Recompile Editor**. The editor will rebuild itself with the selected plugins compiled in. The UI prevents recompilation if no plugin state has changed.

---

## Loading plugins at runtime

When the editor starts it loads all plugins whose `Enabled` flag is `true` in their `plugin.json`. The registration performed in the plugin’s `init` function adds the plugin to the global registry. The editor then calls the plugin’s `Launch` method, passing the `EditorInterface`.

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

Place both files in a folder under the editor’s `plugins` directory, enable it in the UI, and recompile the editor.

---

## Working with a locally built editor (or debugging)
The standard plugin directory is meant for a pre-built and distributed editor, which requires you to enable the plugin in-editor and click the compile button. If you are building/debugging the editor locally, the `src/editor/editor_plugin` folder is where you can place your plugins to be compiled into the editor.

Since plugins are actual Go code, that means that the editor needs to be compiled with the plugin code embedded into it. Thus, if you build locally (like a debug build), it will not have the plugin code built in from the external folder.

Once you place your plugin into `src/editor/editor_plugin`, you'll want to add an import somewhere (like main) to call the `init()` of your plugin.

```go
import (
	_ "kaijuengine.com/editor/editor_plugin/developer_plugins/my_plugin"
)
```

**WARNING**: *The `/editor/editor_plugin/developer_plugins/` folder has a `.gitignore` that will exclude everything. Modify this as needed.*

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
