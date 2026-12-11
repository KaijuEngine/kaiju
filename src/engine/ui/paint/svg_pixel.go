package paint

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"

	"kaijuengine.com/matrix"
)

type svgPoint struct{ x, y float64 }

var svgPathToken = regexp.MustCompile(`[A-Za-z]|[-+]?(?:[0-9]*\.[0-9]+|[0-9]+\.?[0-9]*)(?:[eE][-+]?[0-9]+)?`)

func pixelSVGPath(path string) ([][]svgPoint, error) {
	matches := svgPathToken.FindAllStringIndex(path, -1)
	var tokens []string
	end := 0
	for _, m := range matches {
		if strings.Trim(path[end:m[0]], " \t\r\n,") != "" {
			return nil, fmt.Errorf("invalid SVG path syntax")
		}
		tokens = append(tokens, path[m[0]:m[1]])
		end = m[1]
	}
	if strings.TrimSpace(path[end:]) != "" || len(tokens) > 65536 {
		return nil, fmt.Errorf("invalid/excessive SVG path")
	}
	var polys [][]svgPoint
	var polygon []svgPoint
	p := svgPoint{}
	command := ""
	number := func(i int) (float64, error) {
		if i >= len(tokens) {
			return 0, io.ErrUnexpectedEOF
		}
		n, err := strconv.ParseFloat(tokens[i], 64)
		if err != nil || math.IsInf(n, 0) || math.IsNaN(n) || math.Abs(n) > 1e6 {
			return 0, fmt.Errorf("invalid SVG path number")
		}
		return n, nil
	}
	for i := 0; i < len(tokens); {
		if len(tokens[i]) == 1 && strings.ContainsAny(tokens[i], "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz") {
			command = tokens[i]
			i++
		}
		switch command {
		case "M":
			if len(polygon) != 0 {
				return nil, fmt.Errorf("SVG subpath must close before M")
			}
			x, err := number(i)
			if err != nil {
				return nil, err
			}
			y, err := number(i + 1)
			if err != nil {
				return nil, err
			}
			p = svgPoint{x, y}
			polygon = append(polygon, p)
			i += 2
			command = ""
		case "h", "v":
			if len(polygon) == 0 {
				return nil, fmt.Errorf("SVG path lacks M")
			}
			n, err := number(i)
			if err != nil {
				return nil, err
			}
			if command == "h" {
				p.x += n
			} else {
				p.y += n
			}
			polygon = append(polygon, p)
			i++
		case "z", "Z":
			if len(polygon) < 3 {
				return nil, fmt.Errorf("degenerate SVG subpath")
			}
			polys = append(polys, polygon)
			p = polygon[0]
			polygon = nil
			command = ""
		default:
			return nil, fmt.Errorf("unsupported SVG path command %q (supported M/h/v/z)", command)
		}
	}
	if command == "z" || command == "Z" {
		polys = append(polys, polygon)
		polygon = nil
	}
	if len(polygon) > 0 {
		return nil, fmt.Errorf("unclosed SVG pixel path")
	}
	return polys, nil
}
func svgFill(raw string) (color.NRGBA, error) {
	if raw == "" {
		raw = "#000000"
	}
	if raw == "none" {
		return color.NRGBA{}, nil
	}
	if strings.HasPrefix(raw, "rgb(") && strings.HasSuffix(raw, ")") {
		parts := strings.Split(raw[4:len(raw)-1], ",")
		if len(parts) != 3 {
			return color.NRGBA{}, fmt.Errorf("invalid SVG rgb")
		}
		c := color.NRGBA{A: 255}
		channels := []*uint8{&c.R, &c.G, &c.B}
		for i, s := range parts {
			n, err := strconv.Atoi(strings.TrimSpace(s))
			if err != nil || n < 0 || n > 255 {
				return c, fmt.Errorf("invalid SVG color channel")
			}
			*channels[i] = uint8(n)
		}
		return c, nil
	}
	c, err := matrix.ColorFromHexString(raw)
	if err != nil {
		return color.NRGBA{}, err
	}
	return color.NRGBA{uint8(c.R() * 255), uint8(c.G() * 255), uint8(c.B() * 255), uint8(c.A() * 255)}, nil
}
func decodePixelSVG(data []byte) (*image.NRGBA, error) {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	var out *image.NRGBA
	depth := 0
	paths := 0
	work := 0
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("SVG XML: %w", err)
		}
		switch v := token.(type) {
		case xml.Directive:
			return nil, fmt.Errorf("SVG directives/entities are forbidden")
		case xml.ProcInst:
			if v.Target != "xml" {
				return nil, fmt.Errorf("SVG processing instruction forbidden")
			}
		case xml.CharData:
			if strings.TrimSpace(string(v)) != "" {
				return nil, fmt.Errorf("SVG text unsupported")
			}
		case xml.StartElement:
			depth++
			if v.Name.Space != "" && v.Name.Space != "http://www.w3.org/2000/svg" {
				return nil, fmt.Errorf("SVG namespace unsupported")
			}
			attrs := map[string]string{}
			for _, a := range v.Attr {
				if a.Name.Space != "" && a.Name.Local != "xmlns" {
					return nil, fmt.Errorf("SVG namespaced attribute unsupported")
				}
				attrs[a.Name.Local] = a.Value
			}
			if depth == 1 && v.Name.Local == "svg" && out == nil {
				for k := range attrs {
					if k != "width" && k != "height" && k != "version" && k != "xmlns" {
						return nil, fmt.Errorf("SVG root attribute %q unsupported", k)
					}
				}
				w, e1 := strconv.Atoi(attrs["width"])
				h, e2 := strconv.Atoi(attrs["height"])
				if e1 != nil || e2 != nil || w < 1 || h < 1 || w > 512 || h > 512 {
					return nil, fmt.Errorf("SVG dimensions must be integer 1..512")
				}
				out = image.NewNRGBA(image.Rect(0, 0, w, h))
			} else if depth == 2 && v.Name.Local == "path" && out != nil {
				for k := range attrs {
					if k != "d" && k != "fill" {
						return nil, fmt.Errorf("SVG path attribute %q unsupported", k)
					}
				}
				paths++
				if paths > 4096 {
					return nil, fmt.Errorf("too many SVG paths")
				}
				polys, err := pixelSVGPath(attrs["d"])
				if err != nil {
					return nil, err
				}
				for _, poly := range polys {
					work += len(poly) * out.Rect.Dx() * out.Rect.Dy()
				}
				if work > 8<<20 {
					return nil, fmt.Errorf("SVG pixel raster work budget exceeded")
				}
				fill, err := svgFill(attrs["fill"])
				if err != nil {
					return nil, err
				}
				for y := 0; y < out.Rect.Dy(); y++ {
					for x := 0; x < out.Rect.Dx(); x++ {
						px, py := float64(x)+.5, float64(y)+.5
						winding := 0
						for _, poly := range polys {
							for i, a := range poly {
								b := poly[(i+1)%len(poly)]
								cross := (b.x-a.x)*(py-a.y) - (px-a.x)*(b.y-a.y)
								if a.y <= py && b.y > py && cross > 0 {
									winding++
								} else if a.y > py && b.y <= py && cross < 0 {
									winding--
								}
							}
						}
						if winding != 0 {
							out.SetNRGBA(x, y, fill)
						}
					}
				}
			} else {
				return nil, fmt.Errorf("unsupported SVG element %q", v.Name.Local)
			}
		case xml.EndElement:
			depth--
		}
	}
	if out == nil || paths == 0 {
		return nil, fmt.Errorf("SVG requires root and pixel paths")
	}
	return out, nil
}
