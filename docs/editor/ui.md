---
title: UI Studio | Kaiju Engine Editor
---

# UI Studio

Open **UI Studio** to edit a native [`.kui` screen or component](../engine/ui/kui.md). You can also right-click a `.kui` asset in Content and choose **Open in UI Studio**.

## Try the starter on the canvas

1. Start with the arrival card. To choose a destination, enter an unused path such as `Content/UI/Arrival.kui` and choose **New** for the card or **Blank** for a plain screen. The toolbar title shows the current document. Typing in the path field only affects the next New or Blank.
2. Select **panel** in Layers. In **Paint**, pick two colors, choose **Fill** above the canvas and drag a gradient across the card. Press Ctrl+Z to undo the gesture. Double-click the caption to edit it.
3. Choose **Source**. Under **Sample data**, replace `{}` with `{"location":"Haven Square"}`. Choose **Apply and preview**. The title changes while the source retains its binding.
4. Click the **x** between width and height to rotate. The card changes layout below 761 logical pixels. **Size** cycles through presets. You can enter exact dimensions, DPR or time in seconds and press Enter. Resize either dock by its divider or toggle both with F4. Screen dimensions stay independent of the workspace.
5. Choose **Play**, press Tab and Enter, and look for the `viewRoute` action in the footer. Press F5 to pause. **Save** or Ctrl+S writes the current document. Sample data, playback state and the backdrop stay in the editor.

## Choose a workflow

| Task | Guide |
| --- | --- |
| Draw, select, snap, resize, reorder, sample a color or edit a nine-slice frame | [Canvas tools and gestures](ui_canvas.md) |
| Build a hierarchy, reuse components, bind a list or wire an action | [Layers, components and bindings](ui_layers.md) |
| Adjust layout, paint a surface, copy styles, manage themes or animate a layer | [Inspector, Style Brush and motion](ui_design.md) |
| Record a moment, check responsiveness, approve a reference or review agent changes | [Scenarios and review](ui_scenarios.md) |
| Inspect, edit and exercise a draft with Lua or MCP | [UI automation](../engine/automation_ui.md) |

Use Ctrl+D to duplicate and Delete to remove a selection. Enter edits a selected text leaf. **Source** exposes the full file and a searchable Native CSS catalog with tested values and known limits.

## Undo and redo

Outside text fields, use **Ctrl+Z** to undo and **Ctrl+Y** or **Ctrl+Shift+Z** to redo. On macOS use Command in place of Ctrl. The **Edit** menu and Studio toolbar use the same history. While typing in Source or Sample data, the shortcuts edit the focused text, even when the markup or JSON is incomplete.

Each screen or component keeps up to 64 document edits, including canvas gestures, applied source changes and accepted automation edits. Undo and redo restore the layer selection and refresh the preview. Saving and switching workspaces keep the history. Opening a document starts a new history. Making a new edit after undo clears redo. Pause Play to use document history.

## Play and inspect

Design renders a still when you commit a gesture. Play keeps the same private native document running between frames. A supported Vulkan GPU and a hidden native window are required. Click inside the viewport and use the mouse, keyboard or controller. The first gamepad maps D-pad directions to previous and next, the bottom action button to Enter and the right button to Escape.

**Pause** keeps focus, scroll and animation state for inspection. Play again to resume. Editing or explicitly rendering rebuilds the preview from source. Actions report the handler and rendered path. Choose **Scenarios** and **Pin** to keep the sample and recorded inputs in the project. Use a development game to [exercise project Go callbacks](../engine/automation_ui.md#verify-a-game-action).

To check a HUD over gameplay, import a screenshot as a project texture and Alt-click it in **Assets**. The image stretches behind the screen in Design and Play. An opaque body hides the backdrop. Choose **Clear preview backdrop** to remove it.

## Editing and recovery

When you open a screen, Studio fills **Source → Sample data (JSON)** for required properties. Fields with defaults stay out of the JSON so edits to their defaults take effect immediately on render. A required field uses its value from the first pinned scenario when available. Otherwise Studio uses example text, zero, true, the first enum option or a project texture. It infers object fields and a single list row from the screen's bindings. Opening a rendered component uses that instance's data.

Edit the JSON to try different values or supply data Studio couldn't infer. Choose **Apply and preview**. Studio keeps your edits through subsequent renders. Generated examples are local to the editor. Games still need to supply all required properties.

Render or Save checks both source and sample data. A failed preview shows the error on the canvas and in the footer, keeping the last successful image for that document. **Dismiss** hides the message. A successful render clears it automatically. Save before closing the editor.

Source files, linked components, CSS and referenced textures are checked for external changes. If a conflict occurs, copy any unsaved source you want to keep, reopen the latest asset and reapply your changes. Studio won't overwrite a file that changed on disk.

If a document requires data without defaults, supply the missing inputs in **Source** before rendering. The legacy HTML and CSS APIs remain available to games. Studio edits native `.kui` documents.
