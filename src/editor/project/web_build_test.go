package project

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"image"
	"image/draw"
	"image/png"
	"io"
	"io/fs"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/rendering/textures"
)

func TestWebFrameBacklog(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("optional Node.js not installed")
	}
	_, commands, ok := strings.Cut(string(webLoader), "// Kaiju WebGPU command stream v1")
	if !ok {
		t.Fatal("missing WebGPU command stream")
	}
	// Simulate three frames in flight, completion before reuse, then a
	// rejected fence. The JS fast path must preserve webGPU.End semantics.
	script := commands + `
const assert = require("node:assert/strict");
const fences = [];
const queue = {
    submit() {},
    onSubmittedWorkDone() {
        const f = {};
        f.promise = new Promise((resolve, reject) => { f.resolve = resolve; f.reject = reject; });
        fences.push(f);
        return f.promise;
    }
};
const ops = kaijuWebFrameV1({queue}, {getCurrentTexture() {}});
const submit = () => ops.submit({copyTextureToTexture() {}, finish() {}}, {}, 8, 8);
(async () => {
    assert.equal(submit(), undefined);
    assert.equal(submit(), undefined);
    const pending = submit();
    assert.equal(pending, fences[0].promise);
    fences[0].resolve();
    fences[1].resolve();
    fences[2].reject(new Error("queue lost"));
    await pending;
    assert.equal(submit(), undefined);
    await assert.rejects(submit(), /queue lost/);
})().catch(e => { console.error(e); process.exitCode = 1; });
`
	if out, err := exec.Command(node, "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("frame submission: %v\n%s", err, out)
	}
}

func TestWebChunkSetting(t *testing.T) {
	fs, err := pfs.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	if err := fs.Mkdir(pfs.DatabaseFolder, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ saved, want uint32 }{{0, 64}, {16, 16}, {64, 64}} {
		settings := Settings{WebChunkSizeMB: tc.saved}
		if err := settings.Save(&fs); err != nil {
			t.Fatal(err)
		}
		var loaded Settings
		if err := loaded.load(&fs); err != nil || loaded.EffectiveWebChunkSizeMB() != tc.want {
			t.Fatalf("saved %d MB, loaded %d MB: %v", tc.saved, loaded.EffectiveWebChunkSizeMB(), err)
		}
	}
}

func TestWebArchiveParts(t *testing.T) {
	const stride = 999_000
	src := make([]byte, 2*stride+1)
	rand.New(rand.NewSource(42)).Read(src)
	for _, tc := range []struct{ size, count int }{
		{stride - 1, 1}, {stride, 1}, {stride + 1, 2}, {2 * stride, 2}, {2*stride + 1, 3},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "game.dat"), src[:tc.size], 0644); err != nil {
			t.Fatal(err)
		}
		parts, err := splitWebArchive(dir, 1)
		if err != nil || len(parts) != tc.count {
			t.Fatalf("size %d: got %v, %v", tc.size, parts, err)
		}
		if (parts[0].Name == "game.dat.gz") != (tc.count == 1) {
			t.Fatal("unexpected archive name", parts)
		}
		var got bytes.Buffer
		for _, part := range parts {
			data, err := os.ReadFile(filepath.Join(dir, part.Name))
			if err != nil || len(data) > 1_000_000 {
				t.Fatalf("%s: %d bytes, %v", part.Name, len(data), err)
			}
			r, err := gzip.NewReader(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			n, err := io.Copy(&got, r)
			r.Close()
			if err != nil || n != part.Bytes {
				t.Fatalf("%s: decoded %d bytes, %v", part.Name, n, err)
			}
		}
		if !bytes.Equal(got.Bytes(), src[:tc.size]) {
			t.Fatal("reassembled archive differs from original")
		}
	}
}

func TestWebLosslessTexture(t *testing.T) {
	tool, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("optional FFmpeg not available")
	}
	if encoders, err := exec.Command(tool, "-hide_banner", "-encoders").Output(); err != nil || !bytes.Contains(encoders, []byte("libwebp ")) {
		t.Skip("FFmpeg has no libwebp encoder")
	}
	t.Run("font mask", func(t *testing.T) {
		mask := image.NewGray(image.Rect(0, 0, 256, 32))
		for i := range mask.Pix {
			mask.Pix[i] = byte(i)
		}
		var src bytes.Buffer
		z := zip.NewWriter(&src)
		metrics, err := z.Create("14.bin")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := metrics.Write([]byte("metrics")); err != nil {
			t.Fatal(err)
		}
		w, err := z.CreateHeader(&zip.FileHeader{Name: "14.png", Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if err := (&png.Encoder{CompressionLevel: png.NoCompression}).Encode(w, mask); err != nil {
			t.Fatal(err)
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		out := smallerWebStrikes(tool, src.Bytes())
		zipFile, err := zip.NewReader(bytes.NewReader(out), int64(len(out)))
		if err != nil {
			t.Fatal(err)
		}
		if data, err := fs.ReadFile(zipFile, "14.bin"); err != nil || string(data) != "metrics" {
			t.Fatal("changed font metrics", err)
		}
		data, err := fs.ReadFile(zipFile, "14.webp")
		if err != nil {
			t.Fatal(err)
		}
		img, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		got := image.NewGray(img.Bounds())
		draw.Draw(got, got.Bounds(), img, img.Bounds().Min, draw.Src)
		if !bytes.Equal(mask.Pix, got.Pix) {
			t.Fatal("changed glyph coverage")
		}
	})
	for _, alpha := range []byte{255, 128, 0} {
		img := image.NewNRGBA(image.Rect(0, 0, 128, 128))
		for i := 0; i < len(img.Pix); i += 4 {
			copy(img.Pix[i:], []byte{39, 78, 123, alpha})
		}
		var src bytes.Buffer
		if err := (&png.Encoder{CompressionLevel: png.NoCompression}).Encode(&src, img); err != nil {
			t.Fatal(err)
		}
		raw := src.Bytes()
		got := smallerWebTexture(tool, raw, false)
		// Some encoders discard RGB at zero alpha. Retain PNG in that case.
		if got == nil && alpha == 0 {
			continue
		}
		if len(got) == 0 || len(got) >= len(raw) {
			t.Fatalf("expected a smaller lossless texture at alpha %d", alpha)
		}
		data, err := textures.ReadBaked(got)
		if err != nil || !bytes.Equal(img.Pix, data.Mem) {
			t.Fatalf("material channels changed at alpha %d: %v", alpha, err)
		}
		want, err := textures.ReadImage(raw, ".png")
		if err != nil {
			t.Fatal(err)
		}
		gotImage, err := textures.ReadImage(got, textures.InferFileFormat("opaque-id", got))
		if err != nil || !bytes.Equal(want.Mem, gotImage.Mem) {
			t.Fatal("UI pixels changed", err)
		}
	}
}

func TestWebComputeCook(t *testing.T) {
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("glslc unavailable")
	}
	if _, err := exec.LookPath("tint"); err != nil && os.Getenv("KAIJU_TINT") == "" {
		t.Skip("Tint unavailable")
	}
	cmd := exec.Command("glslc", "-fshader-stage=compute", "-o", "-", "-")
	cmd.Stdin = strings.NewReader(`#version 450
layout(local_size_x=1) in;
layout(set=0,binding=0,std430) buffer Data { uint value[]; };
void main() { value[gl_GlobalInvocationID.x] += 42; }`)
	code, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	wgsl, err := translateWebCompute(code)
	if err != nil || !strings.Contains(wgsl, "@compute") || !(strings.Contains(wgsl, "@binding(0)") || strings.Contains(wgsl, "@binding(0u)")) || !strings.Contains(wgsl, "fn main(") {
		t.Fatalf("compute translation: %v\n%s", err, wgsl)
	}
}

func TestWebPublish(t *testing.T) {
	dir, stage := t.TempDir(), t.TempDir()
	write := func(root, name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(name string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	write(dir, "game.dat", "old")
	write(dir, "game.wasm", "original")
	write(dir, "hosting.conf", "keep")
	write(dir, "game.dat.gz", "legacy")
	write(dir, "game.dat.002.gz", "stale")
	write(dir, "game.dat.backup.gz", "keep")
	parts := []webPart{{"game.dat.000.gz", 8}, {"game.dat.001.gz", 3}}
	prepare := func() {
		t.Helper()
		if err := writeWebPage(stage, webPageData{Title: "a < b & c", WasmBytes: 123, Parts: parts}, []byte("runtime")); err != nil {
			t.Fatal(err)
		}
		write(stage, "game.wasm.gz", "module")
		write(stage, parts[0].Name, "first")
	}
	prepare()
	if err := publishWeb(stage, dir, parts, true); err == nil {
		t.Fatal("published a build with a missing part")
	}
	if read("game.dat") != "old" || read("game.wasm") != "original" || read("game.dat.002.gz") != "stale" || read("game.dat.gz") != "legacy" {
		t.Fatal("failed to restore old build")
	}
	if _, err := os.Stat(filepath.Join(dir, parts[0].Name)); !os.IsNotExist(err) {
		t.Fatal("partial archive left behind")
	}
	prepare()
	write(stage, parts[1].Name, "last")
	if err := publishWeb(stage, dir, parts, true); err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string]string{
		"hosting.conf": "keep", "game.dat.backup.gz": "keep",
		parts[0].Name: "first", parts[1].Name: "last",
		"game.wasm.gz": "module", "wasm_exec.js": "runtime",
	} {
		if read(file) != want {
			t.Errorf("unexpected contents of %s", file)
		}
	}
	html := read("index.html")
	for _, want := range []string{"a &lt; b &amp; c", `data-wasm-bytes="123"`, `[{"Name":"game.dat.000.gz","Bytes":8},{"Name":"game.dat.001.gz","Bytes":3}]`} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %s in export", want)
		}
	}
	if !strings.Contains(read("main.js"), "game.wasm.gz") {
		t.Fatal("missing WASM loader")
	}
	for _, n := range []string{"game.dat", "game.wasm", "game.dat.gz", "game.dat.002.gz"} {
		if _, err := os.Stat(filepath.Join(dir, n)); !os.IsNotExist(err) {
			t.Fatalf("stale output %s", n)
		}
	}
}
