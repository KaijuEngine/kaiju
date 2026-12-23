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
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/rendering/textures"
)

func TestWebCompression(t *testing.T) {
	path := filepath.Join(t.TempDir(), "game.dat")
	src := bytes.Repeat([]byte("compressed game data"), 1024)
	if err := os.WriteFile(path, src, 0644); err != nil {
		t.Fatal(err)
	}
	if err := compressWebFile(path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path + ".gz")
	if err != nil || len(data) >= len(src) {
		t.Fatal("invalid compressed output", err)
	}
	r, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if got, err := io.ReadAll(r); err != nil || !bytes.Equal(got, src) {
		t.Fatal("gzip round trip", err)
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
	write(stage, "game.dat.gz", "new")
	if err := publishWeb(stage, dir); err == nil || read("game.dat") != "old" || read("game.wasm") != "original" {
		t.Fatal("partial build published", err)
	}
	if err := writeWebPage(stage, "a < b & c", []byte("runtime")); err != nil {
		t.Fatal(err)
	}
	write(stage, "game.dat.gz", "new")
	write(stage, "game.wasm.gz", "module")
	if err := publishWeb(stage, dir); err != nil {
		t.Fatal(err)
	}
	if read("hosting.conf") != "keep" || read("game.dat.gz") != "new" || read("game.wasm.gz") != "module" || read("wasm_exec.js") != "runtime" || !strings.Contains(read("index.html"), "a &lt; b &amp; c") || !strings.Contains(read("main.js"), "game.wasm.gz") {
		t.Fatal("incomplete web export")
	}
	for _, n := range []string{"game.dat", "game.wasm"} {
		if _, err := os.Stat(filepath.Join(dir, n)); !os.IsNotExist(err) {
			t.Fatalf("stale output %s", n)
		}
	}
}
