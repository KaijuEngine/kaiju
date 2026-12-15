---
title: Designing interfaces in UI Studio
---

# Designing interfaces in UI Studio

Open the [UI Studio workspace](ui.md) and select a layer. The right dock edits
the selected authored element, including all its repeated occurrences. If you
select several layers the inspector reads the last selection and applies your
changes to all selected layers. Undo reverses each gesture or preset as a unit.

## Arrange a responsive layout

1. Select a container. Choose **Layout → Row**, set **Gap** to `16px` and
   press Enter. The inspector accepts native CSS values such as `2em`,
   `50%`, `var(--gutter)` and `calc(100% - 16px)`. A single numeric
   value can be scrubbed by dragging its label horizontally. Hold Shift to
   move faster. Press Escape to cancel.
2. Set the canvas width to 640. Next to **Max W** in the inspector enter
   `720` and press Enter. A highlighted button means the breakpoint is
   active for edits. Choose **Column** and set **Gap** to `8px`.
3. Compare canvas widths 720 and 721. The narrower arrangement is a real
   `@media (max-width: 720px)` rule. Click **Max W** again to return to
   unconditional editing. Changing the canvas size alone never creates a rule.

**Fill** sets width to 100%. **Hug** sets both dimensions to `fit-content`.
**Center** uses flex alignment. Position presets author absolute insets.
The **x** beside a field removes its override in the current scope. It can
reveal another declaration in the cascade.

## Paint and inspect

In **Paint** click the swatch next to Fill or Text to pick a color. Give a
gradient two colors and an angle, or drag its direction on the canvas. The
Image field also accepts full CSS gradients with additional color stops.
To frame a panel, use a project texture ID in `url(texture-id)`, then edit
the slice, width and repeat fields. **Slices** activates the canvas guides.
**Sample** picks a fill from the canvas. Hold Shift to sample a text color.

In **Styles**, use the property and value fields at the bottom to edit any
native CSS declaration. Enter the property name and choose **Why?** to check
the last rendered value, matched selector, source and resolved value where
available. The source view's Native CSS search lists engine-tested examples
and known limitations.

### Scope and states

Edits start in **Local**. The first local rule adds a document-specific CSS
class to the authored layer. This keeps independent components with matching
element keys separate. Existing inline values remain editable. Applying a
conditional override lifts the matching inline value into the base rule so
the override can win. An inline `!important` must be addressed in source.

Choose **Hover**, **Press** or **Focus** to edit a pseudo-class. **More**
cycles through disabled, checked and keyboard focus. **Base** returns to the
ordinary rule. In **Styles**, **Preview state** temporarily applies matching
simple local tag, class and ID declarations to the selection. **Restore**
returns to the normal render. Use Play to verify the actual cascade and input.

### Brush and reusable styles

Select a card and open **Styles**. Choose one or more brush groups and press
**Pick up**. Hover another layer on the canvas for a temporary preview. Click
to apply. **Apply** stamps the current selection. Escape or **Clear** releases
the brush. Copying a surface preserves text, event bindings and layout.

To reuse a brush as a linked style, enter a new class such as `.reward` in
Shared styles and choose **Brush to class**. Select another layer and use
**Try class** to preview it, then **Link** to append that class. Existing
inline declarations still have their normal priority.

Browse local styles with **Prev** and **Next**, or filter by selector,
property or value. The sample shows foreground and surface colors. **Edit**
switches the inspector to that shared selector. Its name appears where Local
was. Click the name to return to local editing. For linked external CSS or
ambiguous duplicate selectors, edit the source directly.

### Themes

Leave the theme name blank, enter a token such as `--accent` and choose
**Set token**. This adds a custom property to `:root`. Give it a different
value in a named theme such as `night`. **Next** browses themes and
**Activate** changes the screen's `data-ui-theme` attribute. Activate the
blank name to restore the default theme. Token swatches populate the
property editor with a variable reference. Use **Set** to apply it.

## Motion

Set the duration in milliseconds and enter a CSS easing function. Use an
opacity, transform or color transition with two different states. For
keyframes, give a timeline a name, set a percentage offset, a property and a
value, then choose **Set key**. Repeat at another offset and choose **Bind**.
**Delete key** removes one declaration at the specified offset. The named
timeline is shared by any layer that uses that animation name.

For an instant starting point, choose **Fade in**, **Rise in** or **Pop in**
with an unused timeline name. Each creates the keys and binds the animation.
Drag the time slider to seek in the current duration, or enter seconds in the
viewport bar. Click a marker to load its offset, property and value. When
several properties share a marker, use **Previous key** and **Next key** to
step through them. Edit the value and choose **Set key** to update it.
Seeking samples the animation. Use Play for event-driven motion.

## Authoring through automation

The inspector and [MCP/headless Lua](../engine/automation_ui.md) share the
revision-checked `ui.patch` operation. This example starts from an attached
screen with a layer keyed `panel`. It publishes a private preview.

```lua
local u = kaiju.ui
local d = u.current()
local edited = u.patch{revision=d.revision, edits={
    {op="rule", selector=":root", name="--accent", value="#8ce2cb"},
    {op="rule", key="panel", name="padding", value="24px"},
    {op="rule", key="panel", maxWidth=720, name="padding", value="12px"},
    {op="rule", key="panel", state="hover", name="color", value="var(--accent)"},
    {op="rule", timeline="arrival", selector="0%", name="opacity", value="0"},
    {op="rule", timeline="arrival", selector="100%", name="opacity", value="1"},
    {op="rule", key="panel", name="animation", value="arrival 240ms ease-out both"}
}}
u.preview{revision=edited.revision}
```

Use `rule` to create or edit a declaration. Use `erase` without a value to
remove one. Supply either an authored key or a single selector. An optional
`state` can be `hover`, `active`, `focus`, `focus-visible`, `disabled` or
`checked`. An optional `maxWidth` is an integer from 1 to 4096. For an
animation supply `timeline` with a selector of `from`, `to` or a percentage.
More complex conditions and nested rules remain available in source.
