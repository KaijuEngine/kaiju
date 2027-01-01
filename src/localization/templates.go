package localization

import "html/template"

// TemplateFuncs binds one catalog to one template. Returning ordinary strings
// keeps html/template's contextual escaping for both attributes and body text.
func (m *Messages) TemplateFuncs() template.FuncMap {
	return template.FuncMap{
		"t": func(key string, fallback ...string) string {
			if len(fallback) > 0 {
				return m.Label(key, fallback[0])
			}
			return m.Text(key)
		},
		"tf": m.Format,
		"tp": func(key string, n int, args ...Args) string {
			if len(args) > 0 {
				return m.Plural(key, n, args[0])
			}
			return m.Plural(key, n, nil)
		},
	}
}
