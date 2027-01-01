---
title: Building new fonts | Kaiju Engine
---

# Building new fonts
Kaiju uses MSDF (multi-channel signed distance field) fonts for scalable text.
UI labels align each line to the pixel grid while keeping fractional letter
advances. At whole pixel sizes, labels can also use hinted glyph masks
called strikes. All bundled Open Sans weights and styles, JetBrains Mono
Regular and Press Start 2P include masks from 8 through 32 device pixels.
Kaiju uses MSDF for missing glyph masks, fractional sizes, and 3D text.

## Building MSDF fonts

To build new font's you'll need the `msdf-atlas-gen` tool, which can be [found here](https://github.com/Chlumsky/msdf-atlas-gen/releases).

Place this executable into the `tools/content_tools` folder of the Kaiju repository (you may need to create this folder), and rename to `msdf-atlas-gen-${OS}-${ARCH}[.exe]`.

For example:

- On Windows/amd64, the filename should be `msdf-atlas-gen-windows-amd64.exe`
- On macOS/arm64, the filename should be `msdf-atlas-gen-darwin-arm64`

Also in this folder, create a folder for the font face you'd like to convert. For example, if you'd like to convert the OpenSans font, create a folder called `OpenSans`. Inside this folder, place the TTF files for the font.

Lastly, you'll need to create a text file named `charset.txt` within your font folder. This text file should have all of the characters you need out of your font.

Use the editor's [UTF-8 character set](../../../src/editor/editor_embedded_content/editor_content/editor/fonts/charset.txt)
for Open Sans and JetBrains Mono. Keep the enclosing double quotes, escaped
characters and spaces. Run `go run ./tools/localize check` from `src` after
regenerating the atlases. It checks the actual metrics for the catalogs and
representative names, including Open Sans Regular's separate CSS metrics.

Once you've done this setup work, you can run the following command from within the `src` folder:

```bash
go run ./generators/msdf/main.go OpenSans
```

## Using MSDF fonts
You'll need to replace `OpenSans` with whatever your folder name is. Once this process completes, it will create a new folder within your font folder `out` which has all the `.bin` and `.png` files for your font. So this would be `OpenSans/out` in our example.

Copy these files over to the `content/fonts` folder or the `content/editor/fonts` folder to begin using them. At this point you can create a `const` wherever you need it that is `rendering.FontFace` (a `string` alias). This is what you will pass into the font/label code to bind your font face for use.

## Optional UI strikes

The MSDF generator produces the base atlas and metrics. A separate
`<face>.strikes.zip` can provide masks at selected device pixel sizes.
The base face can reuse `<face>.css.strikes.zip` when it has no archive of
its own. Both faces keep their own layout metrics.

Each size uses a grayscale PNG and binary placement records, for example
`14.png` and `14.bin`. The records in `src/rendering/font_strike.go` describe
four horizontal positions per glyph at quarter-pixel intervals. Only the
sizes used by the UI are uploaded to the GPU.

### Generating strikes

Use the TrueType file that produced the MSDF metrics. The generator checks
every character's advance against the `.bin` before writing the archive
beside it. Run from the repository root with Python and FreeType. These
dependencies are only needed to regenerate the masks.

```sh
python -m pip install freetype-py==2.5.1 Pillow==13.0.0
python src/generators/msdf/strikes.py OpenSans-Bold.ttf src/editor/editor_embedded_content/editor_content/fonts/OpenSans-Bold.bin
```

The generator uses FreeType light hinting at each whole size from 8 to
32 px. Add `--light` for Open Sans Light and Light Italic to boost thin
strokes below 19 px. The bundled masks use FreeType 2.13.2, Open Sans 1.10
(3.000 for ExtraBold Italic), JetBrains Mono 2.304 and Press Start 2P 3.000.
Regular Open Sans reuses the existing CSS archive, which has additional
sizes and its own character set. Leave that archive in place when rebuilding
the other weights.

The source files used for the editor's Latin atlases identify Open Sans
1.10 as Apache 2.0, Open Sans ExtraBold Italic 3.000 as SIL Open Font
License 1.1 and JetBrains Mono Regular 2.304 as SIL Open Font License 1.1.
The editor uses Open Sans Regular and JetBrains Mono Regular as alternate
faces. A missing hinted mask uses the atlas glyph and its original advance.
The loader supplies space metrics for missing nonbreaking spaces. Combining
Latin accents are composed for display without rewriting saved names.
