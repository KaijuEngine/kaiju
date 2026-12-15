/******************************************************************************/
/* html.go                                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package markup

import (
	"fmt"
	"path"
	"regexp"
	"strings"
	"weak"

	"kaijuengine.com/build"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

var (
	htmlIncludeTagRE = regexp.MustCompile(`(?is)<kaiju-include\b([^>]*)>\s*</kaiju-include>|<kaiju-include\b([^>]*)/>`)
	htmlIncludeSrcRE = regexp.MustCompile(`(?is)\bsrc\s*=\s*"([^"]+)"|\bsrc\s*=\s*'([^']+)'`)
)

// InspectDocument lets integration tests observe independently managed overlays
// without changing their input handling. Set only during test startup.
var InspectDocument func(path string, doc *document.Document)

func DocumentFromHTMLAsset(uiMan *ui.Manager, htmlPath string, withData any, funcMap map[string]func(*document.Element)) (*document.Document, error) {
	host := uiMan.Host
	m, err := host.AssetDatabase().ReadText(htmlPath)
	if err != nil {
		return nil, err
	}
	m, err = expandHTMLIncludes(host.AssetDatabase(), htmlPath, m, map[string]bool{})
	if err != nil {
		return nil, err
	}
	doc := documentFromHTMLSource(uiMan, m, "", htmlPath, withData, funcMap, nil)
	if build.Debug && InspectDocument != nil {
		InspectDocument(htmlPath, doc)
	}
	return doc, nil
}

func DocumentFromHTMLAssetRooted(uiMan *ui.Manager, htmlPath string, withData any, funcMap map[string]func(*document.Element), root *document.Element) (*document.Document, error) {
	host := uiMan.Host
	m, err := host.AssetDatabase().ReadText(htmlPath)
	if err != nil {
		return nil, err
	}
	m, err = expandHTMLIncludes(host.AssetDatabase(), htmlPath, m, map[string]bool{})
	if err != nil {
		return nil, err
	}
	doc := documentFromHTMLSource(uiMan, m, "", htmlPath, withData, funcMap, root)
	return doc, nil
}

// DocumentFromHTMLAssetWithCSS loads an HTML document from the asset database
// like DocumentFromHTMLAsset (including kaiju-include expansion) but forwards an
// explicit cssStr into the style cascade. DocumentFromHTMLAsset hardcodes an
// empty cssStr, which prevents callers from theming asset-sourced templates;
// this variant closes that gap. The cssStr is parsed after css.DefaultCSS/OverrideCSS
// and before document style and link elements. All author rules participate in the cascade.
func DocumentFromHTMLAssetWithCSS(uiMan *ui.Manager, htmlPath, cssStr string, withData any, funcMap map[string]func(*document.Element), root *document.Element) (*document.Document, error) {
	host := uiMan.Host
	m, err := host.AssetDatabase().ReadText(htmlPath)
	if err != nil {
		return nil, err
	}
	m, err = expandHTMLIncludes(host.AssetDatabase(), htmlPath, m, map[string]bool{})
	if err != nil {
		return nil, err
	}
	return documentFromHTMLSource(uiMan, m, cssStr, htmlPath, withData, funcMap, root), nil
}

func expandHTMLIncludes(db assets.Database, ownerPath, html string, stack map[string]bool) (string, error) {
	var firstErr error
	expanded := htmlIncludeTagRE.ReplaceAllStringFunc(html, func(includeTag string) string {
		if firstErr != nil {
			return includeTag
		}
		matches := htmlIncludeTagRE.FindStringSubmatch(includeTag)
		attrs := ""
		if len(matches) > 1 {
			attrs = strings.TrimSpace(matches[1])
		}
		if attrs == "" && len(matches) > 2 {
			attrs = strings.TrimSpace(matches[2])
		}
		srcMatches := htmlIncludeSrcRE.FindStringSubmatch(attrs)
		if len(srcMatches) == 0 {
			firstErr = fmt.Errorf("kaiju-include in %s is missing a src attribute", ownerPath)
			return includeTag
		}
		includePath := srcMatches[1]
		if includePath == "" {
			includePath = srcMatches[2]
		}
		includePath = resolveHTMLIncludePath(ownerPath, includePath)
		if stack[includePath] {
			firstErr = fmt.Errorf("kaiju-include cycle detected while reading %s", includePath)
			return includeTag
		}
		stack[includePath] = true
		includeHTML, err := db.ReadText(includePath)
		if err != nil {
			firstErr = fmt.Errorf("failed to read kaiju-include %s from %s: %w", includePath, ownerPath, err)
			delete(stack, includePath)
			return includeTag
		}
		includeHTML, err = expandHTMLIncludes(db, includePath, includeHTML, stack)
		delete(stack, includePath)
		if err != nil {
			firstErr = err
			return includeTag
		}
		return includeHTML
	})
	if firstErr != nil {
		return "", firstErr
	}
	return expanded, nil
}

func resolveHTMLIncludePath(ownerPath, includePath string) string {
	includePath = path.Clean(filepathToSlash(includePath))
	if strings.HasPrefix(includePath, "/") ||
		strings.HasPrefix(includePath, "editor/") ||
		strings.Contains(includePath, "://") {
		return strings.TrimPrefix(includePath, "/")
	}
	return path.Clean(path.Join(path.Dir(filepathToSlash(ownerPath)), includePath))
}

func filepathToSlash(p string) string {
	return strings.ReplaceAll(p, "\\", "/")
}

func documentFromHTMLSource(uiMan *ui.Manager, html, cssStr, basePath string, withData any, funcMap map[string]func(*document.Element), root *document.Element) *document.Document {
	return documentFromHTMLString(uiMan, html, cssStr, basePath, withData, funcMap, root, false)
}

// DocumentFromHTMLStringStandard opts into browser-like UA layout defaults.
// Documents with an HTML5 doctype also select these defaults through the normal entry points.
func DocumentFromHTMLStringStandard(uiMan *ui.Manager, html, cssStr, basePath string, withData any, funcMap map[string]func(*document.Element), root *document.Element) *document.Document {
	return documentFromHTMLString(uiMan, html, cssStr, basePath, withData, funcMap, root, true)
}
func documentFromHTMLString(uiMan *ui.Manager, html, cssStr, basePath string, withData any, funcMap map[string]func(*document.Element), root *document.Element, standard bool) *document.Document {
	host := uiMan.Host
	doc := document.DocumentFromHTMLStringWithMode(uiMan, html, basePath, withData, funcMap, standard)
	standard = doc.StandardsMode
	if root != nil {
		// Root the HTML body under the provided root element so layout behaves
		// like a normal document tree. Reparenting only top children can break
		// width containment and lead to runaway size feedback in previews.
		if bodyElms := doc.GetElementsByTagName("body"); len(bodyElms) > 0 {
			body := bodyElms[0]
			root.UIPanel.AddChild(body.UI)
			root.Children = append(root.Children, body)
			body.Parent = weak.Make(root)
			doc.TopElements = []*document.Element{body}
		}
	}
	s := documentDefaultStyle(standard)
	if css.OverrideCSS != "" {
		s.Add(css.OverrideCSS, style.OriginAuthor, "")
	}
	s.Add(cssStr, style.OriginAuthor, "")
	for i := range doc.HeadElements {
		if doc.HeadElements[i].Data == "style" {
			if len(doc.HeadElements[i].Children) > 0 {
				owner := basePath
				if id := doc.HeadElements[i].Attribute("data-kui-source"); id != "" {
					owner = id
				}
				s.Add(doc.HeadElements[i].Children[0].Data, style.OriginAuthor, owner)
			}
		} else if doc.HeadElements[i].Data == "link" {
			if doc.HeadElements[i].Attribute("rel") == "stylesheet" {
				href := doc.HeadElements[i].Attribute("href")
				if href == "kaiju:theme" {
					s.Add(css.ThemeCSS(), style.OriginAuthor, href)
					continue
				}
				resolved := resolveHTMLIncludePath(basePath, href)
				css, err := host.AssetDatabase().ReadText(resolved)
				if err != nil && href != resolved {
					// Older game templates use absolute database keys without a leading slash.
					css, err = host.AssetDatabase().ReadText(href)
					resolved = href
				}
				if err != nil {
					continue
				}
				s.Add(css, style.OriginAuthor, resolved)
			}
		}
	}
	doc.SetupStyle(s, host, css.Stylizer{Window: uiMan.Host.Window})
	if standard && root == nil {
		doc.EnableKeyboardNavigation()
		if body := doc.GetElementsByTagName("body"); len(body) > 0 {
			body[0].UIPanel.EnableCSSViewport()
		}
	}
	return doc
}

func DocumentFromHTMLString(uiMan *ui.Manager, html, cssStr string, withData any, funcMap map[string]func(*document.Element), root *document.Element) *document.Document {
	return documentFromHTMLSource(uiMan, html, cssStr, "", withData, funcMap, root)
}
