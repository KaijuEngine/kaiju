package mesh_terrain_workspace

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/localization"
	"kaijuengine.com/platform/filesystem"
)

// Exchange only the tool input. The operation transform, brush settings,
// material and accepted history remain with the live terrain document.
func (w *Workspace) snapshotFile(kind string, save bool) {
	if w.proposal != nil {
		w.status(w.messages().Label("editor.terrain.acceptOrDiscardTheAIProposalFirst", "Accept or discard the AI proposal first."))
		return
	}
	if save && (kind == "source" && w.op.Source == nil || kind == "raster" && w.op.Raster == nil) {
		w.status(w.messages().Label("editor.terrain.loadAMeshOrRasterBeforeExporting", "Load a mesh or raster before exporting."))
		return
	}
	var file string
	choose := func(p string) { file = p }
	root := w.ed.ProjectFileSystem().Name()
	label := w.messages().Label("editor.terrain.input.meshFile", "Terrain mesh JSON")
	if kind == "raster" {
		label = w.messages().Label("editor.terrain.input.rasterFile", "Terrain raster JSON")
	}
	filter := []filesystem.DialogExtension{{Name: label, Extension: ".json"}}
	w.ed.BlurInterface()
	defer w.ed.FocusInterface()
	var err error
	if save {
		err = w.Host.Window.SaveFileDialog(root, w.op.Tool+"."+kind+".json", filter, choose, nil)
	} else {
		err = w.Host.Window.OpenFileDialog(root, filter, choose, nil)
	}
	if err == nil && file != "" {
		if save {
			err = writeSnapshot(file, kind, w.op)
		} else {
			err = w.loadSnapshot(file, kind)
		}
		if err == nil {
			if save {
				w.status(w.messages().FormatLabel("editor.terrain.report.exported", "Exported {name}", localization.Args{"name": filepath.Base(file)}))
			} else {
				w.status(w.messages().FormatLabel("editor.terrain.report.loadedFile", "Loaded {name}. Apply or update the operation to keep this input.", localization.Args{"name": filepath.Base(file)}))
			}
		}
	}
	if err != nil {
		w.status(w.inputDiagnostic(err))
	}
}

func (w *Workspace) loadSnapshot(file, kind string) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	input := &io.LimitedReader{R: f, N: mt.MaxSourceBytes + 1}
	op := w.op
	var dst any
	switch kind {
	case "source":
		op.Source = new(mt.Mesh)
		dst = op.Source
	case "raster":
		op.Raster = new(mt.Raster)
		dst = op.Raster
	default:
		return errors.New("choose a mesh or raster snapshot")
	}
	// JSON v2 enforces vector lengths and duplicate keys. Reject nulls too,
	// since treating missing coordinates or samples as zero changes geometry.
	err = json.UnmarshalRead(input, dst, json.RejectUnknownMembers(true), json.WithUnmarshalers(
		json.UnmarshalFromFunc(func(d *jsontext.Decoder, _ any) error {
			if d.PeekKind() == 'n' {
				return errors.New("null is not a terrain snapshot value")
			}
			return errors.ErrUnsupported
		})))
	if input.N == 0 {
		return errors.New("terrain snapshot exceeds 512 MiB")
	}
	if err != nil {
		return err
	}
	return w.installToolInput(op)
}

func (w *Workspace) installToolInput(op mt.Operation) error {
	if w.proposal != nil || w.session.Stroking() {
		return errors.New("finish the active stroke or proposal before replacing a tool input")
	}
	if err := mt.ValidateToolSettings(op); err != nil {
		return err
	}
	if w.preview != nil {
		trial, err := w.evaluateTrial(op, w.previewReplace, w.previewRetool)
		if err != nil {
			return err
		}
		w.preview = trial
	}
	w.op = op
	w.showTool()
	w.view.showPath()
	if w.preview != nil {
		w.trialControls()
		w.view.refresh()
	}
	return nil
}

func writeSnapshot(file, kind string, op mt.Operation) error {
	if !strings.EqualFold(filepath.Ext(file), ".json") || strings.HasSuffix(strings.ToLower(file), ".terrain.json") {
		return errors.New("choose a separate .json snapshot file")
	}
	var data any
	switch {
	case kind == "source" && op.Source != nil:
		data = op.Source
	case kind == "raster" && op.Raster != nil:
		data = op.Raster
	default:
		return errors.New("no mesh or raster to export")
	}
	if err := mt.ValidateToolSettings(op); err != nil {
		return err
	}
	// Overwrite only the exact name confirmed in the native file dialog.
	f, err := os.CreateTemp(filepath.Dir(file), ".terrain-snapshot-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.MarshalWrite(f, data, json.Deterministic(true))
	if err == nil {
		if stat, e := f.Stat(); e != nil {
			err = e
		} else if stat.Size() > mt.MaxSourceBytes {
			err = errors.New("terrain snapshot exceeds 512 MiB")
		}
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), file)
}
