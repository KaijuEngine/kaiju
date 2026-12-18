package dialogue_workspace

import (
	"errors"
	"fmt"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_overlay/content_selector"
	"kaijuengine.com/engine/systems/dialogue"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/audio"
	"kaijuengine.com/rendering/textures"
)

func (w *Workspace) audit() {
	w.stopVoice()
	w.view = "audit"
	w.refresh()
	issues := w.project().CheckDialogue(w.file.Document)
	rows := make([]row, 0, len(issues))
	blocking := 0
	for _, issue := range issues {
		if issue.Level == "error" {
			blocking++
		}
		rows = append(rows, row{id: issue.Node, label: issue.Level + " / " + issue.Code + "   " + issue.Message})
	}
	w.rows("issues", rows)
	w.text("report", fmt.Sprintf("%d errors   /   %d warnings", blocking, len(issues)-blocking))
	if len(issues) == 0 {
		w.status("Dialogue and references validated.")
	} else {
		w.status("Choose a diagnostic to locate its node.")
	}
}

func (w *Workspace) pick(id string) error {
	kind, field := "Texture", "linePortrait"
	switch id {
	case "pickVoice":
		kind, field = "Sound", "voice"
	case "pickActor", "pickActorSprite":
		field = "actorPortrait"
	case "pickMusic":
		kind, field = "Music", "voice"
	}
	if strings.HasSuffix(id, "Sprite") {
		kind = "Sprite"
	}
	w.ed.BlurInterface()
	_, err := content_selector.Show(w.ed, kind, func(key string) {
		w.ed.FocusInterface()
		if key == "" {
			return
		}
		w.field(field, key)
		w.draft = true
		w.report(w.apply())
		w.refresh()
	}, w.ed.FocusInterface)
	if err != nil {
		w.ed.FocusInterface()
	}
	return err
}

func (w *Workspace) flags() map[string]bool {
	flags := map[string]bool{}
	for _, f := range strings.Split(w.input("flags"), ",") {
		if key := strings.TrimSpace(f); key != "" {
			flags[key] = true
		}
	}
	return flags
}

func (w *Workspace) preview() error {
	line, err := w.file.Document.Line("", w.input("previewLocale"), w.flags())
	if err != nil {
		w.audit()
		return err
	}
	w.visited = nil
	w.showLine(line)
	return nil
}
func (w *Workspace) advance(choice string) error {
	line, err := w.file.Document.Advance(w.line.ID, choice, w.input("previewLocale"), w.flags())
	if err != nil {
		return err
	}
	w.showLine(line)
	return nil
}
func (w *Workspace) showLine(line dialogue.Line) {
	w.stopVoice()
	w.line = line
	if line.ID != "" {
		if len(w.visited) > 0 {
			w.visited[len(w.visited)-1].active = false
		}
		w.visited = append(w.visited, row{id: line.ID, label: line.ID + "   /   " + strings.Join(strings.Fields(line.Text), " "), active: true})
		// Deliberate cycles may be followed indefinitely. Keep the latest steps.
		if len(w.visited) > 64 {
			w.visited = w.visited[1:]
		}
	}
	w.rows("played", w.visited)
	w.view = "player"
	w.refresh()
	w.element("spoken").UI.ToTextArea().SetTextWithoutEvent(line.Text)
	speaker := line.Name
	if speaker == "" {
		speaker = "Narration"
	}
	w.text("speaker", speaker)
	w.visible("locate", line.ID != "")
	w.visible("audition", line.Voice != "")
	cues := []string{}
	if line.Voice != "" {
		cues = append(cues, "Voice "+line.Voice)
	}
	if line.Sequence != "" {
		cues = append(cues, "Sequence "+line.Sequence)
	}
	w.text("cues", strings.Join(cues, "   /   "))
	var replies []row
	prompt := "Choose a response"
	for _, c := range line.Choices {
		replies = append(replies, row{id: c.ID, label: c.Text})
	}
	if line.End {
		prompt = "End of dialogue"
	} else if len(replies) == 0 {
		prompt = "Next line"
		replies = append(replies, row{label: "Continue"})
	}
	w.rows("replies", replies)
	w.text("prompt", prompt)
	w.status("Preview uses temporary flags. Sequence cues are listed for inspection.")
	w.report(w.showPortrait(line.Portrait))
}
func (w *Workspace) showPortrait(ref string) error {
	w.visible("portrait", false)
	if ref == "" {
		return nil
	}
	id, region, part := strings.Cut(ref, "#")
	cc, err := w.ed.Cache().Read(id)
	if err != nil {
		return err
	}
	uv := matrix.Vec4{0, 0, 1, 1}
	if cc.Config.Type == "Sprite" {
		m, err := authoring.OpenSprite(w.ed.ProjectFileSystem(), w.ed.Cache(), id)
		if err != nil {
			return err
		}
		d := m.Document()
		id = d.Texture
		r := d.Regions[0]
		if part {
			var ok bool
			r, ok = d.Region(region)
			if !ok {
				return fmt.Errorf("missing portrait region %q", region)
			}
		}
		size := matrix.Vec2FromArray(m.Size())
		x, y, width, height := matrix.Float(r.Source[0]), matrix.Float(r.Source[1]), matrix.Float(r.Source[2]), matrix.Float(r.Source[3])
		uv = matrix.Vec4{x / size[0], 1 - (y+height)/size[1], width / size[0], height / size[1]}
	} else if cc.Config.Type != "Texture" || part {
		return errors.New("Choose a texture or sprite portrait.")
	}
	// Freshly imported project textures are available from Content before
	// they enter the host's asset database. Load from the working source.
	cache := w.Host.TextureCache()
	tex, available := cache.Find(id, textures.TextureFilterLinear)
	if !available {
		raw, _, err := w.ed.Cache().SpriteTexture(w.ed.ProjectFileSystem(), id)
		if err != nil {
			return err
		}
		tex, err = cache.InsertImageTexture(id, raw, textures.TextureFilterLinear)
		if err != nil {
			return err
		}
	}
	e := w.element("portrait")
	e.UIPanel.SetBackground(tex)
	e.UIPanel.SetColor(matrix.ColorWhite())
	e.UI.ShaderData().UVs = uv
	w.visible("portrait", true)
	width, height := matrix.Float(tex.Width)*uv[2], matrix.Float(tex.Height)*uv[3]
	scale := 120 * w.Host.Window.UIScale() / max(width, height, 1)
	e.UI.Layout().Scale(width*scale, height*scale)
	return nil
}
func (w *Workspace) stopVoice() {
	if w.voice != 0 {
		if a := w.Host.Audio(); a != nil {
			a.Stop(w.voice)
		}
		w.voice = 0
	}
}
func (w *Workspace) audition() error {
	a := w.Host.Audio()
	if a == nil {
		return errors.New("Audio preview requires an output device.")
	}
	w.stopVoice()
	voice := w.line.Voice
	cc, err := w.ed.Cache().Read(voice)
	if err != nil {
		return err
	}
	var clip *audio.AudioClip
	switch cc.Config.Type {
	case "Sound":
		clip, err = a.LoadSound(w.Host.AssetDatabase(), voice)
	case "Music":
		clip, err = a.LoadMusic(w.Host.AssetDatabase(), voice)
	default:
		return errors.New("Choose a sound or music asset.")
	}
	if err != nil {
		return err
	}
	w.voice = a.Play(clip)
	if w.voice == 0 {
		return errors.New("Cannot preview that voice clip.")
	}
	return nil
}
