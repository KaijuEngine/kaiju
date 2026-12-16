// Package sdkdoc indexes the public Go declarations in a project's game SDK.
// It never loads a game package or runs a tool from the selected checkout.
package sdkdoc

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"go/ast"
	"go/build"
	"go/format"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Symbol struct {
	Name       string   `json:"symbol"`
	ImportPath string   `json:"importPath"`
	Kind       string   `json:"kind"`
	Signature  string   `json:"signature"`
	Doc        string   `json:"doc,omitempty"`
	File       string   `json:"file"`
	Line       int      `json:"line"`
	Members    []string `json:"members,omitempty"`
}

type entry struct {
	Symbol
	key, text string
}

type Index struct {
	entries []entry
	byName  map[string][]int
	aliases map[string]string
}

type source struct {
	name     string
	size     int64
	modified time.Time
}

// Cache belongs to one serialized automation session. A managed root is
// content-addressed. Mutable SDKs must also match the current source manifest.
type Cache struct {
	root, version string
	files         []source
	index         *Index
}

func (c *Cache) Load(ctx context.Context, root, version string) (*Index, error) {
	same := c.index != nil && c.root == root && c.version == version
	if same && version != "" {
		return c.index, nil
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	var files []source
	err = fs.WalkDir(dir.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		base := d.Name()
		if name == "." {
			return nil
		}
		if d.IsDir() {
			if name == "editor" || strings.HasPrefix(base, ".") || strings.HasPrefix(base, "_") || base == "vendor" || base == "testdata" || base == "internal" {
				return fs.SkipDir
			}
			if _, err := dir.Stat(filepath.FromSlash(name + "/go.mod")); err == nil {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		files = append(files, source{name, info.Size(), info.ModTime()})
		return nil
	})
	if err != nil {
		return nil, err
	}
	if same && slices.Equal(c.files, files) {
		return c.index, nil
	}
	// Match the default desktop game build, regardless of the editor's tags.
	target := build.Default
	target.CgoEnabled = false
	target.BuildTags = []string{"debug"}
	target.OpenFile = func(name string) (io.ReadCloser, error) { return dir.Open(name) }
	idx := &Index{aliases: map[string]string{}}
	for _, file := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name := filepath.FromSlash(file.name)
		ok, err := target.MatchFile(filepath.Dir(name), filepath.Base(name))
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		data, err := dir.ReadFile(name)
		if err != nil {
			return nil, err
		}
		if err = idx.parse(file.name, data); err != nil {
			return nil, err
		}
	}
	slices.SortFunc(idx.entries, func(a, b entry) int {
		return cmp.Or(cmp.Compare(a.ImportPath, b.ImportPath), cmp.Compare(a.Name, b.Name))
	})
	members := map[string][]string{}
	idx.byName = make(map[string][]int, len(idx.entries)*3)
	for i, s := range idx.entries {
		for _, key := range []string{s.Name, s.key, s.ImportPath + "." + s.key} {
			idx.byName[key] = append(idx.byName[key], i)
		}
		if s.Kind == "field" || s.Kind == "method" {
			owner := s.ImportPath + "." + s.key[:strings.LastIndexByte(s.key, '.')]
			members[owner] = append(members[owner], s.Name)
		}
	}
	for i := range idx.entries {
		s := &idx.entries[i]
		if s.Kind == "type" {
			owner := s.ImportPath + "." + s.key
			s.Members = members[cmp.Or(idx.aliases[owner], owner)]
		}
	}
	*c = Cache{root, version, files, idx}
	return idx, nil
}

func baseName(x ast.Expr) string {
	switch v := x.(type) {
	case *ast.Ident:
		return v.Name
	case *ast.SelectorExpr:
		return v.Sel.Name
	case *ast.StarExpr:
		return baseName(v.X)
	case *ast.IndexExpr:
		return baseName(v.X)
	case *ast.IndexListExpr:
		return baseName(v.X)
	case *ast.ParenExpr:
		return baseName(v.X)
	}
	return ""
}

func (idx *Index) parse(filename string, data []byte) error {
	set := token.NewFileSet()
	file, err := parser.ParseFile(set, filename, data, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return err
	}
	if file.Name.Name == "main" {
		return nil
	}
	pkg := path.Join("kaijuengine.com", path.Dir(filename))
	prefix := file.Name.Name + "."
	imports := map[string]string{}
	for _, spec := range file.Imports {
		p, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		name := path.Base(p)
		if spec.Name != nil {
			name = spec.Name.Name
		}
		imports[name] = p
	}
	printNode := func(n any) string {
		var buf bytes.Buffer
		if err := format.Node(&buf, set, n); err != nil {
			return ""
		}
		return buf.String()
	}
	add := func(name, kind, sig, doc string, pos token.Pos) {
		symbol := Symbol{Name: prefix + name, ImportPath: pkg, Kind: kind, Signature: sig, Doc: strings.TrimSpace(doc), File: filename, Line: set.PositionFor(pos, false).Line}
		idx.entries = append(idx.entries, entry{symbol, name, strings.ToLower(sig + " " + doc)})
	}
	// Strip private fields and record individual member documentation before
	// formatting the public type declaration.
	addType := func(s *ast.TypeSpec, d *ast.GenDecl) {
		if !s.Name.IsExported() {
			return
		}
		name := s.Name.Name
		doc := cmp.Or(s.Doc.Text(), d.Doc.Text(), s.Comment.Text())
		s.Doc, s.Comment = nil, nil
		var fields *ast.FieldList
		kind := "field"
		switch t := s.Type.(type) {
		case *ast.StructType:
			fields = t.Fields
		case *ast.InterfaceType:
			fields = t.Methods
			kind = "method"
		}
		if s.Assign.IsValid() {
			if target := baseName(s.Type); target != "" {
				owner := pkg
				if sel, ok := s.Type.(*ast.SelectorExpr); ok {
					if id, ok := sel.X.(*ast.Ident); ok {
						owner = imports[id.Name]
					}
				}
				idx.aliases[pkg+"."+name] = owner + "." + target
			}
		}
		if fields != nil {
			public := []*ast.Field{}
			for _, f := range fields.List {
				if len(f.Names) == 0 {
					if kind == "method" || ast.IsExported(baseName(f.Type)) {
						public = append(public, f)
						if kind == "field" {
							add(name+"."+baseName(f.Type), kind, printNode(f.Type), cmp.Or(f.Doc.Text(), f.Comment.Text()), f.Pos())
						}
					}
					continue
				}
				f.Names = slices.DeleteFunc(f.Names, func(n *ast.Ident) bool { return !n.IsExported() })
				if len(f.Names) == 0 {
					continue
				}
				public = append(public, f)
				for _, n := range f.Names {
					sig := n.Name + " " + printNode(f.Type)
					if kind == "method" {
						sig = n.Name + strings.TrimPrefix(printNode(f.Type), "func")
					}
					add(name+"."+n.Name, kind, sig, cmp.Or(f.Doc.Text(), f.Comment.Text()), n.Pos())
				}
				f.Doc, f.Comment = nil, nil
			}
			fields.List = public
		}
		add(name, "type", "type "+printNode(s), doc, s.Pos())
	}
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if !d.Name.IsExported() {
				continue
			}
			name, kind := d.Name.Name, "func"
			if d.Recv != nil {
				recv := baseName(d.Recv.List[0].Type)
				if !ast.IsExported(recv) {
					continue
				}
				name, kind = recv+"."+name, "method"
			}
			doc := d.Doc.Text()
			d.Body = nil
			d.Doc = nil
			add(name, kind, printNode(d), doc, d.Pos())
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					addType(s, d)
				case *ast.ValueSpec:
					for i, n := range s.Names {
						if !n.IsExported() {
							continue
						}
						sig := d.Tok.String() + " " + n.Name
						if s.Type != nil {
							sig += " " + printNode(s.Type)
						}
						if d.Tok == token.CONST && i < len(s.Values) {
							sig += " = " + printNode(s.Values[i])
						}
						add(n.Name, d.Tok.String(), sig, cmp.Or(s.Doc.Text(), d.Doc.Text(), s.Comment.Text()), n.Pos())
					}
				}
			}
		}
	}
	return nil
}

func (idx *Index) Describe(name string) (Symbol, error) {
	matches := idx.byName[name]
	// Resolve members of aliases such as matrix.Vec3 and rendering.Vertex
	// to their original declarations, preserving generic type parameters.
	if len(matches) == 0 {
		if dot := strings.LastIndexByte(name, '.'); dot > 0 {
			if owners := idx.byName[name[:dot]]; len(owners) == 1 {
				owner := idx.entries[owners[0]]
				if target := idx.aliases[owner.ImportPath+"."+owner.key]; target != "" {
					matches = idx.byName[target+name[dot:]]
				}
			}
		}
	}
	if len(matches) == 1 {
		return idx.entries[matches[0]].Symbol, nil
	}
	if len(matches) > 1 {
		return Symbol{}, fmt.Errorf("ambiguous SDK symbol %q, qualify with import path (%s or %s)", name, idx.entries[matches[0]].ImportPath, idx.entries[matches[1]].ImportPath)
	}
	return Symbol{}, fmt.Errorf("unknown SDK symbol %q, try sdk.search", name)
}

type Hit struct {
	Name       string `json:"symbol"`
	ImportPath string `json:"importPath"`
	Kind       string `json:"kind"`
	Signature  string `json:"signature"`
}

func (idx *Index) Search(query string, limit int) ([]Hit, int) {
	type result struct{ score, index int }
	query = strings.ToLower(query)
	terms := strings.Fields(query)
	joined := "." + strings.Join(terms, "")
	var matches []result
	for i, e := range idx.entries {
		name := strings.ToLower(e.Name)
		path := strings.ToLower(e.ImportPath)
		score := 0
		for _, term := range terms {
			switch {
			case path+"."+strings.ToLower(e.key) == term || name == term || strings.HasSuffix(name, "."+term):
				score += 100
			case strings.Contains(name, term):
				score += 20
			case strings.Contains(path, term):
				score += 5
			case strings.Contains(e.text, term):
				score++
			default:
				score = 0
			}
			if score == 0 {
				break
			}
		}
		if score > 0 {
			if strings.HasSuffix(name, joined) {
				score += 200
			}
			matches = append(matches, result{score, i})
		}
	}
	slices.SortStableFunc(matches, func(a, b result) int { return cmp.Compare(b.score, a.score) })
	hits := []Hit{}
	for _, m := range matches[:min(limit, len(matches))] {
		s := idx.entries[m.index].Symbol
		sig, _, multi := strings.Cut(s.Signature, "\n")
		if multi {
			sig += " …"
		}
		hits = append(hits, Hit{s.Name, s.ImportPath, s.Kind, sig})
	}
	return hits, len(matches)
}
