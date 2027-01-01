/******************************************************************************/
/* status_bar.go                                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package status_bar

import (
	"log/slog"
	"maps"
	"strconv"
	"strings"
	"sync/atomic"
	"weak"

	"kaijuengine.com/editor/common_interfaces"
	"kaijuengine.com/editor/editor_logging"
	"kaijuengine.com/editor/editor_overlay/context_menu"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/logging"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
	"kaijuengine.com/platform/filesystem"
	"kaijuengine.com/platform/profiler/tracing"
)

const maxLogEntries = 100

type StatusBar struct {
	logGeneration    atomic.Uint64
	doc              *document.Document
	log              *document.Element
	logCounts        map[string]int
	logPopup         *document.Element
	logEntryTemplate *document.Element
	uiMan            ui.Manager
	logging          *editor_logging.Logging
	outerInterface   common_interfaces.Focusable
	inPopup          bool
	entries          map[string][]editor_logging.Message
	filter           string
	query            string
	collapse         bool
	autoScroll       bool
	refreshQueued    bool
}

func (b *StatusBar) Initialize(host *engine.Host, logging *editor_logging.Logging, outerInterface common_interfaces.Focusable) error {
	defer tracing.NewRegion("StatusBar.Initialize").End()
	b.logging = logging
	b.outerInterface = outerInterface
	b.uiMan.Init(host)
	if err := b.loadDocument(); err != nil {
		return err
	}
	b.bindToSlog()
	return nil
}

func (b *StatusBar) RefreshLanguage() {
	counts, entries := b.logCounts, b.entries
	if err := b.loadDocument(); err != nil {
		slog.Error("Refreshing status bar", "error", err)
		return
	}
	b.logCounts, b.entries = counts, entries
}

func (b *StatusBar) loadDocument() error {
	old := b.doc
	var err error
	b.doc, err = markup.DocumentFromHTMLAsset(&b.uiMan, "editor/ui/global/status_bar.go.html",
		nil, map[string]func(*document.Element){
			"openLogWindow": b.openLogWindow,
			"searchLogs": func(e *document.Element) {
				b.query = strings.ToLower(strings.TrimSpace(e.UI.ToInput().Text()))
				b.renderLog(true)
			},
			"closePopup":   b.closePopup,
			"filterLogs":   func(e *document.Element) { b.filter = e.Attribute("data-level"); b.renderLog(true) },
			"collapseLogs": func(e *document.Element) { b.collapse = e.UI.ToCheckbox().IsChecked(); b.renderLog(false) },
			"autoScrollLogs": func(e *document.Element) {
				b.autoScroll = e.UI.ToCheckbox().IsChecked()
				if b.autoScroll {
					b.scrollToEnd()
				}
			},
			"clearLogs":          b.clearLogs,
			"copyLogs":           b.copyLogs,
			"rightClickLogEntry": b.rightClickLogEntry,
		})
	if err != nil {
		b.doc = old
		return err
	}
	if old != nil {
		old.Destroy()
	}
	b.setupUIReferences()
	return err
}

func (b *StatusBar) Focus() { b.uiMan.EnableUpdate() }
func (b *StatusBar) Blur() {
	defer tracing.NewRegion("StatusBar.Blur").End()
	if b.inPopup {
		return
	}
	b.uiMan.DisableUpdate()
}

func (b *StatusBar) IsFocusedOnInput() bool {
	return b.uiMan.Group.IsFocusedOnInput()
}

func (b *StatusBar) setupUIReferences() {
	defer tracing.NewRegion("StatusBar.setupUIReferences").End()
	b.log, _ = b.doc.GetElementById("log")
	b.logCounts = make(map[string]int, 3)
	b.entries = make(map[string][]editor_logging.Message, 4)
	b.autoScroll = true
	auto, _ := b.doc.GetElementById("autoScrollLogs")
	auto.UI.ToCheckbox().SetCheckedWithoutEvent(true)
	b.logPopup, _ = b.doc.GetElementById("logPopup")
	b.logEntryTemplate, _ = b.doc.GetElementById("logEntryTemplate")
	b.logPopup.UI.Hide()
}

func (b *StatusBar) bindToSlog() {
	defer tracing.NewRegion("StatusBar.bindToSlog").End()
	wb := weak.Make(b)
	b.logging.Bind(func(msg editor_logging.Message) {
		bar := wb.Value()
		if bar == nil {
			return
		}
		generation := bar.logGeneration.Load()
		bar.uiMan.Host.RunOnMainThread(func() {
			// A worker can queue a message just before Clear runs on the UI thread.
			if generation != bar.logGeneration.Load() {
				return
			}
			category := logCategory(msg.Category)
			bar.countLog(category)
			bar.doc.SetElementClassesWithoutApply(bar.log, category+"Status")
			bar.doc.ApplySubtreeStyles(bar.log)
			bar.log.InnerLabel().SetText(logCaption(bar.uiMan.Host.Messages, msg.Message))
			bar.record(category, msg)
			if bar.inPopup && !bar.refreshQueued && (bar.filter == "" || bar.filter == category) {
				bar.refreshQueued = true
				bar.uiMan.Host.RunNextFrame(func() {
					bar.refreshQueued = false
					if bar.inPopup {
						bar.renderLog(false)
					}
				})
			}
		})
	})
}

func logCategory(level string) string {
	if level == "warn" || level == "error" {
		return level
	}
	return "info"
}

// Keep the newest 100 messages per view. A burst of debug output should
// not evict an error from the Errors view.
func (b *StatusBar) record(category string, msg editor_logging.Message) {
	for _, key := range []string{"", category} {
		entries := b.entries[key]
		if len(entries) == maxLogEntries {
			copy(entries, entries[1:])
			entries = entries[:maxLogEntries-1]
		}
		b.entries[key] = append(entries, msg)
	}
}

type logRow struct{ category, text, trace string }

func logRows(entries []editor_logging.Message, collapse bool, messages *localization.Messages) []logRow {
	rows := make([]logRow, 0, len(entries))
	for i := 0; i < len(entries); {
		m := entries[i]
		end := i + 1
		for collapse && end < len(entries) {
			other := entries[end]
			if other.Category != m.Category || other.Message != m.Message || other.Trace != m.Trace || !maps.Equal(other.Data, m.Data) {
				break
			}
			end++
		}
		// Translate a copy only after grouping by the original diagnostic.
		m.Message = logCaption(messages, m.Message)
		if detail := m.Data["error"]; detail != "" {
			if translated := logCaption(messages, detail); translated != detail {
				m.Data = maps.Clone(m.Data)
				m.Data["error"] = translated
			}
		}
		text := m.ToString()
		if end > i+1 {
			text = "×" + strconv.Itoa(end-i) + "  " + text
		}
		rows = append(rows, logRow{logCategory(m.Category), text, m.Trace})
		i = end
	}
	return rows
}

func filterLogRows(rows []logRow, query string) []logRow {
	if query == "" {
		return rows
	}
	matches := rows[:0]
	for _, row := range rows {
		if strings.Contains(strings.ToLower(row.text), query) {
			matches = append(matches, row)
		}
	}
	return matches
}

func (b *StatusBar) renderLog(jump bool) {
	for _, btn := range b.doc.GetElementsByGroup("logLevels") {
		if btn.Attribute("data-level") == b.filter {
			b.doc.SetElementClassesWithoutApply(btn, "active")
		} else {
			b.doc.SetElementClassesWithoutApply(btn)
		}
		b.doc.ApplySubtreeStyles(btn)
	}
	rows := filterLogRows(logRows(b.entries[b.filter], b.collapse, b.uiMan.Host.Messages), b.query)
	list := b.logEntryTemplate.Parent.Value()
	for i, row := range rows {
		if len(list.Children) <= i+1 {
			b.doc.DuplicateElement(b.logEntryTemplate)
		}
		el := list.Children[i+1]
		el.InnerLabel().SetText(row.text)
		el.SetAttribute("data-trace", row.trace)
		b.doc.SetElementClassesWithoutApply(el, "logLine", row.category)
		b.doc.ApplySubtreeStyles(el)
		el.UI.Show()
	}
	for _, el := range list.Children[len(rows)+1:] {
		el.UI.Hide()
	}
	empty, _ := b.doc.GetElementById("emptyLog")
	empty.UI.SetVisibility(len(rows) == 0)
	if jump || b.autoScroll {
		b.scrollToEnd()
	}
}

func (b *StatusBar) scrollToEnd() {
	pnl := b.logEntryTemplate.Parent.Value().UIPanel
	b.uiMan.Host.RunAfterFrames(2, func() {
		if b.inPopup {
			pnl.SetScrollY(float32(pnl.MaxScroll().Y()))
		}
	})
}

func (b *StatusBar) copyLogs(*document.Element) {
	var lines []string
	for _, el := range b.logEntryTemplate.Parent.Value().Children[1:] {
		if el.UI.IsActive() {
			lines = append(lines, el.InnerLabel().Text())
		}
	}
	if len(lines) > 0 {
		b.uiMan.Host.Window.CopyToClipboard(strings.Join(lines, "\n"))
	}
}

func (b *StatusBar) clearLogs(*document.Element) {
	b.logGeneration.Add(1)
	b.logging.Clear()
	clear(b.entries)
	clear(b.logCounts)
	for _, level := range []string{"error", "warn", "info"} {
		count, _ := b.doc.GetElementById(level + "Count")
		count.InnerLabel().SetText("0")
		b.doc.SetElementClasses(count.Parent.Value(), "logCount")
	}
	b.doc.SetElementClasses(b.log)
	b.log.InnerLabel().SetText(b.uiMan.Host.Messages.Label("editor.noLogs", "No logs"))
	b.renderLog(true)
}

func (b *StatusBar) countLog(category string) {
	b.logCounts[category]++
	count, _ := b.doc.GetElementById(category + "Count")
	if b.logCounts[category] == 1 {
		b.doc.SetElementClasses(count.Parent.Value(), "logCount", category+"Status")
	}
	count.InnerLabel().SetText(strconv.Itoa(b.logCounts[category]))
}

func (b *StatusBar) openLogWindow(e *document.Element) {
	defer tracing.NewRegion("StatusBar.openLogWindow").End()
	if b.inPopup {
		return
	}
	b.inPopup = true
	b.logPopup.UI.Show()
	b.logEntryTemplate.UI.Hide()
	b.filter = e.Attribute("data-level")
	b.renderLog(true)
	b.outerInterface.BlurInterface()
}

func (b *StatusBar) closePopup(*document.Element) {
	defer tracing.NewRegion("StatusBar.closePopup").End()
	if !b.inPopup {
		return
	}
	b.logPopup.UI.Hide()
	b.outerInterface.FocusInterface()
	b.inPopup = false
}

func (b *StatusBar) rightClickLogEntry(e *document.Element) {
	defer tracing.NewRegion("StatusBar.rightClickLogEntry").End()
	if len(e.Children) == 0 {
		return
	}
	text := e.Children[0].UI.ToLabel().Text()
	options := []context_menu.ContextMenuOption{
		{
			Label: b.uiMan.Host.Messages.Label("editor.shared.logsCopy", "Copy to clipboard"),
			Call:  func() { b.uiMan.Host.Window.CopyToClipboard(text) },
		},
		{
			Label: b.uiMan.Host.Messages.Label("editor.shared.logsOpen", "Open log file"),
			Call: func() {
				path, err := logging.LogFilePath()
				if err != nil {
					slog.Error("failed to locate the log file path", "error", err)
					return
				}
				if err := filesystem.OpenFileInTextEditor(path); err != nil {
					slog.Error("failed to open the log file",
						"path", path, "error", err)
				}
			},
		},
	}
	if trace := e.Attribute("data-trace"); trace != "" {
		options = append(options, context_menu.ContextMenuOption{
			Label: b.uiMan.Host.Messages.Label("editor.shared.logsTrace", "Copy with stack trace"),
			Call:  func() { b.uiMan.Host.Window.CopyToClipboard(text + "\n" + trace) },
		})
	}
	pos := b.uiMan.Host.Window.Mouse.ScreenPosition()
	context_menu.Show(b.uiMan.Host, options, pos, func() {})
}
