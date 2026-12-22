// Package svg reads self-contained, static SVG assets. It preserves the
// authored XML, including drawing features that Kaiju does not interpret.
package svg

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"

	"kaijuengine.com/engine/ui/markup/css/syntax"
)

// MaxSourceBytes is also the read limit for importers before parsing.
const MaxSourceBytes = 16 << 20

// Document owns a validated snapshot. A renderer can interpret the drawing
// commands later without requiring importers to rewrite the source.
type Document struct {
	source   []byte
	metadata Metadata
}

// Source returns a copy of the original bytes, including any UTF-8 BOM.
func (d *Document) Source() []byte { return bytes.Clone(d.source) }

func (d *Document) Metadata() Metadata { return d.metadata }

// Parse validates the input with Inspect and keeps a private copy of the source.
func Parse(source []byte) (*Document, error) {
	meta, err := Inspect(source)
	if err != nil {
		return nil, err
	}
	return &Document{source: bytes.Clone(source), metadata: meta}, nil
}

// Inspect validates the entire XML document and returns its root metadata
// without retaining the source. It enforces the static resource policy but
// does not resolve references, evaluate styles or validate path geometry.
func Inspect(source []byte) (Metadata, error) {
	if len(source) > MaxSourceBytes {
		return Metadata{}, errors.New("SVG exceeds 16 MiB")
	}
	r := xml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(source, []byte("\xef\xbb\xbf"))))
	var meta Metadata
	if err := readDocument(r, &meta); err != nil {
		line, column := r.InputPos()
		return Metadata{}, fmt.Errorf("SVG at %d:%d: %w", line, column, err)
	}
	return meta, nil
}

func readDocument(r *xml.Decoder, meta *Metadata) error {
	var depth, elements int
	var inStyle bool
	var style strings.Builder
	for {
		start := r.InputOffset()
		t, err := r.Token()
		if err == io.EOF {
			if elements == 0 {
				return errors.New("missing <svg> root")
			}
			return nil
		}
		if err != nil {
			return err
		}
		switch v := t.(type) {
		case xml.StartElement:
			if inStyle {
				return errors.New("markup inside <style>")
			}
			if depth == 0 {
				if elements != 0 || v.Name.Local != "svg" || (v.Name.Space != "" && v.Name.Space != "http://www.w3.org/2000/svg") {
					return errors.New("expected a single <svg> root")
				}
				if err := meta.read(v.Attr); err != nil {
					return err
				}
			}
			depth++
			elements++
			if depth > 256 || elements > 250000 || len(v.Attr) > 1024 {
				return errors.New("document exceeds SVG structure limits")
			}
			switch strings.ToLower(v.Name.Local) {
			case "script", "foreignobject", "iframe", "embed", "object", "audio", "video",
				"animate", "animatecolor", "animatemotion", "animatetransform", "set", "discard", "handler", "listener":
				return fmt.Errorf("unsupported active element <%s>", v.Name.Local)
			case "style":
				inStyle = true
			}
			if err := checkAttributes(v.Attr); err != nil {
				return fmt.Errorf("<%s>: %w", v.Name.Local, err)
			}
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(v)) != 0 {
				return errors.New("unexpected text outside <svg>")
			}
			if inStyle {
				// XML comments and CDATA boundaries can split a CSS token.
				style.Write(v)
			}
		case xml.EndElement:
			depth--
			if inStyle {
				if err := checkStyle(style.String()); err != nil {
					return fmt.Errorf("<style>: %w", err)
				}
				inStyle = false
				style.Reset()
			}
		case xml.Directive:
			return errors.New("XML directives are unsupported")
		case xml.ProcInst:
			if start != 0 || v.Target != "xml" {
				return errors.New("XML processing instructions are unsupported")
			}
		}
	}
}

func checkAttributes(attrs []xml.Attr) error {
	seen := make(map[xml.Name]bool, len(attrs))
	for _, a := range attrs {
		if seen[a.Name] {
			return fmt.Errorf("duplicate attribute %s", a.Name.Local)
		}
		seen[a.Name] = true
		if a.Name.Space == "xmlns" || a.Name.Local == "xmlns" {
			continue
		}
		name := strings.ToLower(a.Name.Local)
		switch {
		case strings.HasPrefix(name, "on"), name == "base", name == "src", name == "srcset":
			return fmt.Errorf("unsupported attribute %s", a.Name.Local)
		case name == "href":
			if !fragment(strings.TrimSpace(a.Value)) {
				return errors.New("href must reference a local #fragment")
			}
		case name == "style" || strings.Contains(a.Value, "("):
			if err := checkStyle(a.Value); err != nil {
				return fmt.Errorf("%s: %w", a.Name.Local, err)
			}
		}
	}
	return nil
}

func fragment(s string) bool { return len(s) > 1 && s[0] == '#' }

// Tokenize rather than matching substrings. CSS permits escapes in function
// names and more than one resource reference in a declaration.
func checkStyle(source string) error {
	lexer := syntax.NewTokenizer(source)
	for {
		t := lexer.Next()
		if len(lexer.Diagnostics) != 0 {
			return errors.New(lexer.Diagnostics[0].Message)
		}
		switch t.Kind {
		case syntax.EOF:
			return nil
		case syntax.AtKeyword:
			return fmt.Errorf("unsupported CSS rule @%s", t.Text)
		case syntax.Ident:
			name := strings.ToLower(t.Text)
			if name == "animation" || strings.HasPrefix(name, "animation-") {
				return errors.New("CSS animation is unsupported")
			}
		case syntax.URL:
			if !fragment(t.Text) {
				return errors.New("url() must reference a local #fragment")
			}
		case syntax.Function:
			switch strings.ToLower(t.Text) {
			case "url":
				// Quoted URLs are function, string and closing parenthesis tokens.
				value := nextSignificant(lexer)
				if value.Kind != syntax.String || !fragment(value.Text) || nextSignificant(lexer).Kind != syntax.RightParen {
					return errors.New("url() must reference a local #fragment")
				}
			case "image", "image-set", "-webkit-image-set", "src", "expression":
				return fmt.Errorf("unsupported CSS function %s", t.Text)
			}
		}
	}
}

func nextSignificant(lexer *syntax.Tokenizer) syntax.Token {
	for {
		t := lexer.Next()
		if t.Kind != syntax.Whitespace && t.Kind != syntax.Comment {
			return t
		}
	}
}
