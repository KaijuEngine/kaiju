/******************************************************************************/
/* confirm_prompt_overlay.go                                                  */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package confirm_prompt

import (
	"log/slog"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/profiler/tracing"
)

type ConfirmPrompt struct {
	doc    *document.Document
	uiMan  ui.Manager
	config Config
	escape hid.KeyCallbackId
}

type Config struct {
	Title       string
	Description string
	ConfirmText string
	CancelText  string
	OnConfirm   func()
	OnCancel    func()
	Items       []string
	DiscardText string
	OnDiscard   func()
}

func Show(host *engine.Host, config Config) (*ConfirmPrompt, error) {
	defer tracing.NewRegion("confirm_prompt.Show").End()
	ip := &ConfirmPrompt{config: config}
	ip.uiMan.Init(host)
	var err error
	ip.doc, err = markup.DocumentFromHTMLAsset(&ip.uiMan, "editor/ui/overlay/confirm_prompt.go.html",
		ip.config, map[string]func(*document.Element){
			"confirm": ip.confirm,
			"cancel":  ip.cancel,
			"discard": ip.discard,
		})
	if err != nil {
		ip.uiMan.Shutdown()
		return ip, err
	}
	if config.OnDiscard != nil {
		ip.doc.EnableKeyboardNavigation()
		cancel, _ := ip.doc.GetElementById("cancel")
		ip.doc.FocusElement(cancel)
		ip.escape = host.Window.Keyboard.AddKeyCallback(func(key int, state hid.KeyState) {
			if key == hid.KeyboardKeyEscape && (state == hid.KeyStateDown || state == hid.KeyStatePressedAndReleased) {
				host.RunNextFrame(func() { ip.cancel(nil) })
			}
		})
	}
	return ip, err
}

func (ip *ConfirmPrompt) Close() {
	defer tracing.NewRegion("ConfirmPrompt.Close").End()
	if ip.doc == nil {
		return
	}
	if ip.config.OnDiscard != nil {
		ip.uiMan.Host.Window.Keyboard.RemoveKeyCallback(ip.escape)
	}
	ip.doc.Destroy()
	ip.doc = nil
	ip.uiMan.Host.RunNextFrame(ip.uiMan.Shutdown)
}

func (ip *ConfirmPrompt) discard(*document.Element) {
	if ip.doc != nil && ip.config.OnDiscard != nil {
		ip.Close()
		ip.config.OnDiscard()
	}
}

func (ip *ConfirmPrompt) confirm(e *document.Element) {
	defer tracing.NewRegion("ConfirmPrompt.confirm").End()
	if ip.doc == nil {
		return
	}
	ip.Close()
	if ip.config.OnConfirm == nil {
		slog.Error("the input prompt didn't have a OnConfirm set, nothing to do")
		return
	}
	ip.config.OnConfirm()
}

func (ip *ConfirmPrompt) cancel(e *document.Element) {
	defer tracing.NewRegion("ConfirmPrompt.cancel").End()
	if ip.doc == nil {
		return
	}
	ip.Close()
	if ip.config.OnCancel != nil {
		ip.config.OnCancel()
	}
}
