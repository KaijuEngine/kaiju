/******************************************************************************/
/* editor_logging.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor_logging

import (
	"strings"
	"sync"
	"time"
	"weak"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/logging"
	"kaijuengine.com/platform/profiler/tracing"
)

type Logging struct {
	all       []Message
	infoEvtId logging.EventId
	warnEvtId logging.EventId
	errEvtId  logging.EventId
	OnNewLog  func(msg Message)
	mutex     sync.Mutex
}

type Message struct {
	Time     string
	Message  string
	Trace    string
	Data     map[string]string
	Category string
}

func (m *Message) ToString() string {
	defer tracing.NewRegion("Message.ToString").End()
	endLen := len(m.Time) + 1 + len(m.Message)
	for k, v := range m.Data {
		endLen += 1 + len(k) + 1 + len(v)
	}
	sb := strings.Builder{}
	sb.Grow(endLen)
	sb.WriteString(m.Time)
	sb.WriteRune(' ')
	sb.WriteString(m.Message)
	for k, v := range m.Data {
		sb.WriteRune(' ')
		sb.WriteString(k)
		sb.WriteRune('=')
		sb.WriteString(v)
	}
	return sb.String()
}

func (l *Logging) Initialize(host *engine.Host, logStream *logging.LogStream) {
	defer tracing.NewRegion("Logging.Initialize").End()
	wl := weak.Make(l)
	l.infoEvtId = logStream.OnInfo.Add(func(msg string) {
		ll := wl.Value()
		if ll != nil {
			ll.add(msg, nil)
		}
	})
	l.warnEvtId = logStream.OnWarn.Add(func(msg string, trace []string) {
		ll := wl.Value()
		if ll != nil {
			ll.add(msg, trace)
		}
	})
	l.errEvtId = logStream.OnError.Add(func(msg string, trace []string) {
		ll := wl.Value()
		if ll != nil {
			ll.add(msg, trace)
		}
	})
	host.OnClose.Add(func() {
		logStream.OnInfo.Remove(l.infoEvtId)
		logStream.OnWarn.Remove(l.warnEvtId)
		logStream.OnError.Remove(l.errEvtId)
	})
}

func (l *Logging) Clear() {
	l.mutex.Lock()
	l.all = nil
	l.mutex.Unlock()
}

func (l *Logging) All() []Message      { return l.all }
func (l *Logging) Infos() []Message    { return l.filter("info") }
func (l *Logging) Warnings() []Message { return l.filter("warn") }
func (l *Logging) Errors() []Message   { return l.filter("error") }

// Bind replays startup messages and installs the same handler for new ones.
// Like OnNewLog, the handler runs under the log lock and must only queue work.
func (l *Logging) Bind(handler func(Message)) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	l.OnNewLog = handler
	for _, msg := range l.all {
		handler(msg)
	}
}

func (l *Logging) add(msg string, trace []string) {
	defer tracing.NewRegion("Logging.add").End()
	l.mutex.Lock()
	defer l.mutex.Unlock()
	m := newVisibleMessage(msg, trace)
	l.all = append(l.all, m)
	if l.OnNewLog != nil {
		l.OnNewLog(m)
	}
}

func (l *Logging) filter(typeName string) []Message {
	defer tracing.NewRegion("Logging.filter").End()
	res := make([]Message, 0, len(l.all))
	for i := range l.all {
		if l.all[i].Category == typeName {
			res = append(res, l.all[i])
		}
	}
	return res
}

func newVisibleMessage(msg string, trace []string) Message {
	defer tracing.NewRegion("editor_logging.newVisibleMessage").End()
	mapping := logging.ToMap(msg)
	t, _ := time.Parse(time.RFC3339, mapping["time"])
	message := mapping["msg"]
	cat := strings.ToLower(mapping["level"])
	delete(mapping, "time")
	delete(mapping, "msg")
	delete(mapping, "level")
	return Message{
		Time:     t.Format(time.StampMilli),
		Message:  message,
		Trace:    strings.Join(trace, "\n"),
		Data:     mapping,
		Category: cat,
	}
}
