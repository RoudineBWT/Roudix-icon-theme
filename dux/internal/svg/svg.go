// Package svg provides untrusted-safe SVG parsing, CSS scoping, inlining, geometry analysis, and ink grid rendering.
package svg

import (
	"bytes"
	"compress/gzip"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/duxlabs-dev/dux-icons/internal/color"
	"github.com/duxlabs-dev/dux-icons/internal/raster"
	"github.com/duxlabs-dev/dux-icons/internal/template"
)

const (
	// SVGWork caps element walks, <use> expansions, and stylesheet rule matching per document.
	SVGWork = 20000
	// SVGGridWork caps ink grid cell visits per SVG.
	SVGGridWork = 2_000_000
	// CurveSteps is the number of line segments each Bezier curve is sampled into for outlines.
	CurveSteps = 8
	// MaxUseDepth is the maximum nested <use> expansion depth.
	MaxUseDepth = 8
)

// Attr represents an attribute on an SVG element, preserving namespace and order.
type Attr = template.SVGAttr

// Element represents a parsed SVG XML element with a per-root stylesheet cache.
type Element struct {
	Space    string
	Local    string
	Attrs    []Attr
	Text     string
	Tail     string
	Children []*Element

	stylesMu sync.Mutex
	styles   *Styles
}

var (
	lengthRE = regexp.MustCompile(`\A\s*([+-]?(?:\d+\.?\d*|\.\d+)(?:[eE][+-]?\d+)?)\s*(px|pt|pc|mm|cm|in)?\s*\z`)

	unitPx = map[string]float64{
		"":   1.0,
		"px": 1.0,
		"pt": 96.0 / 72.0,
		"pc": 16.0,
		"mm": 96.0 / 25.4,
		"cm": 96.0 / 2.54,
		"in": 96.0,
	}

	dropElements = map[string]bool{
		"metadata":      true,
		"title":         true,
		"desc":          true,
		"script":        true,
		"foreignObject": true,
		"style":         true,
	}

	noRenderElements = map[string]bool{
		"defs":           true,
		"clipPath":       true,
		"mask":           true,
		"pattern":        true,
		"symbol":         true,
		"marker":         true,
		"linearGradient": true,
		"radialGradient": true,
		"filter":         true,
		"metadata":       true,
		"title":          true,
		"desc":           true,
		"script":         true,
		"foreignObject":  true,
		"style":          true,
	}

	textElements = map[string]bool{
		"text":     true,
		"tspan":    true,
		"textPath": true,
		"tref":     true,
		"altGlyph": true,
	}

	localHrefElements = map[string]bool{
		"use":            true,
		"image":          true,
		"feImage":        true,
		"tref":           true,
		"textPath":       true,
		"mpath":          true,
		"linearGradient": true,
		"radialGradient": true,
		"pattern":        true,
		"filter":         true,
	}

	rootDropAttrs = map[string]bool{
		"viewBox":             true,
		"width":               true,
		"height":              true,
		"x":                   true,
		"y":                   true,
		"preserveAspectRatio": true,
		"version":             true,
		"baseProfile":         true,
		"zoomAndPan":          true,
		"contentScriptType":   true,
		"contentStyleType":    true,
		"transform":           true,
		"id":                  true,
		"overflow":            true,
	}
)

// IsDropElement reports whether local is an element stripped during inlining.
func IsDropElement(local string) bool {
	return dropElements[local]
}

// IsNoRender reports whether local is an element whose children never draw where they stand.
func IsNoRender(local string) bool {
	return noRenderElements[local]
}

// LookupAttr returns the value of unnamespaced attribute name and whether it is present.
func (e *Element) LookupAttr(name string) (string, bool) {
	return e.LookupAttrNS("", name)
}

// Attr returns the value of unnamespaced attribute name, or "".
func (e *Element) Attr(name string) string {
	v, _ := e.LookupAttr(name)
	return v
}

// LookupAttrNS returns the value of attribute (space, name) and whether it is present.
func (e *Element) LookupAttrNS(space, name string) (string, bool) {
	for _, a := range e.Attrs {
		if a.Space == space && a.Name == name {
			return a.Value, true
		}
	}
	return "", false
}

// AttrNS returns the value of attribute (space, name), or "".
func (e *Element) AttrNS(space, name string) string {
	v, _ := e.LookupAttrNS(space, name)
	return v
}

// SetAttr updates or appends an unnamespaced attribute on e.
func (e *Element) SetAttr(name, value string) {
	for i := range e.Attrs {
		if e.Attrs[i].Space == "" && e.Attrs[i].Name == name {
			e.Attrs[i].Value = value
			return
		}
	}
	e.Attrs = append(e.Attrs, Attr{Name: name, Value: value})
}

// Href returns the trimmed href or xlink:href attribute on e.
func (e *Element) Href() string {
	if v := e.Attr("href"); v != "" {
		return strings.TrimSpace(v)
	}
	return strings.TrimSpace(e.AttrNS(color.XLinkNS, "href"))
}

// IterText returns concatenated text inside e and its descendants (excluding e's own Tail).
func (e *Element) IterText() string {
	var b strings.Builder
	var walk func(*Element)
	walk = func(el *Element) {
		if el.Text != "" {
			b.WriteString(el.Text)
		}
		for _, child := range el.Children {
			walk(child)
			if child.Tail != "" {
				b.WriteString(child.Tail)
			}
		}
	}
	walk(e)
	return b.String()
}

// Iter returns e and all descendants in pre-order traversal.
func (e *Element) Iter() []*Element {
	var out []*Element
	var walk func(*Element)
	walk = func(el *Element) {
		out = append(out, el)
		for _, child := range el.Children {
			walk(child)
		}
	}
	walk(e)
	return out
}

func (e *Element) parentMap() map[*Element]*Element {
	parents := make(map[*Element]*Element)
	for _, parent := range e.Iter() {
		for _, child := range parent.Children {
			parents[child] = parent
		}
	}
	return parents
}

func (e *Element) idMap() map[string]*Element {
	ids := make(map[string]*Element)
	for _, el := range e.Iter() {
		if id := el.Attr("id"); id != "" {
			ids[id] = el
		}
	}
	return ids
}

func (e *Element) invalidateStyles() {
	e.stylesMu.Lock()
	e.styles = nil
	e.stylesMu.Unlock()
}

var literalEntityRE = regexp.MustCompile(`<!ENTITY\s+([A-Za-z_:][\w.:-]*)\s+(?:"([^"]*)"|'([^']*)')\s*>`)

func parseSafeEntities(directive []byte, dst map[string]string) bool {
	if !bytes.Contains(bytes.ToUpper(directive), []byte("<!ENTITY")) {
		return true
	}
	matches := literalEntityRE.FindAllSubmatchIndex(directive, -1)
	if len(matches) == 0 {
		return false
	}
	var rest bytes.Buffer
	last := 0
	for _, m := range matches {
		rest.Write(directive[last:m[0]])
		last = m[1]
		name := string(directive[m[2]:m[3]])
		var val string
		if m[4] >= 0 {
			val = string(directive[m[4]:m[5]])
		} else {
			val = string(directive[m[6]:m[7]])
		}
		if len(dst) >= 64 || len(val) > 4096 || strings.ContainsRune(val, '&') || strings.ContainsRune(val, '%') {
			return false
		}
		dst[name] = val
	}
	rest.Write(directive[last:])
	return !bytes.Contains(bytes.ToUpper(rest.Bytes()), []byte("<!ENTITY"))
}

func parseXML(data []byte) (*Element, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true
	dec.Entity = map[string]string{}

	var root *Element
	var stack []*Element

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, color.NewSkip("invalid-xml")
		}
		switch t := tok.(type) {
		case xml.Directive:
			if !parseSafeEntities(t, dec.Entity) {
				return nil, color.NewSkip("invalid-xml")
			}
		case xml.StartElement:
			if len(stack) == 0 && root != nil {
				return nil, color.NewSkip("invalid-xml")
			}
			attrs := make([]Attr, 0, len(t.Attr))
			for _, a := range t.Attr {
				if a.Name.Space == "xmlns" || (a.Name.Space == "" && a.Name.Local == "xmlns") {
					continue
				}
				attrs = append(attrs, Attr{
					Space: a.Name.Space,
					Name:  a.Name.Local,
					Value: a.Value,
				})
			}
			el := &Element{
				Space: t.Name.Space,
				Local: t.Name.Local,
				Attrs: attrs,
			}
			if len(stack) == 0 {
				root = el
			} else {
				parent := stack[len(stack)-1]
				parent.Children = append(parent.Children, el)
			}
			stack = append(stack, el)
		case xml.EndElement:
			if len(stack) == 0 {
				return nil, color.NewSkip("invalid-xml")
			}
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if len(stack) == 0 {
				if len(bytes.TrimSpace(t)) > 0 {
					return nil, color.NewSkip("invalid-xml")
				}
				continue
			}
			parent := stack[len(stack)-1]
			if len(parent.Children) == 0 {
				parent.Text += string(t)
			} else {
				parent.Children[len(parent.Children)-1].Tail += string(t)
			}
		}
	}
	if len(stack) != 0 || root == nil {
		return nil, color.NewSkip("invalid-xml")
	}
	return root, nil
}

// ParseSVG parses an SVG or gzip-compressed (.svgz) document into an Element tree.
func ParseSVG(data []byte) (*Element, error) {
	if len(data) >= 2 && data[0] == 0x1f && data[1] == 0x8b {
		gz, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, color.NewSkip("bad-gzip")
		}
		defer gz.Close()
		inflated, err := io.ReadAll(io.LimitReader(gz, raster.MaxSourceBytes+1))
		if err != nil {
			return nil, color.NewSkip("bad-gzip")
		}
		if len(inflated) > raster.MaxSourceBytes {
			return nil, color.NewSkip("too-large")
		}
		data = inflated
	}
	root, err := parseXML(data)
	if err != nil {
		return nil, err
	}
	if root.Local != "svg" || (root.Space != color.SVGNS && root.Space != "") {
		return nil, color.NewSkip("not-svg")
	}
	return root, nil
}

// ParseLength parses an absolute SVG length into pixels, returning false for missing, relative, or invalid values.
func ParseLength(value string) (float64, bool) {
	if value == "" {
		return 0, false
	}
	m := lengthRE.FindStringSubmatch(value)
	if m == nil {
		return 0, false
	}
	num, err := strconv.ParseFloat(m[1], 64)
	if err != nil || !isFinite(num) {
		return 0, false
	}
	return num * unitPx[m[2]], true
}

func parseFiniteViewBox(value string) ([4]float64, bool) {
	vb, ok := color.ParseViewBox(value)
	if !ok {
		return vb, false
	}
	for _, v := range vb {
		if !isFinite(v) {
			return [4]float64{}, false
		}
	}
	return vb, true
}

// ParseAspect parses an SVG preserveAspectRatio attribute into (align, slice).
func ParseAspect(value string) (string, bool) {
	align, slice := "xMidYMid", false
	for _, word := range strings.Fields(value) {
		if word == "none" || isAspectAlign(word) {
			align = word
		} else if word == "slice" {
			slice = true
		}
	}
	return align, slice
}

func isAspectAlign(w string) bool {
	if len(w) != 8 || w[0] != 'x' || w[4] != 'Y' {
		return false
	}
	valid := func(s string) bool { return s == "Min" || s == "Mid" || s == "Max" }
	return valid(w[1:4]) && valid(w[5:8])
}

// ViewportMap returns (tx, ty, sx, sy, viewport) mapping document user space into slot.
func ViewportMap(root *Element, slot color.Slot) (tx, ty, sx, sy float64, viewport [4]float64, err error) {
	vb, hasVB := parseFiniteViewBox(root.Attr("viewBox"))
	w, hasW := ParseLength(root.Attr("width"))
	h, hasH := ParseLength(root.Attr("height"))
	if !hasVB {
		if !hasW || !hasH {
			return 0, 0, 0, 0, viewport, color.NewSkip("no-size")
		}
		vb = [4]float64{0, 0, w, h}
	} else {
		if vb[2] == 0 || vb[3] == 0 {
			return 0, 0, 0, 0, viewport, color.NewSkip("empty-viewbox")
		}
		if !hasW && !hasH {
			w, h = vb[2], vb[3]
		} else if !hasW {
			w = h * vb[2] / vb[3]
		} else if !hasH {
			h = w * vb[3] / vb[2]
		}
	}
	if w <= 0 || h <= 0 || vb[2] <= 0 || vb[3] <= 0 {
		return 0, 0, 0, 0, viewport, color.NewSkip("no-size")
	}
	vx, vy, vw, vh := slot.FitBox(w, h)
	sx, sy = vw/vb[2], vh/vb[3]
	align, slice := ParseAspect(root.Attr("preserveAspectRatio"))
	tx, ty = vx, vy
	if align != "none" {
		scale := math.Min(sx, sy)
		if slice {
			scale = math.Max(sx, sy)
		}
		ax := map[string]float64{"xMin": 0.0, "xMid": 0.5, "xMax": 1.0}[align[:4]]
		ay := map[string]float64{"YMin": 0.0, "YMid": 0.5, "YMax": 1.0}[align[4:]]
		tx += (vw - vb[2]*scale) * ax
		ty += (vh - vb[3]*scale) * ay
		sx, sy = scale, scale
	}
	tx -= vb[0] * sx
	ty -= vb[1] * sy
	viewport = [4]float64{vx, vy, vw, vh}
	return tx, ty, sx, sy, viewport, nil
}

// PlaceViewport returns the SVG transform string and canvas viewport rectangle for root inside slot.
func PlaceViewport(root *Element, slot color.Slot) (string, [4]float64, error) {
	tx, ty, sx, sy, vp, err := ViewportMap(root, slot)
	if err != nil {
		return "", [4]float64{}, err
	}
	scaleText := color.Fmt(sx, 6)
	if sx != sy {
		scaleText = color.Fmt(sx, 6) + " " + color.Fmt(sy, 6)
	}
	return fmt.Sprintf("translate(%s %s) scale(%s)", color.Fmt(tx), color.Fmt(ty), scaleText), vp, nil
}

// DocumentBox returns the SVG viewBox as (x0, y0, x1, y1), falling back to (0, 0, width, height).
func DocumentBox(root *Element) ([4]float64, bool) {
	if vb, ok := parseFiniteViewBox(root.Attr("viewBox")); ok {
		return [4]float64{vb[0], vb[1], vb[0] + vb[2], vb[1] + vb[3]}, true
	}
	w, okW := ParseLength(root.Attr("width"))
	h, okH := ParseLength(root.Attr("height"))
	if okW && okH && w != 0 && h != 0 {
		return [4]float64{0, 0, w, h}, true
	}
	return [4]float64{}, false
}

// DropElements removes the elements at indices (in root.Iter() pre-order) from root.
func DropElements(root *Element, indices []int) (*Element, error) {
	elements := root.Iter()
	parents := root.parentMap()
	seen := make(map[*Element]bool, len(indices))
	doomed := make([]*Element, len(indices))
	for i, idx := range indices {
		if idx < 0 || idx >= len(elements) {
			return nil, color.NewSkip("mark")
		}
		el := elements[idx]
		if parents[el] == nil || seen[el] {
			return nil, color.NewSkip("mark")
		}
		seen[el] = true
		doomed[i] = el
	}
	dropStyle := false
	for _, el := range doomed {
		if !removeChild(parents[el], el) {
			return nil, color.NewSkip("mark")
		}
		if !dropStyle {
			for _, sub := range el.Iter() {
				if sub.Local == "style" {
					dropStyle = true
					break
				}
			}
		}
	}
	if dropStyle {
		root.invalidateStyles()
	}
	return root, nil
}

func removeChild(parent, child *Element) bool {
	if parent == nil {
		return false
	}
	for i, c := range parent.Children {
		if c == child {
			parent.Children = append(parent.Children[:i], parent.Children[i+1:]...)
			return true
		}
	}
	return false
}

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}
