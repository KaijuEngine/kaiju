# Kaiju Engine Editor
The engine runtime and editor have the same goal of being as fast and responsive
as possible. In the initial iteration of the editor I was simply adding things
in as I thought of them. This created a non-cohesive code-base and also UI/UX.
The goal of this new version of the editor is to be cohesive and having each
part thought out before writing any code.

*Note: "the developer" is used to describe the person interacting with the
editor who is actively developing a game/application.*

See [Choosing a project engine](../../docs/engine/project_engines.md) for managed SDKs, embedded engines, custom checkouts and upgrades.

## Go code design
Every attempt is made to make the code as performant as possible and generate
as little of memory garbage as possible. All new code must be thoroughly planned
and designed before being written. This can be via technical design doc,
flow charts, and/or any other type of specification document. All public
functions must have clean, readable, thorough, and expressive comments to
describe the intent. Please review the
[CONTRIBUTING](https://github.com/KaijuEngine/kaiju/blob/master/CONTRIBUTING.md)
document for coding rules.

## Window design
Having floating windows is at times useful, but they create a very clunky way
for the developer to interact with the editor. For this reason, no external
popup windows will be permitted. Virtual overlays like confirmations, progress
bars, and other "obstructive" elements will be presented within the main window.

## Workbench styles

Load [base.css](editor_embedded_content/editor_content/editor/ui/base.css)
after `kaiju:theme` in each editor document. Included fragments inherit the
parent stylesheet. Keep panel placement and label widths in the workspace.
Use `edPanelTitle`, `propertyHeading` and `propertyRow` for inspector sections.
Text, numeric, password, checkbox, slider and select controls pick up their
styles from their types. Use `edInput` for custom fields such as asset pickers,
`edSwatch` for colors and `edSearch` for a search input with an icon.

For a vector, put two to four inputs directly in one `edVector`. Adding
`axes` paints the axis labels without changing the child indices used by Go.
Leave it off for ranges and RGB values.

```html
<div class="propertyRow">
    <label>Position</label>
    <div class="edVector axes">
        <input type="number" title="X" onchange="setPosX" />
        <input type="number" title="Y" onchange="setPosY" />
        <input type="number" title="Z" onchange="setPosZ" />
    </div>
</div>
```

Keep component classes when changing state with `SetElementClasses`.
`CommonWorkspace` calls [editor_theme.StyleNativeControls](editor_theme/palette.go)
for detached select menus and slider parts. For controls cloned later, call
`StyleSelect` or `StyleSlider` when creating the clone. The `stage-workbench`
integration test captures an open enum alongside the vector and checkbox
fields and checks a single-axis edit on a pinned component.

## Workspaces
Developers will be presented with "workspaces" for the different tasks that
they are focused on. For example, an "Animation", or "Stage", or "Content" work
space that the developer can focus in on. Having custimizable UI is nice, and
potentially a task for the future, but it greatly distracts from focusing on
creating great engine/editor features and dramatically bloats the code.

### Project picker
Select **Continue** to reopen the last project, choose another recent project,
or use **Open folder** to browse for an existing project. On first launch,
the picker shows **Open folder** and **New project**.

On Windows, right-click the Kaiju taskbar icon and choose **New window** to
open another project picker. **Recent projects** lists up to five projects.
Choosing an open project brings its window forward. **Remove from this list**
hides a project from the taskbar until you reopen it and keeps it in the
picker. Windows privacy settings can hide recent projects.

Choose **New project** to enter a name and folder and optionally select a ZIP
template. The back arrow returns to the picker without clearing the form.
**Show first-time tips** controls the introductory prompts in the stage and
content workspaces.

To update release artwork, replace [project_terrain.png](editor_embedded_content/editor_content/editor/textures/project_terrain.png)
with a 384 × 200 PNG. Both picker states use the same slot. The red tint and
matching background live in [new_project_overlay.go.html](editor_embedded_content/editor_content/editor/ui/overlay/new_project_overlay.go.html).
Use white for the image tint to display full-color artwork. Run the
`new-project-overlay` integration test to preview both states.

### Stage workspace
The stage workspace presents developers with an asset browser, a hierarchy, and
a details panel. When selecting an entity in the hierarchy or within the stage
viewport, it will present that entity's information in the details panel.

#### Stage - Asset browser
The asset browser allows developers to search, filter, and drag-drop items from
within onto the stage, hierarchy, or details panel. The asset browser will be
positioned along the bottom of the window.

#### Stage - Hierarchy
The hierarchy shows all of the entities within a stage with their parent/child
relationship apparent. It also allows developers to select entities directly
within the hierarchy, rather than needing to navigate to it on the stage.
Entites can be parented, re-parented, selected, and deleted from within the
hierarchy. The hierarchy appears on the left of the window.

#### Stage - Details panel
The details panel shows information about the selected entity or the selected
asset. Entities will present information related to their transformation and any
components assigned to them. Assets will show information about their current
configuration, the "compression" of a texture, for example. The details panel
will be positioned along the right of the window.

### Content workspace

The [Content workspace guide](../../docs/editor/content/workspace.md) describes
folder settings, recovery, and Go exports. The editor works directly with
project-relative files under `Content/`. A directory's versioned
`.kaiju.json` records its identity, defaults, and the IDs and settings of its
immediate children. Tags accumulate down the tree. Files retain their IDs
when their locations change.

## Content

Use `Cache.Read` with an ID or `Cache.Resolve` with an ID or Content path.
`CachedContent.Path` is the original file. `ContentPath()` resolves the
runtime payload, which may be a converted file under `.kaiju/`. Use
`SaveDocument` and `WriteDocument` for editable documents. Never save
authoring changes into a converted product.

Discovery validates the folder tree before replacing the live index. It
rebuilds processed content from sources, including virtual child textures.
The local conversion index tracks importer version, platform, source hashes
and companion inputs. Set `conversionVersion` when changing product formats.
Keep the `.kaiju/` directory out of source control and templates.

Debug builds read a generated path index. Releases walk content references
from stage and code roots and package reachable data by ID with path aliases.
Project metadata, stock engine resources, and supporting shader and font
inputs remain under `database/`.

## Project
The "project" referrs to the game/application that the developer is using the
editor to create. The editor can not be used without first selecting a project.
This means that when the editor starts up, it should either be loading an
existing project, either from last time, the command line, or the developer
opening the project directly from their file browser. If the editor is otherwise
started without such a project, the developer will be prompted with the
"project" workspace. This workspace can not be exited until a project is
either selected or created.

## Overlays
Some UI views do not fit neatly within the system as a "workspace" and therefore
are labeled as "overlays". These overlays are used to select or present
contextual information about the action of the developer or of the editor. Every
overlay should block input to the rest of the editor while they are presented.

### File browser overlay
The file browser overlay allows the developer to select a file, a folder, or
multiplies of them. This overlay will take up the majority of the screen and
have a panel on the left for quick access to common locations and a center panel
with a path input bar and a list of files and folders within that path.

*Note: In the future we'll add a search input bar to the top next to the path
input box to make it easier for the developer to search the current folder for
files.*

### Confirm overlay
The confirm overlay is a simple overlay that presents 2 options, typically
"Okay" or "Cancel". The overlay has a title and a description as well. The
title, description, confirm, and cancel texts should all be settable upon
invoking the overlay.

### Input overlay
The input overlay allows the developer to input a string into an input box and
submit it to the invoker. The overlay has a title and a description as well. The
title, description, input placeholder text, and input default text texts should
all be settable upon invoking the overlay.

### Progress bar overlay
The progress bar overlay is used to present the developer with information on
the current progress of an action. This overlay contains a progress bar across
the center as well as a label at the bottom to show the status of what is being
worked through. Optionally this overlay can include a title and description that
can be set by the invoker to describe the action being processed.

## UI

### UI - Colors
| Label      | Color     |
|------------|-----------|
| Background | `#121212` |
| Panel      | `#282828` |
| Highlight  | `#575757` |
| Red        | `#B03535` |
| Red 2      | `#C7655D` |
| Red 3      | `#E4A79F` |
| Success    | `#22946E` |
| Warning    | `#A87A2A` |
| Danger     | `#9C2121` |
| Info       | `#21498A` |
| Text       | `#FFFFFF` |
| Green      | `#1D731C` |
