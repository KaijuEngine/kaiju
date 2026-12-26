# Surface Cache GI doorway

This source builds an editable Kaiju game for the first milestone. The floor,
receiver, ceiling, lintel, jambs and returns are ordinary Stage cubes. The
Floor and White assets retain their opaque Material Studio PBR graphs.
The Stage sun supplies direct light. Sky strength, reflections and automatic
exposure are disabled so the shaded white wall is black in the control.
Select Dolly to edit camera travel, period, patch size or rays. Select Floor
to edit its alternate tint, or Sun to operate its switch.

## Desktop

Use a raw-source editor built in this checkout. Run from the repository
root with a new output path. The authoring command refuses a nonempty
directory. The archive utility packages the generated game and its assets.

```powershell
$env:CGO_ENABLED='0'
$p="$PWD\.cache\scgi\NewDoorway"
python tools/scgi-doorway/author.py .\kaiju-scgi-control.exe $p
Push-Location src
go run -tags="editor,debug,rawsrc,filedrop" ..\tools\gi-production\android\archive.go $p scgi
Pop-Location
$env:SCGI_MODE='on'
$env:SCGI_VARIANT='red'
$env:SCGI_ACTION='capture'
$env:SCGI_OUTPUT="$PWD\.cache\scgi\new-red-on"
Push-Location $p
.\build\game.exe
Pop-Location
```

Repeat with a fresh output path using mode `off` and `on` for each of
`red`, `blue` and `dark`. Blue sets the floor instance's exposed tint.
Dark sets sun intensity to zero. Off skips GI input retention and uses
an empty view setting. The desktop build tag `scgi` enables the patch option.
Omitting the tag builds a control that rejects requests for `on`.

The camera follows a 120-frame sinusoidal cycle from its authored pose.
A diagnostic starts after 48 successful presents. Capture writes 120
numbered PNGs. Use `still` for just index 42, or `measure` for 120 present
intervals and GPU queries without pixel transfers. The default
`interactive` action plays continuously. A diagnostic writes `report.json`
after an extra 12 frames for timestamp retirement. Compare camera positions
and frame indices across arms. Only use timing data from `measure`.
Treat missing GPU timestamps as unavailable. Whole-frame intervals and
GPU passes are separate measurements. Pass durations may overlap.

## Android

The Android build selects patch support automatically. Use the approved
research package and installation checks in the [current handoff](../../docs/research/gi/CURRENT.md).
The game reads an optional `scgi.json` in
`/sdcard/Android/data/org.kaiju.afterlight.research/files`. Use a fresh
relative output subdirectory on each run. The report is also printed as
`SCGI_REPORT` chunks with byte offsets and a final `SCGI_DONE` line.

```json
{"Mode":"on","Variant":"red","Action":"capture","Output":"new-red-on"}
```

For a separate diagnostic, `"FullShadows":true` or desktop
`SCGI_FULL_SHADOWS=1` requests a temporary view override with shadow
caching disabled. It leaves the saved lighting untouched. Check the report's
Lighting fields and shadow pass timings to confirm the actual settings.

## Check one device

Run the following from the repository root with Pillow installed. Pass
the directories containing the reports and PNGs. Names are arbitrary.
Use an additional pair of timing runs to repeat the measurement warm.

```powershell
python tools/scgi-doorway/check.py off-red on-red off-blue on-blue off-dark on-dark off-red-time on-red-time
```

The check compares poses, frame indices, device, resolution and lighting,
samples the central wall and foreground floor in each frame, and checks
every pixel with the sun off. It checks the GI buffer and update counts
and requires consecutive GPU timestamps for timing reports. Inspect the
rest of the moving image separately for leaks, motion artifacts and
changes in surface coverage. The figures describe the doorway fixture.
The whole-frame and nested pass times overlap.
