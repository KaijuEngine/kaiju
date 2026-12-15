---
title: Design on the UI Studio canvas | Kaiju Engine
---

# Design on the canvas

Open [UI Studio](ui.md) and choose **Design**. Click **Draw** and drag a rectangle
across the canvas. Release to create a screen-level panel. Each gesture commits
one document edit. Press Escape during a drag to cancel it or Ctrl+Z afterwards
to undo it. The editor shows outlines and measurements while dragging, then
renders the resulting document in the native worker on release.

## Select and arrange

- Click an element to select its layer. Shift-click or Ctrl-click to toggle
  individual layers. Drag a rectangle from the background to select enclosed
  elements. The bright outline is the primary selection. Additional outlines
  mark other selections and occurrences.
- Double-click text to edit it, or double-click a component instance to enter
  its definition. A repeated item selects the shared authored node. Its item
  key identifies the rendered occurrence being measured. Edit sample data
  to change an individual item's value.
- Drag a free layer to move it. Drag the handles on its right and bottom
  edges to resize it. **Snap** aligns edges and centers with nearby siblings,
  the container and the viewport. Hold Alt to suspend snapping. For example,
  moving an element pinned to the right edge changes its right inset.
  Drag the shared edge between two growing flex panes with zero basis
  to redistribute their proportions without changing the combined weight.
- Drag a layer in normal flow across a sibling to reposition it. The amber
  insertion mark shows where it will go. The container keeps its layout.
  Use the hierarchy to move between parents. Use the inspector for exact
  sizing, including the choice between intrinsic and flexible sizing.
- Move the pointer over the canvas and use the arrow keys to nudge free
  layers by one logical pixel. Shift changes the step to ten. In flow, the
  arrow keys move one selected layer through sibling order.

The canvas picks the axis-aligned boxes from the rendered frame, respecting
ancestor overflow clips and estimating stacking from z-index and document order.
Use Layers to select a deeply obscured or rotated element. **Play** routes
events through native control hit testing.

## Paint

Select a layer and choose a tool above the canvas. The active style scope,
state and width condition in the inspector determine where the change is
written. Dragging within the selected layer keeps its children intact.

| Tool | Gesture |
| --- | --- |
| **Fill** | Choose the start and end colors in **Paint**, then drag in the desired gradient direction. |
| **Round** | Drag by the desired corner radius. |
| **Rim** | Drag by the desired border width. The stroke uses the element's current foreground color. |
| **Shadow** | Drag away from the surface to offset a hard shadow. |
| **Gap** | Drag by the desired gap on a flex or grid container. |
| **Paint → Sample** | Click the canvas to copy a rendered color into the selected layer's fill. Shift-click for text color. The sample excludes all editor overlays. |

To make a textured frame, Shift-drop a texture from Assets onto an element.
Alternatively set **Frame** in Paint to `url(texture-id)` using a project
texture ID. Select **Slices**. Drag the four amber guides on the source
texture. The readout gives the slice distances in source pixels, in CSS
order from top to right, bottom and left. **Escape** returns to the
screen. Choose **Width** under Frame and depth for the destination border
thickness. The `auto` value uses source slice widths. The `fill` keyword in
the slice value paints the center as well.

## Inspect at different sizes

Scroll to zoom around the pointer. Pan with the middle mouse button or
Space and drag. Click the percentage or press **1** for actual size. Press
**F** to fit. These actions leave the logical viewport unchanged.

Drag the vertical grip just to the right of the frame to change the logical
viewport width. Release to render that width. If a layout needs a narrower
variant, select **Max W** in the inspector, enter the breakpoint and make the
changes. Check widths immediately above and below the breakpoint. Return to
the base scope to edit the shared layout. The viewport still has to fit the
[native capture limits](../engine/automation_ui.md#capture-and-verification)
at the selected device pixel ratio.
