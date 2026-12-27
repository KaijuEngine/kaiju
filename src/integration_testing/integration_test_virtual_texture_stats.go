//go:build debug && editor

package integration_testing

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"uuid"

	"kaijuengine.com/editor"
	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	stats "kaijuengine.com/editor/virtual_texture_stats"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	material "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	"kaijuengine.com/matrix"
	vt "kaijuengine.com/rendering/virtual_texture"
)

func init() {
	tests["virtual-texture-stats"] = func(host *engine.Host) { testVirtualTextureStats(host, false) }
	tests["virtual-texture-pools"] = func(host *engine.Host) { testVirtualTextureStats(host, true) }
}

// Compare a live Lighting profile, the attached MCP session and the actual
// host caches. The temporary project's packaged pages must also be readable.
func testVirtualTextureStats(host *engine.Host, accelerated bool) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	root, d, texture, id := streamingTextureFixture()
	ctx := context.Background()
	for _, mode := range []string{"off", "srgb"} {
		_, err := d.SetVirtualTexture(ctx, texture, mode)
		must(err)
		d.Close()
		d, err = authoring.Open(root, "")
		must(err)
		cc, err := d.Cache.Read(texture)
		must(err)
		graph, _, _, err := d.OpenStudio(id)
		must(err)
		if cc.VirtualTextureMode() != mode || graph.Doc.Parameters[0].Asset != texture {
			panic("SVT round trip lost the mode or the editable graph")
		}
	}
	cfg := vt.DefaultAsset()
	cfg.Layout = vt.LayoutSurface
	if accelerated {
		cfg.Adaptive, cfg.Compression, cfg.WriterMode = true, true, vt.WriterGPU
		cfg.AlignBorder()
	}
	volume, err := d.SaveRVT(ctx, authoring.RVTSource{Path: "Content/Test.rvt", Settings: cfg})
	must(err)
	asset := volume["id"].(string)
	receiver := uuid.NewV7().String()
	state, err := ms.FromPreset("rvt-receiver")
	must(err)
	raw, err := authoring.CookStudio(ctx, state, receiver)
	must(err)
	must(d.WriteStudio(ctx, "Content/Receiver.material", receiver, "", raw))
	must(d.Cache.SetAlwaysPackage(d.Files, []string{texture}, true))
	must(d.Save())
	report, err := d.ValidateProject(ctx)
	must(err)
	fmt.Printf("VT project validation %+v\n", report)
	if !report.Valid || report.Materials != 2 || report.EditableMaterials != 2 {
		panic("failed authoring validation")
	}
	d.Close()
	ed, w, handler, cleanup, err := editor.IntegrationLighting(host, root)
	must(err)
	must(os.MkdirAll(filepath.Join(root, "build"), 0755))
	must(ed.Project().Package(host.AssetDatabase()))
	archive, err := assets.NewArchiveDatabase(filepath.Join(root, "build", "game.dat"), []byte(ed.Project().Settings.ArchiveEncryptionKey))
	must(err)
	product, err := vt.OpenAsset(archive, vt.AssetKey(texture))
	must(err)
	cache, err := vt.NewCache(product, 2)
	must(err)
	cache.Request(vt.Page{Mip: 0, X: 2, Y: 1})
	changed, err := cache.Update(1)
	must(err)
	if !changed || cache.Stats().Loaded != 3 {
		panic("release archive request failed")
	}
	archive.Close()
	scene := stages.Stage{Entities: []stages.EntityDescription{
		{Id: "receiver", Mesh: "plane", Material: receiver, Scale: matrix.Vec3One(), DataBinding: []stages.EntityDataBinding{{RegistraionKey: material.TerrainVTKey(), Fields: map[string]any{"Asset": asset, "Receiver": true, "Enabled": true}}}},
		{Id: "sample", Mesh: "plane", Material: id, Textures: []string{texture}, Scale: matrix.Vec3{3, 1.5, 3}, DataBinding: []stages.EntityDataBinding{{RegistraionKey: material.TerrainVTKey(), Fields: map[string]any{"Asset": asset, "Writer": true, "Receiver": false, "Enabled": true}}}},
		{Id: "volume", Scale: matrix.Vec3One(), DataBinding: []stages.EntityDataBinding{{RegistraionKey: material.RVTVolumeKey(), Fields: map[string]any{"Asset": asset, "Minimum": matrix.Vec3{-5, -5, -5}, "Maximum": matrix.Vec3{5, 5, 5}, "Enabled": true}}}},
	}}
	loaded := scene.Load(host)
	if len(loaded.Roots) != 3 {
		panic("failed to load the test scene")
	}
	el := func(id string) *document.Element {
		e, ok := w.Doc.GetElementById(id)
		if !ok {
			panic("missing " + id)
		}
		return e
	}
	el("profileTab").UI.ExecuteEvent(ui.EventTypeClick)
	edit := func(id, value string) {
		e := el(id).UI
		e.ToInput().SetTextWithoutEvent(value)
		e.ExecuteEvent(ui.EventTypeChange)
	}
	edit("streamingPoolMiB", "2")
	edit("streamingUploadsPerFrame", "6")
	compress := func(enable bool) {
		e := el("streamingCompression").UI
		e.ToCheckbox().SetCheckedWithoutEvent(enable)
		e.ExecuteEvent(ui.EventTypeChange)
	}
	if accelerated {
		compress(true)
		edit("streamingCompressedPoolMiB", "3")
	}
	el("save").UI.ExecuteEvent(ui.EventTypeClick)
	edit("streamingPoolMiB", "0")
	compress(false)
	edit("streamingCompressedPoolMiB", "0")
	el("reload").UI.ExecuteEvent(ui.EventTypeClick)
	if el("streamingCompression").UI.ToCheckbox().IsChecked() != accelerated ||
		(accelerated && el("streamingCompressedPoolMiB").UI.ToInput().Text() != "3") {
		panic("Lighting lost the compressed pool settings")
	}
	if el("streamingPoolMiB").UI.ToInput().Text() != "2" || el("streamingUploadsPerFrame").UI.ToInput().Text() != "6" {
		panic("Lighting lost saved streaming budget")
	}
	must(os.MkdirAll(".cache", 0755))
	var inspect func(int)
	attempts := 0
	inspect = func(index int) {
		controls := el("controls").UI.ToPanel()
		controls.SetScrollY(float32(controls.MaxScroll().Y()))
		selector := el("vtCache").UI.ToSelect()
		selector.PickOptionWithoutEvent(index)
		if selector.Value() == "" || index == 0 && !strings.HasPrefix(selector.Value(), "RVT ") || index == 1 && !strings.HasPrefix(selector.Value(), "SVT ") {
			if attempts < 60 {
				attempts++
				host.RunAfterTime(100*time.Millisecond, func() { inspect(index) })
				return
			}
			panic(fmt.Sprintf("invalid cache selector %q, %v", selector.Value(), stats.Read(host)))
		}
		// The automatic readout height changes when the selected cache changes.
		// Scroll after the live text has reached layout.
		host.RunAfterTime(700*time.Millisecond, func() {
			controls.SetScrollY(float32(controls.MaxScroll().Y()))
		})
		host.RunAfterTime(time.Second, func() {
			detail := el("vtDetail").InnerLabel().Text()
			name := selector.Value()
			fmt.Println("Lighting profile", name, detail)
			if len(name) < 5 || !strings.Contains(detail, name[4:]) || !strings.Contains(detail, "resident") {
				panic("missing live cache readout")
			}
			shot, err := captureScreenshotImage(host)
			must(err)
			prefix := "vt-profile"
			if accelerated {
				prefix = "vt-pools"
			}
			must(writeScreenshotImage(shot, fmt.Sprintf(".cache/%s-%d.png", prefix, index)))
			if index == 0 {
				inspect(1)
				return
			}
			expected := stats.Read(host)
			if expected.Streaming[texture].Resident < 2 || (!accelerated && expected.Streaming[texture].Capacity != 16) || expected.Runtime[asset].Capacity == 0 {
				panic(fmt.Sprintf("missing caches %+v", expected))
			}
			if accelerated {
				r, s, format := expected.Runtime[asset], expected.Streaming[texture], expected.PreferredFormat
				if format == "" || r.Format != format || s.Format != format || s.AtlasBytes <= 0 || r.AtlasBytes <= 0 ||
					expected.AtlasBytes[format] != int64(s.AtlasBytes+r.AtlasBytes) || !r.Adaptive || r.Regions == 0 || r.GPULoaded == 0 ||
					r.DirectResident == 0 || r.DirectResident > r.Resident ||
					!strings.Contains(el("vtPools").InnerLabel().Text(), strings.ToUpper(format)) {
					panic(fmt.Sprintf("accelerated pool mismatch %+v", expected))
				}
			}
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				_, err := handler(ctx, "inspect", json.RawMessage(`{"query":"session"}`))
				must(err)
				result, err := handler(ctx, "inspect", json.RawMessage(`{"query":"render.settings"}`))
				must(err)
				raw, err := json.Marshal(result.Data)
				must(err)
				var settings struct {
					Result struct {
						Effective struct {
							Pool           int  `json:"streamingPoolMiB"`
							Pages          int  `json:"streamingUploadsPerFrame"`
							Compression    bool `json:"streamingCompression"`
							CompressedPool int  `json:"streamingCompressedPoolMiB"`
						} `json:"effective"`
						VirtualTextures stats.Snapshot `json:"virtualTextures"`
					} `json:"result"`
				}
				must(json.Unmarshal(raw, &settings))
				got := settings.Result.VirtualTextures
				if accelerated && (!settings.Result.Effective.Compression || settings.Result.Effective.CompressedPool != 3 ||
					got.PreferredFormat != expected.PreferredFormat || got.AtlasBytes[got.PreferredFormat] != expected.AtlasBytes[expected.PreferredFormat] ||
					!got.Runtime[asset].Adaptive || got.Runtime[asset].GPULoaded == 0 || got.Runtime[asset].DirectResident == 0) {
					panic(fmt.Sprintf("MCP lost live pool settings or writer stats %+v", settings.Result))
				}
				if settings.Result.Effective.Pool != 2 || settings.Result.Effective.Pages != 6 {
					panic("MCP did not report the live streaming budget")
				}
				fmt.Printf("MCP virtualTextures %+v\n", got)
				if !got.Available || got.Feedback != expected.Feedback || got.Bytes != expected.Bytes || got.Streaming[texture].FeedbackID != expected.Streaming[texture].FeedbackID || got.Runtime[asset].Capacity != expected.Runtime[asset].Capacity || got.Runtime[asset].BakedLevels != 2 || got.Runtime[asset].Resident == 0 {
					panic("MCP readout differs from host caches")
				}
				host.RunAfterFrames(2, func() {
					cleanup()
					must(os.RemoveAll(root))
					if accelerated {
						fmt.Println("virtual-texture-pools passed")
					} else {
						fmt.Println("virtual-texture-stats passed")
					}
					os.Exit(0)
				})
			}()
		})
	}
	host.RunAfterFrames(15, func() {
		bake, err := material.BakeRVT(host, asset, 2)
		must(err)
		must(material.SetRVTBake(host, asset, bake))
		host.RunAfterTime(time.Second, func() { inspect(0) })
	})
}
