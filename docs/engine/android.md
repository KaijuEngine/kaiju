# Android input and app storage

Kaiju owns the NativeActivity command and input callbacks. Games can read
the window’s HID state during their normal update and subscribe to lifecycle
events without replacing the native callbacks.

## Touch and pen

Use `host.Window.Touch.Pointers` for gestures and track contacts by `Id`.
An index can change when another finger lifts. A tap that begins and ends
in a single poll still gets a press frame and a release frame. Release
coordinates remain available until the end of the update.

`host.Window.Stylus` exposes position, hover, pressure and distance.
`Eraser` identifies the eraser tool and `PrimaryButton` records the barrel
button at contact start. Both stay set through release. A pen stroke takes
priority over resting fingers. Ignore the remaining motion of those fingers
until they touch down again. Treat `Stylus.Cancelled` and `Touch.Cancelled()`
as interruptions. A cancellation must not commit a click or extend a drag.

To size controls in density-independent pixels, implement
`AutomaticWindowScaling() bool` on the game and return `true`.
Kaiju uses the current display density for UI layout and media queries.
Window coordinates and contact positions stay in physical pixels.
`KAIJU_UI_SCALE` takes precedence over automatic scaling.

For virtual-key feedback, call `host.Window.HapticFeedback()` on the window
thread, for example in a `host.RunAfterUI` callback. The result reports
whether Android accepted the request. The system controls vibration.

## Saving

`filesystem.GameDirectory()` returns the activity’s private files directory.
Bootstrap initializes this path before starting the logger. Use a subdirectory
for project data. To publish a completed file without replacing an existing
destination, create the temporary file in the same directory, close it,
call `filesystem.PublishNewFile(temp, destination)` and remove any remaining
temporary name. Check for a collision with `errors.Is(err, os.ErrExist)`.

Register a short checkpoint handler with
`id := host.Window.OnSaveState.Add(checkpoint)` and remove it with
`host.Window.OnSaveState.Remove(id)` when its owner is destroyed.
Android can reclaim the process as soon as the callback returns. Complete
essential writes synchronously and keep periodic backups for exits where
Android issues no save request.

Use `windowing.NewDocumentPicker` for opening, creating or sharing
user-selected documents outside private storage.
