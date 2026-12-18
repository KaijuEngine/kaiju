---
title: Building new fonts | Kaiju Engine
---

# Building new fonts
Kaiju uses MSDF (multi-channel signed distance field) fonts for scalable text.
UI labels align each line to the pixel grid while keeping fractional letter
advances. At whole pixel sizes, labels can also use hinted glyph masks
called strikes. The bundled regular Open Sans face includes these masks.
Kaiju uses MSDF for missing glyph masks, fractional sizes, and 3D text.

## Building MSDF fonts

To build new font's you'll need the `msdf-atlas-gen` tool, which can be [found here](https://github.com/Chlumsky/msdf-atlas-gen/releases).

Place this executable into the `tools/content_tools` folder of the Kaiju repository (you may need to create this folder), and rename to `msdf-atlas-gen-${OS}-${ARCH}[.exe]`.

For example:

- On Windows/amd64, the filename should be `msdf-atlas-gen-windows-amd64.exe`
- On macOS/arm64, the filename should be `msdf-atlas-gen-darwin-arm64`

Also in this folder, create a folder for the font face you'd like to convert. For example, if you'd like to convert the OpenSans font, create a folder called `OpenSans`. Inside this folder, place the TTF files for the font.

Lastly, you'll need to create a text file named `charset.txt` within your font folder. This text file should have all of the characters you need out of your font.

Check out the sample `charset.txt` file in the `content/editor/fonts/charset.txt` file for an example. Make note of double quotes on the ends, the escaped characters, and the UTF-8 file format.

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
