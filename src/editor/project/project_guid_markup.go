package project

import (
	"bytes"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

// Match entire attributes, including unrelated quoted values, so a snippet of
// HTML inside a title or a template expression cannot become a second match.
var guidAttribute = regexp.MustCompile(`(?is)([^\s=<>]+)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
var guidCSS = regexp.MustCompile(`(?is)/\*.*?\*/|\burl\(\s*(?:"([^"]*)"|'([^']*)'|([^\s)]+))\s*\)|@import\s+(?:"([^"]*)"|'([^']*)')|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'`)

func (c ContentGuidChange) rewriteURLs(data []byte, attributes bool) []byte {
	pattern := guidCSS
	first := 2
	if attributes {
		pattern = guidAttribute
		first = 4
	}
	var out bytes.Buffer
	start := 0
	for _, match := range pattern.FindAllSubmatchIndex(data, -1) {
		for j := first; j < len(match); j += 2 {
			a, b := match[j], match[j+1]
			if a < 0 {
				continue
			}
			value := data[a:b]
			next := value
			if attributes && strings.EqualFold(string(data[match[2]:match[3]]), "style") {
				next = c.rewriteURLs(value, false)
			} else {
				if attributes {
					switch strings.ToLower(string(data[match[2]:match[3]])) {
					case "src", "href", "poster", "background":
					default:
						continue
					}
				}
				if string(value) == c.From {
					next = []byte(c.To)
				} else if !attributes && bytes.HasPrefix(value, []byte(c.From+"#")) {
					next = []byte(c.To + string(value[len(c.From):]))
				}
			}
			if !bytes.Equal(next, value) {
				out.Write(data[start:a])
				out.Write(next)
				start = b
			}
		}
	}
	if start == 0 {
		return data
	}
	out.Write(data[start:])
	return out.Bytes()
}

func (c ContentGuidChange) rewriteMarkup(data []byte, isHTML bool) []byte {
	if !isHTML {
		return c.rewriteURLs(data, false)
	}
	// Keep source formatting, Go template directives and text nodes verbatim.
	z := html.NewTokenizer(bytes.NewReader(data))
	var out bytes.Buffer
	inStyle := false
	for {
		kind := z.Next()
		raw := z.Raw()
		switch kind {
		case html.ErrorToken:
			out.Write(raw)
			return out.Bytes()
		case html.StartTagToken, html.SelfClosingTagToken:
			raw = c.rewriteURLs(raw, true)
			out.Write(raw)
			name, _ := z.TagName()
			inStyle = string(name) == "style"
			continue
		case html.EndTagToken:
			inStyle = false
		case html.TextToken:
			if inStyle {
				raw = c.rewriteURLs(raw, false)
			}
		}
		out.Write(raw)
	}
}
