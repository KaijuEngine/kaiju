# SPIR-V grammar generation

`generated.go` is checked in. Only regeneration needs the Khronos source file. The generator reads [SPIRV-Headers' unified grammar](https://github.com/KhronosGroup/SPIRV-Headers/blob/vulkan-sdk-1.4.335.0/include/spirv/unified1/spirv.core.grammar.json) from Vulkan SDK 1.4.335.0 (SPIR-V 1.6 revision 4). The SHA-256 digest of the JSON with CRLF normalized to LF is pinned in `main.go`.

From `src/rendering/spirv` with the Windows SDK and `VULKAN_SDK` set, run

```powershell
go generate .
```

For another SDK layout or a local SPIRV-Headers checkout, use the explicit path

```sh
go run ./internal/gen -grammar /path/to/include/spirv/unified1/spirv.core.grammar.json
```

To update, review upstream grammar changes and the license, update the SDK reference and checksum, then regenerate and review the diff. Check the supported opcode selection and the variable-width operand rules against the new grammar. Run `go test ./...` and confirm another generation leaves the output unchanged. The generator never downloads or silently accepts a new grammar.

## Khronos grammar license

Copyright 2014-2024 The Khronos Group Inc.

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
