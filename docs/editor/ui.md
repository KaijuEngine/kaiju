---
title: UI Studio | Kaiju Engine Editor
---

# UI Studio

Open **UI Studio** to edit a native [`.kui` screen or component](../engine/ui/kui.md). You can also right-click a `.kui` asset in Content and choose **Open in UI Studio**.

## Try the starter

1. Enter an unused project path such as `Content/UI/Arrival.kui` in the toolbar and choose **New**. This starts a draft. **Save** creates the project asset.
2. In **Sample data**, replace `{}` with `{"location":"Haven Square"}`. Choose **Render**. The title changes while the source retains the binding.
3. Change the viewport width and height, device pixel ratio (DPR) or animation time in seconds. Render again. The canvas fits the finished image to the available space. Changing the workspace size leaves the logical viewport unchanged.
4. Try a styling change. Search **Native CSS** for `shadow` to see a processor-tested example and limits. Edit the rule in the source and render. Use **Undo** or **Redo** to move between accepted source revisions.
5. Choose **Save**. The path next to New selects the destination for a new draft. The heading above the source shows the current document. Sample data and the preview image are temporary.

A render runs the native engine in an isolated Vulkan worker. It requires a supported GPU and a hidden native window. The result is a still frame. No project game code runs. To check actual callbacks, load the UI from the game using [`kui.Load`](../engine/ui/kui.md).

## Editing and recovery

Source and sample data can be incomplete while typing. Render or Save checks both, displays errors in the footer, and retains the previous image when an edit fails. Use text undo for unsubmitted typing. The toolbar history covers up to 64 document transactions, including edits accepted from automation. Switching workspaces keeps the document in memory. Save before closing the editor.

Source files, linked components, CSS and referenced textures are checked for external changes. If a conflict occurs, copy any unsaved source you want to keep, reopen the latest asset and reapply your changes. Studio won't overwrite a file that changed on disk.

The [automation guide](../engine/automation_ui.md) shows how to preview privately, edit an unsaved screen and capture exact measurements. The legacy HTML and CSS APIs remain available to games. Studio uses native `.kui` documents.
