// Command localize audits the editor catalogs. Run from the src directory.
package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"text/template/parse"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
	"kaijuengine.com/localization"
)

const content = "editor/editor_embedded_content/editor_content/"
const dir = content + "editor/locales/"

type reference struct {
	Key       string
	Source    string
	Line      int
	Kind      string
	English   json.RawMessage
	Arguments []string `json:",omitempty"`
}

var fields = regexp.MustCompile(`\{\{|\}\}|\{([A-Za-z_][A-Za-z0-9_]*)\}`)
var hasTranslation = regexp.MustCompile(`\{\{-?\s*t(?:f|p)?\s`)
var actions = regexp.MustCompile("(?s){{.*?}}")

// Every editor template is checked for tooltip and accessibility prose.
// Check body and placeholder text too where there are no code samples,
// technical units or editable values that should stay literal.
func checkTemplate(source, body string) error {
	path, ok := strings.CutPrefix(source, content+"editor/ui/")
	if !ok {
		return nil
	}
	checkBody := false
	switch path {
	case "overlay/new_project_overlay.go.html", "overlay/input_prompt.go.html",
		"overlay/confirm_prompt.go.html", "overlay/file_browser.go.html",
		"overlay/action_palette.go.html", "overlay/always_package.go.html",
		"overlay/audio_monitor.go.html", "overlay/build.go.html",
		"overlay/content_selector_overlay.go.html", "overlay/create_entity_data.go.html",
		"overlay/folder_settings.go.html", "overlay/reference_viewer.go.html",
		"overlay/table_of_contents.go.html", "overlay/texture_preview.go.html",
		"global/menu_bar.go.html", "global/status_bar.go.html",
		"workspace/stage_workspace_hierarchy.go.html", "workspace/stage_workspace.go.html",
		"workspace/stage_workspace_content.go.html", "workspace/stage_navigation.go.html":
		checkBody = true
	}
	tokens := html.NewTokenizer(strings.NewReader(actions.ReplaceAllString(body, "")))
	inStyle := false
	check := func(s string) error {
		s = strings.TrimSpace(s)
		if s != "Kaiju Engine" && strings.IndexFunc(s, unicode.IsLetter) >= 0 {
			return fmt.Errorf("%s: untranslated text %q", source, s)
		}
		return nil
	}
	for {
		switch tokens.Next() {
		case html.ErrorToken:
			if tokens.Err() == io.EOF {
				return nil
			}
			return tokens.Err()
		case html.StartTagToken, html.SelfClosingTagToken:
			token := tokens.Token()
			inStyle = token.Data == "style"
			for _, a := range token.Attr {
				switch a.Key {
				case "title", "aria-label", "data-help", "placeholder", "alt":
					if (a.Key == "placeholder" || a.Key == "alt") && !checkBody {
						continue
					}
					// Keyboard chords, product names and axis letters are stable.
					if a.Key == "title" {
						switch strings.TrimSpace(a.Val) {
						case "Shift + Space", "Motion FX", "X", "Y", "Z":
							continue
						}
					}
					if err := check(a.Val); err != nil {
						return err
					}
				}
			}
		case html.EndTagToken:
			inStyle = false
		case html.TextToken:
			if checkBody && !inStyle {
				if err := check(string(tokens.Text())); err != nil {
					return err
				}
			}
		}
	}
}

// literalArgs extracts keys only when the complete argument map is present
// at the call site. A computed key or shared map requires a runtime test.
func literalArgs(call *ast.CallExpr, method string) []string {
	index := 1
	switch method {
	case "Format":
	case "Plural", "FormatLabel":
		index = 2
	default:
		return nil
	}
	if len(call.Args) <= index {
		return nil
	}
	values, ok := call.Args[index].(*ast.CompositeLit)
	if !ok {
		return nil
	}
	names := make([]string, 0, len(values.Elts))
	for _, elem := range values.Elts {
		item, ok := elem.(*ast.KeyValueExpr)
		if !ok {
			return nil
		}
		key, ok := item.Key.(*ast.BasicLit)
		if !ok || key.Kind != token.STRING {
			return nil
		}
		name, _ := strconv.Unquote(key.Value)
		names = append(names, name)
	}
	return names
}

func extract() ([]reference, error) {
	var refs []reference
	err := filepath.WalkDir("editor", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		source := filepath.ToSlash(path)
		if strings.HasSuffix(path, ".go") {
			set := token.NewFileSet()
			f, err := parser.ParseFile(set, path, nil, 0)
			if err != nil {
				return err
			}
			var dynamic error
			ast.Inspect(f, func(n ast.Node) bool {
				// Motion lessons and Material Studio help store the key and
				// English fallback as the last two fields of a record.
				if row, ok := n.(*ast.CompositeLit); ok && len(row.Elts) >= 2 {
					key, isKey := row.Elts[len(row.Elts)-2].(*ast.BasicLit)
					fallback, isText := row.Elts[len(row.Elts)-1].(*ast.BasicLit)
					if isKey && isText && key.Kind == token.STRING && fallback.Kind == token.STRING {
						k, _ := strconv.Unquote(key.Value)
						if strings.HasPrefix(k, "editor.motion.") || strings.HasPrefix(k, "editor.material.help.") {
							refs = append(refs, reference{k, source, set.Position(key.Pos()).Line, "Label", nil, nil})
						}
					}
				}
				call, ok := n.(*ast.CallExpr)
				if !ok || len(call.Args) == 0 {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				switch sel.Sel.Name {
				case "Text", "Label", "Format", "FormatLabel", "Plural":
				default:
					return true
				}
				lit, ok := call.Args[0].(*ast.BasicLit)
				if !ok {
					if receiver, isField := sel.X.(*ast.SelectorExpr); isField && receiver.Sel.Name == "Messages" {
						dynamic = fmt.Errorf("%s:%d: expected a literal message key", source, set.Position(call.Pos()).Line)
					}
					return true
				}
				k, _ := strconv.Unquote(lit.Value)
				if strings.HasPrefix(k, "editor.") {
					refs = append(refs, reference{k, source, set.Position(lit.Pos()).Line, sel.Sel.Name, nil, literalArgs(call, sel.Sel.Name)})
				}
				return true
			})
			if dynamic != nil {
				return dynamic
			}
		} else if strings.HasSuffix(path, ".go.html") {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			body := string(data)
			if err := checkTemplate(source, body); err != nil {
				return err
			}
			if !hasTranslation.MatchString(body) {
				return nil
			}
			tree := parse.New(source)
			tree.Mode = parse.SkipFuncCheck
			trees := map[string]*parse.Tree{}
			if _, err := tree.Parse(body, "", "", trees); err != nil {
				return err
			}
			for _, t := range trees {
				if err := walk(t.Root, func(cmd *parse.CommandNode) error {
					if len(cmd.Args) < 2 {
						return nil
					}
					ident, ok := cmd.Args[0].(*parse.IdentifierNode)
					if !ok {
						return nil
					}
					switch ident.Ident {
					case "t", "tf", "tp":
					default:
						return nil
					}
					key, ok := cmd.Args[1].(*parse.StringNode)
					line := 1 + strings.Count(body[:cmd.Position()], "\n")
					if !ok {
						return fmt.Errorf("%s:%d: expected a literal message key", source, line)
					}
					refs = append(refs, reference{key.Text, source, line, ident.Ident, nil, nil})
					return nil
				}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	slices.SortFunc(refs, func(a, b reference) int {
		if a.Source != b.Source {
			return strings.Compare(a.Source, b.Source)
		}
		if a.Line != b.Line {
			return a.Line - b.Line
		}
		return strings.Compare(a.Key, b.Key)
	})
	if err != nil {
		return nil, err
	}
	base, err := catalog("en.json")
	if err != nil {
		return nil, err
	}
	for i, r := range refs {
		raw, ok := base.Messages[r.Key]
		if !ok {
			return nil, fmt.Errorf("%s:%d: unknown message %s", r.Source, r.Line, r.Key)
		}
		numbered := r.Kind == "Plural" || r.Kind == "tp"
		if numbered != (raw[0] == '{') {
			return nil, fmt.Errorf("%s:%d: wrong plural usage for %s", r.Source, r.Line, r.Key)
		}
		var args []string
		if numbered {
			args = append(args, "count")
		}
		stringsIn(raw, func(s string) string {
			for _, m := range fields.FindAllStringSubmatch(s, -1) {
				if m[1] != "" {
					args = append(args, m[1])
				}
			}
			return s
		})
		slices.Sort(args)
		refs[i].English = raw
		refs[i].Arguments = slices.Compact(args)
		if r.Arguments != nil {
			for _, name := range refs[i].Arguments {
				if numbered && name == "count" {
					continue
				}
				if !slices.Contains(r.Arguments, name) {
					return nil, fmt.Errorf("%s:%d: missing argument %q for %s", r.Source, r.Line, name, r.Key)
				}
			}
		}
		if len(args) > 0 && (r.Kind == "Text" || r.Kind == "Label" || r.Kind == "t") {
			return nil, fmt.Errorf("%s:%d: arguments required for %s", r.Source, r.Line, r.Key)
		}
	}
	return refs, nil
}

func walk(n parse.Node, visit func(*parse.CommandNode) error) error {
	var children []parse.Node
	switch v := n.(type) {
	case *parse.ListNode:
		if v != nil {
			children = v.Nodes
		}
	case *parse.ActionNode:
		children = []parse.Node{v.Pipe}
	case *parse.PipeNode:
		if v != nil {
			for _, cmd := range v.Cmds {
				children = append(children, cmd)
			}
		}
	case *parse.CommandNode:
		if err := visit(v); err != nil {
			return err
		}
		children = v.Args
	case *parse.RangeNode:
		children = []parse.Node{v.Pipe, v.List, v.ElseList}
	case *parse.IfNode:
		children = []parse.Node{v.Pipe, v.List, v.ElseList}
	case *parse.WithNode:
		children = []parse.Node{v.Pipe, v.List, v.ElseList}
	case *parse.TemplateNode:
		children = []parse.Node{v.Pipe}
	}
	for _, c := range children {
		if err := walk(c, visit); err != nil {
			return err
		}
	}
	return nil
}
func catalog(file string) (localization.Catalog, error) {
	var c localization.Catalog
	data, err := os.ReadFile(dir + file)
	if err != nil {
		return c, err
	}
	return c, localization.Decode(data, &c)
}

func stringsIn(raw json.RawMessage, fn func(string) string) json.RawMessage {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		b, _ := json.Marshal(fn(text))
		return b
	}
	var forms map[string]string
	json.Unmarshal(raw, &forms)
	for k, v := range forms {
		forms[k] = fn(v)
	}
	b, _ := json.Marshal(forms)
	return b
}

func checkFonts(chars map[rune]bool) error {
	faces, err := filepath.Glob(content + "fonts/OpenSans-*.bin")
	if err != nil {
		return err
	}
	if len(faces) == 0 {
		return fmt.Errorf("missing Open Sans metrics")
	}
	for _, face := range append(faces, content+"fonts/JetBrainsMono-Regular.bin") {
		data, err := os.ReadFile(face)
		if err != nil {
			return err
		}
		if len(data) < 36 {
			return fmt.Errorf("short metrics %s", face)
		}
		count := int(binary.LittleEndian.Uint32(data))
		if count > (len(data)-36)/40 {
			return fmt.Errorf("truncated metrics %s", face)
		}
		glyphs := map[rune]bool{}
		for i := range count {
			glyphs[rune(binary.LittleEndian.Uint32(data[36+i*40:]))] = true
		}
		for r := range chars {
			if !glyphs[r] && r != '\n' && r != '\t' {
				return fmt.Errorf("%s lacks %q (%U)", face, r, r)
			}
		}
	}
	return nil
}

func run(action string) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if action == "extract" {
		refs, err := extract()
		if err != nil {
			return err
		}
		return enc.Encode(refs)
	}
	m, err := localization.Load(os.DirFS("."), dir+"manifest.json")
	if err != nil {
		return err
	}
	base, err := catalog("en.json")
	if err != nil {
		return err
	}
	if action == "pseudo" {
		for key, raw := range base.Messages {
			base.Messages[key] = stringsIn(raw, func(s string) string {
				return "[Á " + s + " " + strings.Repeat("é", 1+utf8.RuneCountInString(s)/3) + "]"
			})
		}
		return enc.Encode(base)
	}
	if action != "check" {
		return fmt.Errorf("use extract, check or pseudo")
	}
	refs, err := extract()
	if err != nil {
		return err
	}
	used := map[string]bool{}
	for _, ref := range refs {
		if _, ok := base.Messages[ref.Key]; !ok {
			return fmt.Errorf("%s:%d: missing %s", ref.Source, ref.Line, ref.Key)
		}
		used[ref.Key] = true
	}
	chars := map[rune]bool{}
	for _, r := range "São João Niño Français Straße Città ¿¡«»“”‘’…·\u00a0" {
		chars[r] = true
	}
	for _, l := range m.Languages() {
		for _, r := range l.Name {
			chars[r] = true
		}
		c, err := catalog(l.File)
		if err != nil {
			return err
		}
		for k := range base.Messages {
			raw, ok := c.Messages[k]
			if !ok {
				if strings.Contains(l.Tag, "-") && l.Tag != "pt-BR" {
					continue
				}
				return fmt.Errorf("%s missing %s", l.Tag, k)
			}
			stringsIn(raw, func(s string) string {
				for _, r := range s {
					chars[r] = true
				}
				return s
			})
		}
	}
	if err := checkFonts(chars); err != nil {
		return err
	}
	var unused []string
	for key := range base.Messages {
		if !used[key] {
			unused = append(unused, key)
		}
	}
	slices.Sort(unused)
	for _, key := range unused {
		fmt.Fprintln(os.Stderr, "unused:", key)
	}
	fmt.Printf("%d languages, %d messages, %d references, %d glyphs\n", len(m.Languages()), len(base.Messages), len(refs), len(chars))
	return nil
}
func main() {
	action := "check"
	if len(os.Args) == 2 {
		action = os.Args[1]
	} else if len(os.Args) > 2 {
		action = "?"
	}
	if err := run(action); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
