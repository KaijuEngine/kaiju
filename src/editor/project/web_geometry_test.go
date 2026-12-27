// Copyright (c) 2015-present Brent Farris. MIT License.

package project

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/engine/assets/content_archive"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	vg "kaijuengine.com/rendering/virtual_geometry"
	"kaijuengine.com/rendering/virtual_geometry/fixture"
)

func TestWebGeometryRoundTrip(t *testing.T) {
	dir := t.TempDir()
	var sources webGeometrySources
	source := sources.add("arch")
	var meshSet kaiju_mesh.KaijuMeshSet
	var files []content_archive.SourceContent
	for section, key := range []string{"left", "right"} {
		verts, indices := fixture.Arch(96, section)
		h, err := vg.Build(verts, indices, nil)
		if err != nil {
			t.Fatal(err)
		}
		meshSet.Meshes = append(meshSet.Meshes, kaiju_mesh.KaijuMesh{Name: key, Key: key, Verts: verts, Indexes: indices, VirtualizedGeometry: h})
		h.ArchiveEntriesWithRemap("arch#mesh="+key, uint32(section), verts, func(name string, data []byte, remap []uint32) {
			if len(remap) > 0 {
				// Simulate a cooked attribute that differs from its source.
				data[0] ^= 1
				source.pages[section] = append(source.pages[section], webPageSource{name, slices.Clone(remap)})
			}
			files = append(files, content_archive.SourceContent{Key: name, RawData: data})
		})
	}
	glb, err := meshSet.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, content_archive.SourceContent{Key: "arch", RawData: glb})
	// Exercise references across gzip part boundaries and unaligned offsets.
	pad := "!padding"
	indexBytes := 18 + len(pad) + 17
	for _, f := range files {
		indexBytes += len(f.Key) + 17
	}
	if indexBytes%4 == 0 {
		pad += "x"
	}
	files = append(files, content_archive.SourceContent{Key: pad, RawData: make([]byte, 990000)})
	path := filepath.Join(dir, "game.dat")
	if err := content_archive.CreateArchiveFromFiles(nil, path, files, nil); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	parts, recipe, err := sources.split(dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) < 2 || recipe == nil || len(recipe.Sections) != 2 || len(recipe.Indices) != 2 {
		t.Fatalf("expected two packed sections across multiple parts, got %d parts and %+v", len(parts), recipe)
	}
	for _, s := range recipe.Sections {
		if s.Streams[2] == 0 || s.Pages[0][0]%4 == 0 {
			t.Fatal("missing tangent stream or unexpectedly aligned test page")
		}
	}
	if err := writeWebPage(dir, webPageData{Title: "Test", Parts: parts, Geometry: recipe}, nil); err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(inflateGeometryTest(t, dir, parts), original) {
		t.Fatal("archive did not use geometry packing")
	}
	t.Run("shipped launcher", func(t *testing.T) {
		runGeometryDecoder(t, dir, original)
	})
}

// Run the actual embedded JS on the HTML manifest and independent gzip files.
// Node is optional for this integration test and never needed for an export.
func runGeometryDecoder(t *testing.T, dir string, original []byte) {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("optional Node.js not installed")
	}
	script := `
const fs = require("fs"), zlib = require("zlib"), vm = require("vm");
const html = fs.readFileSync("index.html", "utf8");
function manifest(id) {
    return JSON.parse(html.split('id="' + id + '">')[1].split("</script>")[0]);
}
const context = {document:{getElementById:()=>({querySelector(){}})},AbortController: class {}};
vm.runInNewContext(fs.readFileSync("main.js","utf8").replace("startGame().catch(showError);",""),context);
const bytes = Buffer.concat(manifest("parts").map(p=>zlib.gunzipSync(fs.readFileSync(p.Name))));
context.unpackGeometry(bytes,manifest("geometry"));
process.stdout.write(bytes);
`
	cmd := exec.Command(node, "-e", script)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	got, err := cmd.Output()
	if err != nil {
		t.Fatalf("decoder: %v\n%s", err, stderr.String())
	}
	if !bytes.Equal(got, original) {
		t.Fatal("launcher did not reconstruct the original archive byte for byte")
	}
}

func inflateGeometryTest(t *testing.T, dir string, parts []webPart) []byte {
	t.Helper()
	var got bytes.Buffer
	for _, part := range parts {
		b, err := os.ReadFile(filepath.Join(dir, part.Name))
		if err != nil {
			t.Fatal(err)
		}
		r, err := gzip.NewReader(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		n, err := io.Copy(&got, r)
		r.Close()
		if err != nil || n != part.Bytes {
			t.Fatalf("part %s: %d bytes, %v", part.Name, n, err)
		}
	}
	return got.Bytes()
}

func TestWebGeometrySmallMeshFallback(t *testing.T) {
	dir := t.TempDir()
	verts, indices := fixture.Arch(10, 0)
	raw, err := (kaiju_mesh.KaijuMesh{Name: "tiny", Verts: verts, Indexes: indices}).Serialize()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "game.dat")
	files := []content_archive.SourceContent{{Key: "tiny", RawData: raw}}
	if err := content_archive.CreateArchiveFromFiles(nil, path, files, nil); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var sources webGeometrySources
	sources.add("tiny")
	parts, recipe, err := sources.split(dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	if recipe != nil || !bytes.Equal(inflateGeometryTest(t, dir, parts), before) {
		t.Fatal("small release should keep ordinary gzip")
	}
	if err := writeWebPage(dir, webPageData{Title: "Tiny", Parts: parts, Geometry: recipe}, nil); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"index.html", "main.js"} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || strings.Contains(string(b), "function unpackGeometry(") || strings.Contains(string(b), "id=\"geometry\"") {
			t.Fatalf("unexpected geometry payload in %s: %v", name, err)
		}
	}
}

func TestWebGeometrySharedIndices(t *testing.T) {
	// A plain GLB without streaming pages. Two primitives share one
	// unsigned-short index range, with an offset inside its buffer view.
	const count = 30000
	const header = `{"buffers":[{"byteLength":60004}],"bufferViews":[{"buffer":0,"byteLength":60004}],
	"accessors":[{"bufferView":0,"byteOffset":4,"componentType":5123,"count":30000,"type":"SCALAR"}],
	"meshes":[{"primitives":[{"indices":0},{"indices":0}]}]}`
	doc := []byte(header)
	for len(doc)%4 != 0 {
		doc = append(doc, ' ')
	}
	bin := make([]byte, 4+2*count)
	for i := range count {
		binary.LittleEndian.PutUint16(bin[4+i*2:], uint16(i))
	}
	raw := binary.LittleEndian.AppendUint32([]byte("glTF"), 2)
	raw = binary.LittleEndian.AppendUint32(raw, uint32(28+len(doc)+len(bin)))
	raw = binary.LittleEndian.AppendUint32(raw, uint32(len(doc)))
	raw = append(append(raw, "JSON"...), doc...)
	raw = binary.LittleEndian.AppendUint32(raw, uint32(len(bin)))
	raw = append(append(raw, "BIN\x00"...), bin...)
	dir := t.TempDir()
	path := filepath.Join(dir, "game.dat")
	files := []content_archive.SourceContent{{Key: "shared", RawData: raw}}
	if err := content_archive.CreateArchiveFromFiles(nil, path, files, nil); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var sources webGeometrySources
	sources.add("shared")
	parts, recipe, err := sources.split(dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	if recipe == nil || len(recipe.Sections) != 0 || len(recipe.Indices) != 1 || recipe.Indices[0][2] != 2 {
		t.Fatalf("expected exactly one 16-bit index range, got %+v", recipe)
	}
	if err := writeWebPage(dir, webPageData{Title: "Shared", Parts: parts, Geometry: recipe}, nil); err != nil {
		t.Fatal(err)
	}
	t.Run("shipped launcher", func(t *testing.T) { runGeometryDecoder(t, dir, original) })
}

func TestWebGeometryFilters(t *testing.T) {
	for _, width := range []int{2, 4} {
		// Wrap in both directions and include all high bytes.
		original := []byte{0xff, 0xff, 0xff, 0xff, 1, 0, 0, 0, 0, 0, 0x12, 0x80}
		packed := packWebIndices(original, width)
		n := len(original) / width
		result := make([]byte, len(original))
		var index uint32
		for i := range n {
			for j := range width {
				index += uint32(packed[i+j*n]) << (j * 8)
			}
			if width == 2 {
				binary.LittleEndian.PutUint16(result[i*2:], uint16(index))
			} else {
				binary.LittleEndian.PutUint32(result[i*4:], index)
			}
		}
		if !bytes.Equal(result, original) {
			t.Fatalf("incorrect %d-byte delta stream", width)
		}
	}
	// A mostly unmatched page should not be encoded. A single differing
	// sign bit must survive in the literal stream, including negative zero.
	page := make([]byte, 64*32)
	refs := make([]uint32, 32)
	page[3] = 0x80
	result := packWebPage(nil, [5]int{}, 1, page, refs)
	if len(result) != len(page) || result[0] != 0 || result[1] != 1 || !bytes.Equal(result[128:192], page[:64]) {
		t.Fatal("literal vertex changed")
	}
	for i := range refs {
		page[i*64] = 1
	}
	if packWebPage(nil, [5]int{}, 1, page, refs) != nil {
		t.Fatal("encoded an all-literal page")
	}
	for _, bad := range [][]byte{nil, []byte("glTF"), append([]byte("glTF"), make([]byte, 48)...)} {
		if _, ok := webGLBLayout(bad); ok {
			t.Fatal("invalid mesh accepted")
		}
	}
}
