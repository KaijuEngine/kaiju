# Scenarios and review

Use **Scenarios** in the [UI Studio](ui.md) footer to pin a view of a screen. Each replay runs the current source against the saved sample, logical viewport, pixel density, initial animation clock, backdrop and input history. Use **Review** beside it for shared proposals and protections.

## Record a reproducible moment

1. Open the starter card. Set the viewport and sample data, then choose **Render**.
2. Press **F5**, Tab to **View route**, press Enter and pause with **F5**. Look for the simulated action in the footer. A static view can be pinned without entering Play.
3. Open **Scenarios**, give the moment a new name and choose **Pin**. The dock shows the number of recorded frames. Select the button on the canvas, then choose **Focused** and **Action**. This keeps both the final focus and the last dispatch from that occurrence.
4. Choose **Replay**. The canvas shows the final frame and the results list the measured outcome. Make a design change, then replay the same scenario. **Run all** checks every scenario sequentially and leaves your current sample and viewport intact. **Render** cancels a run.

Recordings contain the input sent to the hidden native preview, including key events and pauses. Use synthetic data and avoid typing secrets. Controller navigation replays through its mapped actions. A pin rejects recordings longer than 1,800 frames and unsupported Ctrl or Meta events. Choose **Render** to start a new recording. Replay restores the saved sample and viewport, replacing the working preview settings. **Play** starts a fresh interactive session from the displayed time after a replay. If you only paused a running session, **Play** resumes it.

## Keep requirements

Select a saved scenario. Select a rendered occurrence on the canvas and check the path above the requirement controls. Each button adds a check to the chosen scenario. Replay it to update results.

| Control | What it checks |
| --- | --- |
| Visible | An active, nontransparent box intersects the viewport. |
| Focused | The occurrence has focus on the final frame. |
| Separate | Two selected layers have nonoverlapping active boxes. |
| Reachable | Tab navigation reaches the occurrence. |
| Hit target | The center is in the viewport and passes the element's native hit test. |
| Action | The last simulated action from Play or Replay fires from the recorded path. |
| Safe inset | The box stays at least the entered CSS pixel distance from the safe edges. |
| Access | The screen passes the accessibility checks that otherwise appear as warnings. |
| Frame budget | Mean native frame time stays within the entered milliseconds. |

**Locate** selects the first visible failing or warning path. A missing node may require a change to sample data or markup. **Unverified** means the check could not finish, for example because a worker failed or a dependency changed. The accessibility audit looks for text overflow, missing control labels, small targets, viewport visibility and keyboard reachability. Timings and allocations depend on the hardware, build and system load. The preview simulates dispatch. Verify game effects separately in a development build.

For a responsive check, enter up to 32 comma-separated logical widths under **Check widths** and choose **Sweep**. Try `760,761` to test both sides of the starter card breakpoint. The sweep keeps the selected scenario's height, scale, sample and input. Recorded pointer coordinates stay fixed, so prefer keyboard navigation for controls that move at different widths. The sweep skips image comparison. The results identify each width and its first failure.

## Compare images

Save the screen, replay one scenario, inspect the actual frame and choose **Approve**. Confirm to set or replace the reference PNG. Later replays report changed pixels and normalized RGBA root-mean-square error. **Diff** highlights changes over a dimmed image. **Actual** restores the capture. Approval always references the actual frame. It never changes a requirement. Newly pinned scenarios require an exact match once approved.

Pins made before a screen's first save stay in memory until you save it. On an indexed screen, scenario and protection changes save immediately, independently of source undo. Share the project's `database/ui-scenarios` directory through version control, including the referenced PNGs. A screen can have 64 scenarios. Choose **Reload** after another session saves changes. Delete a scenario or remove an individual requirement only after checking the confirmation prompt.

## Review agent work

On a saved screen, open **Review** and select a layer. **Protect** guards that layer's authored subtree. Enter a CSS property to narrow the protection, or specify a selector such as `.panel` to protect a rule. For a theme token use `:root` and the token name, such as `--accent`. Use a scenario to check how the final result looks when other rules or inherited values change. **Release** requires confirmation.

An attached agent can share a private variation from the current screen through [UI automation](../engine/automation_ui.md). Review the numbered changes. Leave the selection field empty for the complete proposal, or enter comma-separated change numbers such as `1,3` for independent text, attribute or style edits. Interdependent or structural changes may require the entire proposal. **Preview** auditions the selected changes. **Render** restores your draft. **Accept** applies one undoable edit. **Dismiss** removes the proposal from this editor's review list. Save the screen separately to publish source changes.

The list holds up to eight proposals for the open document in memory. Changing the document clears the list. If source, sample data, dependencies, protections or scenarios changed after a proposal was prepared, ask the agent to refresh from the current screen.
