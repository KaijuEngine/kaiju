# Author UI layouts from Lua

Use `kaiju.ui` to author the same HTML and CSS assets that Kaiju's UI workspace and games read. Each execution gets one temporary working copy. Return `ui.source{}` to review it, call `ui.preview{}` to render it in the editor, or call `ui.save{}` to persist the source after the script succeeds. Each command takes a Lua table.

## Create and preview a HUD

Run the [HUD example](../examples/automation/hud.lua) from the repository root. The first command previews a draft in a running editor with the UI workspace enabled. Set the editor's API key in `KAIJU_MCP_TOKEN` first. The second command creates a source in a separate, closed project. Both expect a new path.

```powershell
.\kaijuengine.com.exe run .\docs\examples\automation\hud.lua --attach --out hud.png
.\kaijuengine.com.exe run .\docs\examples\automation\hud.lua --project C:\Games\Demo --allow-save
```

The live preview uses the workspace's selected aspect ratio. It replaces the current preview and stops watching its previous file. The `ui` capture target crops the painted preview area after the requested settling frames. Previewing requires the active editor to be in Stage, Scripting or UI unless changing workspaces has been authorized. The headless session can inspect, author and validate UI without starting a renderer.

## Edit an existing layout

```lua
local ui = kaiju.ui
ui.open{path="Content/UI/Status.html"}
assert(ui.inspect{id="value"}.parent == "status")
ui.set{id="value", text="Dock 03", style={color="#99e9dc"}}
ui.append{
    parent="status", tag="button", id="confirm", text="Confirm",
    attrs={onclick="confirmDock"},
    style={width="120px", height="36px", ["background-color"]="#245584"}
}
local report = ui.validate{}
if kaiju.supports("ui.preview") then
    ui.preview{}
    kaiju.render.capture{target="ui",settle=5}
elseif kaiju.supports("save") then
    ui.save{}
end
return report
```

Provide a single Go callback name in each event attribute and bind it in the game's function map. Preview leaves callbacks unbound. To save instead of previewing in the editor, use `ui.save{}` as the sole output request with saving enabled.

| Operation | Behavior |
| --- | --- |
| `ui.create{path=...,html=...}` | Start a new HTML source. Omitting `html` creates an empty body with ID `root`. Use `css` instead of `html` for a new stylesheet. |
| `ui.open{path=...}` or `ui.open{id=...}` | Load an indexed source by project path or content ID. Opening or creating a source replaces the working copy. |
| `ui.inspect{}` | Return source metadata and an ordered list of elements, including tag, attributes, direct child count and text for leaves. `index` and `parentIndex` are one-based, with zero for no parent. For a stylesheet the result includes a rule count. |
| `ui.inspect{id="score"}` | Return one element by ID. Add `path` to inspect a saved asset independently. |
| `ui.source{}` | Read the current source. A `path` argument reads a saved source. |
| `ui.append{parent=...,tag=...,id=...}` | Insert a child. Omit `parent` to append to the body. |
| `ui.set{id=...,text=...,attrs=...,style=...}` | Replace leaf text, change attributes and update inline CSS declarations. Pass `false` to remove an attribute or `true` for a boolean attribute. Use lowercase attribute and CSS property names. |
| `ui.remove{id=...}` | Remove an element and its descendants. |
| `ui.replace{html=...}` or `ui.replace{css=...}` | Replace the complete draft. Use this to edit templated opening tags and stylesheet rules. |
| `ui.validate{data=...}` | Check syntax, expand bindings against optional mock data and check the result for duplicate IDs and unsupported tags or resources. This does not measure rendered layout or verify Go callback registration. |
| `ui.preview{data=...}` | Request a live preview with optional mock data. |
| `ui.save{data=...}` | Queue the source for persistence. Supplying data validates the filled layout too. The response's `action.id` identifies the saved asset. |

A save requires the save permission. Run it separately from stage edits, other file writes or workspace actions. The operation rechecks the source revision and manifest before overwriting an existing asset. File writes remain on disk after stage undo. Use `ui.open` and inspect the new source before retrying a conflict.

## Bind data and styles

```lua
local ui = kaiju.ui
ui.create{path="Content/UI/Crew.html",html=[[
<html><head><style>
body { color: white; background-color: #202838; }
.row { height: 36px; padding: 6px; }
</style></head>
<body>{{range .Crew}}<div class="row">{{.Name}}</div>{{end}}</body>
</html>
]]}
local data = { Crew={{Name="Alex"},{Name="Sam"}} }
return ui.validate{data=data}
```

The automation template subset accepts data fields, simple comparisons, `if`, `with` and a single level of `range` over data collections. Mock data is limited to 64 KiB. Use explicit closing tags for non-void elements, unique IDs and static CSS. Source and expanded HTML are each limited to 256 KiB, 2,048 elements and 64 levels of nesting.

For a separate stylesheet, save a `.css` source in its own execution. Set the `href` of `<link rel="stylesheet">` to the CSS content ID returned by that save, or to `kaiju:theme`. Up to eight links are accepted. Use a project texture content ID for an image's `src`. Automated outputs reject external navigation, dynamic resource paths, CSS URL loads, scripts, includes, arbitrary template calls and named templates. Existing sources can still be read with `ui.source{path=...}` for inspection.
