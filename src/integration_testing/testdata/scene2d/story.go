package gameplay

import (
	_ "embed"
	"log/slog"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/dialogue"
	audio "kaijuengine.com/engine_entity_data/engine_entity_data_audio"
	sequence "kaijuengine.com/engine_entity_data/engine_entity_data_sequence"
	ui "kaijuengine.com/engine_entity_data/engine_entity_data_ui"
	"kaijuengine.com/matrix"
)

//go:embed dialogue/Main.dialogue
var harborScript []byte

// The UI, sound and Greeting sequence live on the same Stage entity.
// The story decides which items the player has and which actions to bind.
//
//kaiju:component harbor-story
type HarborStory struct {
	Letters int    `field:"letters" default:"1" tip:"Carry a letter to unlock the voiced reply."`
	Locale  string `field:"locale" default:"fr" tip:"Use fr for French subtitles or en for English."`
	program *dialogue.Program
	line    dialogue.Line
	pending string
	failed  bool
}

func (s *HarborStory) Update(ctx engine.Context, dt matrix.Float) {
	screen := ui.Current(ctx.Entity)
	if screen == nil || s.failed {
		return
	}
	if err := s.step(ctx, screen); err != nil {
		slog.Error("Harbor dialogue", "error", err)
		s.failed = true
	}
}

func (s *HarborStory) step(ctx engine.Context, screen *ui.Screen) error {
	flags := map[string]bool{"letter": s.Letters > 0}
	var err error
	if s.program == nil {
		doc, err := dialogue.Decode(harborScript)
		if err != nil {
			return err
		}
		s.program, err = doc.Prepare()
		if err != nil {
			return err
		}
		screen.OnAction.Add(func(a ui.Action) { s.pending = a.Name })
		s.line, err = s.program.Line("", s.Locale, flags)
		if err != nil {
			return err
		}
	} else {
		// Ignore delayed UI events from the preceding line.
		pending := s.pending
		s.pending = ""
		action := ""
		for _, choice := range s.line.Choices {
			if pending == choice.ID || ctx.Host.Input.Pressed(choice.ID) {
				action = choice.ID
			}
		}
		if action == "" {
			return nil
		}
		s.line, err = s.program.Advance(s.line.ID, action, s.Locale, flags)
		if err != nil {
			return err
		}
	}
	// Space is also a KUI activation key. Release the previous response
	// before its button becomes visible again on a later line.
	screen.Document.FocusElement(nil)
	show := func(id, text string) {
		if e, ok := screen.Document.GetElementById(id); ok {
			e.UI.SetVisibility(text != "")
			if text != "" {
				e.InnerLabel().SetText(text)
			}
		}
	}
	show("speaker", s.line.Name)
	show("line", s.line.Text)
	for _, id := range []string{"ask", "wait", "back"} {
		text := ""
		for _, c := range s.line.Choices {
			if c.ID == id {
				text = c.Text
			}
		}
		show(id, text)
	}
	if s.line.Voice != "" {
		audio.Trigger(ctx.Entity, s.line.Voice)
	}
	if player := sequence.SequenceFor(ctx.Entity); player != nil {
		if s.line.Sequence == string(ctx.Entity.Id()) {
			return player.Play()
		}
		return player.Seek(0)
	}
	return nil
}
