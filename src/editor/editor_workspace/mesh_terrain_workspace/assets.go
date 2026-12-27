package mesh_terrain_workspace

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"kaijuengine.com/editor/editor_overlay/confirm_prompt"
	"kaijuengine.com/editor/editor_overlay/content_selector"
	"kaijuengine.com/editor/editor_overlay/file_browser"
	"kaijuengine.com/editor/editor_workspace"
	terrain "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/editor/mesh_terrain/publish"
)

func (w *Workspace) sources() {
	choices := w.el("sources").UI.ToSelect()
	choices.ClearOptions()
	choices.AddOption("Open terrain", "")
	dir := path.Dir(terrain.DefaultPath("Terrain"))
	files, err := fs.ReadDir(w.ed.ProjectFileSystem().Root.FS(), dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		w.status(err.Error())
	}
	for _, file := range files {
		if name, ok := strings.CutSuffix(file.Name(), ".terrain.json"); ok && !file.IsDir() {
			choices.AddOption(name, path.Join(dir, file.Name()))
		}
	}
	choices.PickOptionWithoutEvent(0)
}
func (w *Workspace) confirmReplace(apply func()) {
	if !w.session.Dirty {
		apply()
		return
	}
	w.ed.BlurInterface()
	_, err := confirm_prompt.Show(w.Host, confirm_prompt.Config{
		Title: "Discard unsaved terrain?", Description: "Opening another terrain will discard edits to " + w.session.Doc.Name + ".",
		ConfirmText: "Discard", CancelText: "Cancel",
		OnConfirm: func() { w.ed.FocusInterface(); apply() }, OnCancel: w.ed.FocusInterface,
	})
	if err != nil {
		w.ed.FocusInterface()
		w.status(err.Error())
	}
}

func (w *Workspace) fresh() (*terrain.Session, error) {
	name := "Terrain"
	files := w.ed.ProjectFileSystem()
	for i := 2; files.FileExists(terrain.DefaultPath(name)); i++ {
		name = fmt.Sprintf("Terrain %d", i)
	}
	s, err := terrain.New(name, terrain.Mesh{})
	if err != nil {
		return nil, err
	}
	s.MarkClean()
	return s, nil
}
func (w *Workspace) newDocument() {
	w.confirmReplace(func() {
		s, err := w.fresh()
		if err != nil {
			w.status(err.Error())
			return
		}
		w.replace(s)
		w.status("Choose a starting surface and click Apply.")
	})
}
func (w *Workspace) openDocument(p string) {
	if p == "" {
		return
	}
	w.confirmReplace(func() {
		s, err := terrain.Open(w.ed.ProjectFileSystem().Root, p)
		if err != nil {
			w.status(err.Error())
			return
		}
		w.replace(s)
		w.status("Opened " + s.Path)
	})
}

func (w *Workspace) Save() error { return w.save("") }
func (w *Workspace) save(p string) error {
	if w.preview != nil {
		err := errors.New("Apply or discard the tool preview before saving.")
		w.status(err.Error())
		return err
	}
	if err := w.session.Save(w.ed.ProjectFileSystem().Root, p); err != nil {
		w.status(err.Error())
		return err
	}
	if w.opened {
		w.sources()
		w.showDocument()
	}
	w.status("Saved " + w.session.Path)
	return nil
}
func (w *Workspace) saveAs() {
	p := terrain.DefaultPath(w.session.Doc.Name)
	if strings.EqualFold(p, w.session.Path) {
		w.status("Change the terrain name before saving a copy.")
		return
	}
	w.save(p)
}
func (w *Workspace) UnsavedChanges() []editor_workspace.PendingChange {
	if w.session == nil || !w.session.Dirty {
		return nil
	}
	return []editor_workspace.PendingChange{{Name: "Mesh Terrain · " + w.session.Doc.Name, Save: func(done func(error)) { done(w.Save()) }}}
}

func (w *Workspace) publish() {
	if w.preview != nil {
		w.status("Apply or discard the tool preview before publishing.")
		return
	}
	if len(w.session.Mesh.Indices) == 0 {
		w.status("Add a surface before publishing.")
		return
	}
	if w.session.Dirty || w.session.Path == "" {
		if err := w.Save(); err != nil {
			return
		}
	}
	result, err := editor_workspace.PublishMeshTerrain(w.ed, &w.session.Doc)
	if err != nil {
		w.status(err.Error())
		return
	}
	w.status(fmt.Sprintf("Published %d sections and %d plants. Save the Stage to keep the changes.", result.Sections, result.Foliage))
}

func (w *Workspace) assetLabel(button, id, fallback string) {
	text := fallback
	if id != "" {
		text = id
		if cc, err := w.ed.Cache().Read(id); err == nil && cc.Config.Name != "" {
			text = cc.Config.Name
		}
	}
	w.label(button, text)
}

func (w *Workspace) asset(field string, clear bool) {
	apply := func(id string) {
		switch field {
		case "material":
			w.outcome(w.session.Edit(func(d *terrain.Document) error { d.Material = id; return nil }), "Terrain material updated.")
		case "source":
			if id == "" {
				w.op.Source = nil
			} else {
				m, err := publish.Convert(w.ed.ProjectFileSystem(), w.ed.Cache(), id)
				if err != nil {
					w.status(err.Error())
					return
				}
				w.op.Source = &m
			}
			w.showTool()
			w.view.showPath()
			w.refreshTrial()
		case "plantMesh", "plantMaterial":
			w.editSpecies(func(v any) error {
				f := v.(*terrain.Foliage)
				if field == "plantMesh" {
					f.Mesh = id
				} else {
					f.Material = id
				}
				return nil
			})
		case "addPlant":
			w.plants.selected = nil
			name := "Species"
			if cc, err := w.ed.Cache().Read(id); err == nil && cc.Config.Name != "" {
				name = cc.Config.Name
			}
			err := w.session.Edit(func(d *terrain.Document) error {
				f := terrain.Foliage{Name: name, Mesh: id, Density: .05, Spacing: 1, MaxSlope: 45, MinScale: .8, MaxScale: 1.2, AlignNormal: true, RandomYaw: true, Seed: len(d.Foliage) + 1}
				d.Foliage = append(d.Foliage, f)
				return nil
			})
			if err == nil {
				w.species = len(w.session.Doc.Foliage) - 1
			}
			w.outcome(err, "Added "+name+".")
		}
	}
	if clear {
		apply("")
		return
	}
	kind := "Mesh"
	if field == "material" || field == "plantMaterial" {
		kind = "Material"
	}
	w.ed.BlurInterface()
	_, err := content_selector.Show(w.ed, kind, func(id string) {
		w.ed.FocusInterface()
		if id != "" {
			apply(id)
		}
	}, w.ed.FocusInterface)
	if err != nil {
		w.ed.FocusInterface()
		w.status(err.Error())
	}
}

func loadImage(file string, width, height int) (*terrain.Raster, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return terrain.ReadRaster(f, filepath.Ext(file), width, height)
}
func (w *Workspace) readRaster() {
	w.ed.BlurInterface()
	_, err := file_browser.Show(w.Host, file_browser.Config{
		Title: "Choose a height or brush image", OnlyFiles: true, ExtFilter: []string{"png", "jpg", "jpeg", "r16"},
		StartingPath: w.ed.ProjectFileSystem().Name(), OnCancel: w.ed.FocusInterface,
		OnConfirm: func(paths []string) {
			w.ed.FocusInterface()
			if len(paths) == 0 {
				return
			}
			width, _ := strconv.Atoi(w.el("rawWidth").UI.ToInput().Text())
			height, _ := strconv.Atoi(w.el("rawHeight").UI.ToInput().Text())
			raster, err := loadImage(paths[0], width, height)
			if err != nil {
				w.status(err.Error())
				return
			}
			w.op.Raster = raster
			w.showTool()
			w.refreshTrial()
			w.status("Loaded " + filepath.Base(paths[0]) + ".")
		},
	})
	if err != nil {
		w.ed.FocusInterface()
		w.status(err.Error())
	}
}
