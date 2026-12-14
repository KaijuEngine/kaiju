package spirv

import (
	"encoding/binary"
	"os"
	"testing"
)

func readBinary(t testing.TB, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// Exercise both raw bytes and targeted word mutations. Retaining the
// surrounding declarations reaches errors beyond the header and word counts.
func FuzzParseReflect(f *testing.F) {
	var seeds [][]byte
	for _, name := range []string{"layout", "optimized", "resources", "entries", "workgroup", "localsizeid"} {
		data := readBinary(f, "testdata/"+name+".spv")
		seeds = append(seeds, data)
		f.Add(data)
		f.Add([]byte{byte(len(seeds) - 1), 20, 0, 1, 0, 0, 0})
	}
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) == 7 {
			source := seeds[int(data[0])%len(seeds)]
			pos := int(binary.LittleEndian.Uint16(data[1:])) % (len(source) / 4)
			value := binary.LittleEndian.Uint32(data[3:])
			data = append([]byte(nil), source...)
			binary.LittleEndian.PutUint32(data[pos*4:], value)
		}
		m, err := Parse(data)
		if err != nil {
			return
		}
		for _, entry := range m.entries[:min(4, len(m.entries))] {
			got, err := m.Reflect(entry.Name, entry.Model)
			if err == nil && (got.EntryPoint.ID != entry.ID || got.EntryPoint.Model != entry.Model) {
				t.Fatal("wrong entry point")
			}
		}
	})
}

func BenchmarkReflection(b *testing.B) {
	const dir = "../../editor/editor_embedded_content/editor_content/renderer/spv/"
	for _, name := range []string{"pbr.frag", "pbr_skinned.vert", "temporal.comp"} {
		data := readBinary(b, dir+name+".spv")
		m, err := Parse(data)
		if err != nil {
			b.Fatal(err)
		}
		e := m.EntryPoints()[0]
		b.Run(name+"/Parse", func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(data)))
			for b.Loop() {
				if _, err := Parse(data); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run(name+"/Reflect", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := m.Reflect(e.Name, e.Model); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
