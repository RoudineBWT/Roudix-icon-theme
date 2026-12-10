package template

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/duxlabs-dev/dux-icons/internal/color"
)

var (
	tokenExactRE = regexp.MustCompile(`\A@(tile|glyph|back)\z`)
)

var dropElements = map[string]bool{
	"metadata":      true,
	"title":         true,
	"desc":          true,
	"script":        true,
	"foreignObject": true,
	"style":         true,
}

var textElements = map[string]bool{
	"text":     true,
	"tspan":    true,
	"textPath": true,
	"tref":     true,
	"altGlyph": true,
}

var localHrefElements = map[string]bool{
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

var rootDropAttrs = map[string]bool{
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

// SVGAttr represents an attribute on an SVG element, preserving namespace and order.
type SVGAttr struct {
	Space string
	Name  string
	Value string
}

// SVGElement is a parsed XML element in an SVG document.
type SVGElement struct {
	Space    string
	Local    string
	Attrs    []SVGAttr
	Text     string
	Tail     string
	Children []*SVGElement
}

// Attr returns the value of the unnamespaced attribute name, or "".
func (e *SVGElement) Attr(name string) string {
	for _, a := range e.Attrs {
		if a.Space == "" && a.Name == name {
			return a.Value
		}
	}
	return ""
}

// SetAttr updates or appends an unnamespaced attribute on e.
func (e *SVGElement) SetAttr(name, value string) {
	for i := range e.Attrs {
		if e.Attrs[i].Space == "" && e.Attrs[i].Name == name {
			e.Attrs[i].Value = value
			return
		}
	}
	e.Attrs = append(e.Attrs, SVGAttr{Name: name, Value: value})
}

func (e *SVGElement) cloneWithD(d string) *SVGElement {
	attrs := make([]SVGAttr, len(e.Attrs))
	copy(attrs, e.Attrs)
	cp := &SVGElement{
		Space: e.Space,
		Local: e.Local,
		Attrs: attrs,
	}
	cp.SetAttr("d", d)
	return cp
}

// ParseSVGElements parses an SVG document into an SVGElement tree and verifies the root <svg> tag.
func ParseSVGElements(data []byte) (*SVGElement, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var root *SVGElement
	var stack []*SVGElement

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, color.NewSkip("invalid-xml")
		}
		switch t := tok.(type) {
		case xml.StartElement:
			attrs := make([]SVGAttr, 0, len(t.Attr))
			for _, a := range t.Attr {
				// Strip namespace declarations; attributes carry resolved namespaces separately.
				if a.Name.Space == "xmlns" || (a.Name.Space == "" && a.Name.Local == "xmlns") {
					continue
				}
				attrs = append(attrs, SVGAttr{
					Space: a.Name.Space,
					Name:  a.Name.Local,
					Value: a.Value,
				})
			}
			el := &SVGElement{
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
	if root == nil {
		return nil, color.NewSkip("invalid-xml")
	}
	if root.Local != "svg" || (root.Space != color.SVGNS && root.Space != "") {
		return nil, color.NewSkip("not-svg")
	}
	return root, nil
}

// fnmatchCase matches glob patterns (* and ? match '/' as well).
func fnmatchCase(pattern, name string) bool {
	return matchGlob(pattern, name)
}

func matchGlob(pat, str string) bool {
	pi, si := 0, 0
	starP, starS := -1, -1
	for si < len(str) {
		if pi < len(pat) && pat[pi] == '*' {
			starP = pi
			starS = si
			pi++
		} else if pi < len(pat) && pat[pi] == '?' {
			pi++
			si++
		} else if pi < len(pat) && pat[pi] == '[' {
			if nextP, ok := matchCharClass(pat[pi:], str[si]); ok {
				pi += nextP
				si++
			} else if starP >= 0 {
				pi = starP + 1
				starS++
				si = starS
			} else {
				return false
			}
		} else if pi < len(pat) && pat[pi] == str[si] {
			pi++
			si++
		} else if starP >= 0 {
			pi = starP + 1
			starS++
			si = starS
		} else {
			return false
		}
	}
	for pi < len(pat) && pat[pi] == '*' {
		pi++
	}
	return pi == len(pat)
}

func matchCharClass(pat string, ch byte) (int, bool) {
	i := 1
	if i >= len(pat) {
		return 0, false
	}
	negate := false
	if pat[i] == '!' {
		negate = true
		i++
	}
	if i < len(pat) && pat[i] == ']' {
		i++
	}
	matched := false
	start := 1
	if negate {
		start = 2
	}
	j := start
	for j < len(pat) {
		if pat[j] == ']' && j > start {
			if negate {
				matched = !matched
			}
			return j + 1, matched
		}
		if j+2 < len(pat) && pat[j+1] == '-' && pat[j+2] != ']' {
			if pat[j] <= ch && ch <= pat[j+2] {
				matched = true
			}
			j += 3
		} else {
			if pat[j] == ch {
				matched = true
			}
			j++
		}
	}
	return 0, false
}

// ColorRuleFor returns the first matching ColorRules entry for "context/name".
func ColorRuleFor(rel string) ColorRule {
	for _, entry := range ColorRules {
		for _, pattern := range entry.Patterns {
			if fnmatchCase(pattern, rel) {
				return entry.Rule
			}
		}
	}
	return ColorRule{}
}

// TokenOf returns the palette token name ("tile", "glyph", "back") if el's fill is an exact token.
func TokenOf(el *SVGElement) string {
	fill := strings.TrimSpace(el.Attr("fill"))
	if m := tokenExactRE.FindStringSubmatch(fill); m != nil {
		return m[1]
	}
	return ""
}

// Markup serializes el without id attributes, replacing palette tokens via paint and appending extra attributes.
func Markup(el *SVGElement, paint func(string) string, extra string) string {
	if el.Space != color.SVGNS && el.Space != "" {
		return ""
	}
	var b strings.Builder
	b.WriteByte('<')
	b.WriteString(el.Local)
	for _, attr := range el.Attrs {
		if attr.Name == "id" || (attr.Space != "" && attr.Space != color.XLinkNS) {
			continue
		}
		val := attr.Value
		if paint != nil {
			val = color.TokenRE.ReplaceAllStringFunc(val, func(m string) string {
				return paint(m[1:])
			})
		}
		b.WriteByte(' ')
		if attr.Space == color.XLinkNS {
			b.WriteString("xlink:")
		}
		b.WriteString(attr.Name)
		b.WriteString(`="`)
		b.WriteString(color.EscAttr(val))
		b.WriteByte('"')
	}
	b.WriteString(extra)

	var childrenB strings.Builder
	for _, child := range el.Children {
		childrenB.WriteString(Markup(child, paint, ""))
	}
	children := childrenB.String()
	text := ""
	if children != "" || strings.TrimSpace(el.Text) != "" {
		text = color.EscText(el.Text)
	}
	if children != "" || text != "" {
		b.WriteByte('>')
		b.WriteString(text)
		b.WriteString(children)
		b.WriteString("</")
		b.WriteString(el.Local)
		b.WriteByte('>')
	} else {
		b.WriteString("/>")
	}
	return b.String()
}

// LinearGradient formats a userSpaceOnUse <linearGradient> element with stops colored from tones.
func LinearGradient(id string, x1, y1, x2, y2 float64, stops []GradientStop, tones map[string]string) string {
	var b strings.Builder
	fmt.Fprintf(
		&b,
		`<linearGradient id="%s" gradientUnits="userSpaceOnUse" x1="%s" y1="%s" x2="%s" y2="%s">`,
		id, color.Fmt(x1), color.Fmt(y1), color.Fmt(x2), color.Fmt(y2),
	)
	for _, s := range stops {
		fmt.Fprintf(&b, `<stop offset="%s" stop-color="%s"`, color.Fmt(s.Offset), tones[s.Role])
		if s.HasOpacity {
			fmt.Fprintf(&b, ` stop-opacity="%s"`, color.Fmt(s.Opacity))
		}
		b.WriteString("/>")
	}
	b.WriteString("</linearGradient>")
	return b.String()
}

func splitSubpaths(d string) []string {
	d = strings.TrimSpace(d)
	if d == "" {
		return nil
	}
	var out []string
	start := 0
	for i := 0; i < len(d); i++ {
		if d[i] == 'M' && i > start {
			if piece := strings.TrimSpace(d[start:i]); piece != "" {
				out = append(out, piece)
			}
			start = i
		}
	}
	if piece := strings.TrimSpace(d[start:]); piece != "" {
		out = append(out, piece)
	}
	return out
}

func filteredChildren(root *SVGElement) []*SVGElement {
	out := make([]*SVGElement, 0, len(root.Children))
	for _, child := range root.Children {
		if child.Local == "defs" || dropElements[child.Local] {
			continue
		}
		out = append(out, child)
	}
	return out
}

func renderFolderLayer(tmpl, back, front string, tones map[string]string) string {
	repl := make([]string, 0, 2*(len(tones)+2))
	repl = append(repl, "{back}", back, "{front}", front)
	for role, hex := range tones {
		repl = append(repl, "{"+role+"}", hex)
	}
	return strings.NewReplacer(repl...).Replace(tmpl)
}

// ColorFolder renders a color-style folder icon ("closed" or "open") from root's marks.
func ColorFolder(
	root *SVGElement,
	kind, context, name string,
	palette color.Palette,
	tint *color.FolderSpec,
) (string, error) {
	folder, ok := Folders[kind]
	if !ok {
		return "", color.NewBuildError("unknown folder kind: %q", kind)
	}
	tones, err := color.ColorTonesFor(context, name, palette, color.FolderTones, tint)
	if err != nil {
		return "", err
	}
	gradients := make([]GradientDef, len(folder.Gradients))
	copy(gradients, folder.Gradients)

	elements := filteredChildren(root)
	var marks []*SVGElement
	if kind == "closed" && len(elements) > 2 {
		marks = elements[2:]
	}
	factor := FolderMarkScale
	fx, fy := FolderMarkFrom[0], FolderMarkFrom[1]
	tx, ty := FolderMarkTo[0], FolderMarkTo[1]
	local := func(x, y float64) (float64, float64) {
		return (x-tx)/factor + fx, (y-ty)/factor + fy
	}
	if len(marks) > 0 {
		for _, g := range gradients {
			if g.ID == "front" {
				lx1, ly1 := local(g.X1, g.Y1)
				lx2, ly2 := local(g.X2, g.Y2)
				gradients = append(gradients, GradientDef{
					ID:    "cut",
					X1:    lx1,
					Y1:    ly1,
					X2:    lx2,
					Y2:    ly2,
					Stops: g.Stops,
				})
				break
			}
		}
	}

	size := color.Fmt(color.Canvas)
	var defsB strings.Builder
	for _, g := range gradients {
		defsB.WriteString(LinearGradient(g.ID, g.X1, g.Y1, g.X2, g.Y2, g.Stops, tones))
	}
	for _, part := range [2][2]string{{"back", folder.Back}, {"front", folder.Front}} {
		fmt.Fprintf(
			&defsB,
			`<mask id="m-%s" maskUnits="userSpaceOnUse" x="0" y="0" width="%s" height="%s">`+
				`<path d="%s" fill="#fff"/></mask>`,
			part[0], size, size, part[1],
		)
	}

	var layersB strings.Builder
	for _, layer := range folder.Layers {
		layersB.WriteString(renderFolderLayer(layer, folder.Back, folder.Front, tones))
	}
	var drawnB strings.Builder
	markPaint := func(tok string) string {
		if tok == "tile" {
			return "url(#cut)"
		}
		return tones["mark"]
	}
	for _, mark := range marks {
		drawnB.WriteString(Markup(mark, markPaint, ""))
	}
	if drawn := drawnB.String(); drawn != "" {
		fmt.Fprintf(
			&layersB,
			`<g transform="translate(%s %s) scale(%s) translate(%s %s)">%s</g>`,
			color.Fmt(tx), color.Fmt(ty), color.Fmt(factor), color.Fmt(-fx), color.Fmt(-fy), drawn,
		)
	}

	doc := fmt.Sprintf(
		`<svg xmlns="%s" viewBox="0 0 %s %s"><defs>%s</defs>%s</svg>`,
		color.SVGNS, size, size, defsB.String(), layersB.String(),
	)
	parsed, err := ParseSVGElements([]byte(doc))
	if err != nil {
		return "", err
	}
	slot, err := color.NewSlot(0.0, [2]float64{0.0, 0.0})
	if err != nil {
		return "", err
	}
	inlined, err := inlineSVGNoClip(parsed, slot)
	if err != nil {
		return "", err
	}
	return Assemble(BareTemplate, inlined), nil
}

// ColorIcon renders an own icon (places, mimetypes, status) in the tile-free color style.
func ColorIcon(text, context, name string, palette color.Palette, tint *color.FolderSpec) (string, error) {
	root, err := ParseSVGElements([]byte(text))
	if err != nil {
		return "", err
	}
	rule := ColorRuleFor(context + "/" + name)
	if rule.Folder != "" {
		return ColorFolder(root, rule.Folder, context, name, palette, tint)
	}
	tones, err := color.ColorTonesFor(context, name, palette, color.ColorTones, tint)
	if err != nil {
		return "", err
	}
	viewbox := [4]float64{0.0, 0.0, 24.0, 24.0}
	if vb, ok := color.ParseViewBox(root.Attr("viewBox")); ok {
		viewbox = vb
	}
	box := [4]float64{viewbox[0], viewbox[1], viewbox[0] + viewbox[2], viewbox[1] + viewbox[3]}
	if rule.Box != nil {
		box = *rule.Box
	}
	x0, y0, x1, y1 := box[0], box[1], box[2], box[3]
	scale := color.Canvas * ColorFill / math.Max(x1-x0, y1-y0)
	size := math.Max(viewbox[2], viewbox[3]) * scale
	inset := (color.Canvas - size) / 2.0
	slot, err := color.NewSlot(
		inset/color.Canvas,
		[2]float64{
			color.Canvas/2.0 - inset - ((x0+x1)/2.0-viewbox[0])*scale,
			color.Canvas/2.0 - inset - ((y0+y1)/2.0-viewbox[1])*scale,
		},
	)
	if err != nil {
		return "", err
	}
	rim := color.Fmt(2.0 * ColorRim / scale)
	span := [4]string{
		color.Fmt(viewbox[0] - viewbox[2]),
		color.Fmt(viewbox[1] - viewbox[3]),
		color.Fmt(3.0 * viewbox[2]),
		color.Fmt(3.0 * viewbox[3]),
	}

	elements := filteredChildren(root)
	if rule.Split && len(elements) > 0 && elements[0].Attr("d") != "" {
		first := elements[0]
		restElems := elements[1:]
		subpaths := splitSubpaths(first.Attr("d"))
		expanded := make([]*SVGElement, 0, len(subpaths)+len(restElems))
		for _, sub := range subpaths {
			expanded = append(expanded, first.cloneWithD(sub))
		}
		expanded = append(expanded, restElems...)
		elements = expanded
	}

	frame := rule.Frame
	if len(frame) > len(elements) {
		frame = frame[:len(elements)]
	}
	bodyToken := "glyph"
	for idx, role := range frame {
		if role == RoleBody {
			if tok := TokenOf(elements[idx]); tok != "" {
				bodyToken = tok
				break
			}
		}
	}
	fills := map[ElementRole]string{
		RoleBody:  "url(#body)",
		RoleBack:  tones["back"],
		RoleFold:  tones["fold"],
		RoleSolid: tones["rim"],
	}

	var parts strings.Builder
	fmt.Fprintf(
		&parts,
		`<defs><linearGradient id="body" gradientUnits="userSpaceOnUse" x1="%s" y1="%s" x2="%s" y2="%s">`+
			`<stop offset="0" stop-color="%s"/><stop offset="1" stop-color="%s"/></linearGradient></defs>`,
		color.Fmt(x0), color.Fmt(y0), color.Fmt(x1), color.Fmt(y1), tones["top"], tones["bottom"],
	)

	var bodyEl *SVGElement
	for index, role := range frame {
		if role == RoleDrop {
			continue
		}
		el := elements[index]
		if role == RoleBody && bodyEl == nil {
			bodyEl = el
		}
		fill := fills[role]
		if role == RoleBody || role == RoleBack {
			fmt.Fprintf(
				&parts,
				`<mask id="rim%d" maskUnits="userSpaceOnUse" x="%s" y="%s" width="%s" height="%s">%s</mask>`,
				index, span[0], span[1], span[2], span[3],
				Markup(el, func(string) string { return "#fff" }, ""),
			)
			extra := fmt.Sprintf(` stroke="%s" stroke-width="%s" stroke-linejoin="round" mask="url(#rim%d)"`, tones["rim"], rim, index)
			parts.WriteString(Markup(el, func(string) string { return fill }, extra))
		} else {
			parts.WriteString(Markup(el, func(string) string { return fill }, ""))
		}
	}

	marksMap := map[string]string{
		"glyph": tones["mark"],
		"tile":  tones["mark"],
		"back":  tones["fold"],
	}
	marksMap[bodyToken] = "url(#body)"
	var restB strings.Builder
	for _, el := range elements[len(frame):] {
		restB.WriteString(Markup(el, func(tok string) string { return marksMap[tok] }, ""))
	}
	rest := restB.String()
	if rest != "" && bodyEl != nil {
		cut := fmt.Sprintf(` stroke="#000" stroke-width="%s" stroke-linejoin="round"`, rim)
		fmt.Fprintf(
			&parts,
			`<mask id="marks" maskUnits="userSpaceOnUse" x="%s" y="%s" width="%s" height="%s">%s</mask>`,
			span[0], span[1], span[2], span[3],
			Markup(bodyEl, func(string) string { return "#fff" }, cut),
		)
		rest = fmt.Sprintf(`<g mask="url(#marks)">%s</g>`, rest)
	}
	parts.WriteString(rest)

	doc := fmt.Sprintf(
		`<svg xmlns="%s" viewBox="%s %s %s %s">%s</svg>`,
		color.SVGNS,
		color.Fmt(viewbox[0]), color.Fmt(viewbox[1]), color.Fmt(viewbox[2]), color.Fmt(viewbox[3]),
		parts.String(),
	)
	parsed, err := ParseSVGElements([]byte(doc))
	if err != nil {
		return "", err
	}
	inlined, err := inlineSVGNoClip(parsed, slot)
	if err != nil {
		return "", err
	}
	return Assemble(BareTemplate, inlined), nil
}

func rewriteURLRefs(value, prefix string) string {
	var b strings.Builder
	last := 0
	for i := 0; i < len(value); {
		idx := strings.Index(value[i:], "url(")
		if idx < 0 {
			break
		}
		start := i + idx
		p := start + 4
		for p < len(value) && isCSSSpace(value[p]) {
			p++
		}
		var quote byte
		if p < len(value) && (value[p] == '\'' || value[p] == '"') {
			quote = value[p]
			p++
		}
		if p >= len(value) || value[p] != '#' {
			i = start + 4
			continue
		}
		idStart := p + 1
		idEnd := idStart
		matched := false
		if quote != 0 {
			for idEnd < len(value) && value[idEnd] != quote && value[idEnd] != ')' {
				idEnd++
			}
			if idEnd < len(value) && value[idEnd] == quote {
				q := idEnd + 1
				for q < len(value) && isCSSSpace(value[q]) {
					q++
				}
				if q < len(value) && value[q] == ')' {
					p = q + 1
					matched = true
				}
			}
		} else {
			for idEnd < len(value) && value[idEnd] != ')' && value[idEnd] != '\'' && value[idEnd] != '"' {
				idEnd++
			}
			if idEnd < len(value) && value[idEnd] == ')' {
				trimmedEnd := idEnd
				for trimmedEnd > idStart && isCSSSpace(value[trimmedEnd-1]) {
					trimmedEnd--
				}
				idEnd = trimmedEnd
				p = idEnd
				for p < len(value) && isCSSSpace(value[p]) {
					p++
				}
				if p < len(value) && value[p] == ')' {
					p++
					matched = true
				}
			}
		}
		if !matched {
			i = start + 4
			continue
		}
		if b.Len() == 0 {
			b.Grow(len(value))
		}
		b.WriteString(value[last:start])
		b.WriteString("url(#")
		b.WriteString(prefix)
		b.WriteString(value[idStart:idEnd])
		b.WriteByte(')')
		last = p
		i = p
	}
	if b.Len() == 0 && last == 0 {
		return value
	}
	b.WriteString(value[last:])
	return b.String()
}

func isCSSSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f' || b == '\v'
}

var lengthRE = regexp.MustCompile(`\A\s*([+-]?(?:\d+\.?\d*|\.\d+)(?:[eE][+-]?\d+)?)\s*(px|pt|pc|mm|cm|in)?\s*\z`)

var unitPx = map[string]float64{
	"":   1.0,
	"px": 1.0,
	"pt": 96.0 / 72.0,
	"pc": 16.0,
	"mm": 96.0 / 25.4,
	"cm": 96.0 / 2.54,
	"in": 96.0,
}

func parseLength(value string) (float64, bool) {
	if value == "" {
		return 0, false
	}
	m := lengthRE.FindStringSubmatch(value)
	if m == nil {
		return 0, false
	}
	num, err := strconv.ParseFloat(m[1], 64)
	if err != nil || math.IsNaN(num) || math.IsInf(num, 0) {
		return 0, false
	}
	return num * unitPx[m[2]], true
}

func parseAspect(value string) (string, bool) {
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
	x := w[1:4]
	y := w[5:8]
	valid := func(s string) bool { return s == "Min" || s == "Mid" || s == "Max" }
	return valid(x) && valid(y)
}

func placeViewport(root *SVGElement, slot color.Slot) (string, error) {
	vb, hasVB := color.ParseViewBox(root.Attr("viewBox"))
	w, hasW := parseLength(root.Attr("width"))
	h, hasH := parseLength(root.Attr("height"))
	if !hasVB {
		if !hasW || !hasH {
			return "", color.NewSkip("no-size")
		}
		vb = [4]float64{0, 0, w, h}
	} else {
		if vb[2] == 0 || vb[3] == 0 {
			return "", color.NewSkip("empty-viewbox")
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
		return "", color.NewSkip("no-size")
	}
	vx, vy, vw, vh := slot.FitBox(w, h)
	sx, sy := vw/vb[2], vh/vb[3]
	align, slice := parseAspect(root.Attr("preserveAspectRatio"))
	tx, ty := vx, vy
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
	scaleText := color.Fmt(sx, 6)
	if sx != sy {
		scaleText = color.Fmt(sx, 6) + " " + color.Fmt(sy, 6)
	}
	return fmt.Sprintf("translate(%s %s) scale(%s)", color.Fmt(tx), color.Fmt(ty), scaleText), nil
}

type svgInliner struct {
	prefix string
	out    bytes.Buffer
	drawn  int
}

func (in *svgInliner) attrs(el *SVGElement, local string, skip map[string]bool) ([]SVGAttr, error) {
	res := make([]SVGAttr, 0, len(el.Attrs))
	for _, a := range el.Attrs {
		var qual string
		switch a.Space {
		case color.XLinkNS:
			qual = "xlink:" + a.Name
		case color.XMLNS:
			qual = "xml:" + a.Name
		case "":
			qual = a.Name
		default:
			continue
		}
		if a.Space == "" && (skip[a.Name] || strings.HasPrefix(a.Name, "on")) {
			continue
		}
		val := a.Value
		if qual == "href" || qual == "xlink:href" {
			val = strings.TrimSpace(val)
			if strings.HasPrefix(val, "#") {
				val = "#" + in.prefix + val[1:]
			} else if localHrefElements[local] && !((local == "image" || local == "feImage") && len(val) >= 5 && strings.EqualFold(val[:5], "data:")) {
				return nil, color.NewSkip("external-ref")
			}
		} else if qual == "id" {
			val = in.prefix + val
		} else if qual == "class" {
			fields := strings.Fields(val)
			for i, f := range fields {
				fields[i] = in.prefix + f
			}
			val = strings.Join(fields, " ")
		} else if strings.Contains(val, "url(") {
			val = rewriteURLRefs(val, in.prefix)
		}
		res = append(res, SVGAttr{Name: qual, Value: val})
	}
	return res, nil
}

func (in *svgInliner) children(el *SVGElement, inText, inDefs bool) error {
	if inText && el.Text != "" {
		in.out.WriteString(color.EscText(el.Text))
	}
	for _, child := range el.Children {
		if err := in.element(child, inText, inDefs); err != nil {
			return err
		}
		if inText && child.Tail != "" {
			in.out.WriteString(color.EscText(child.Tail))
		}
	}
	return nil
}

func (in *svgInliner) element(el *SVGElement, inText, inDefs bool) error {
	if el.Space != color.SVGNS && el.Space != "" {
		return nil
	}
	if dropElements[el.Local] {
		return nil
	}
	in.drawn++
	wrap := el.Local == "clipPath" && !inDefs
	if wrap {
		in.out.WriteString("<defs><")
	} else {
		in.out.WriteByte('<')
	}
	in.out.WriteString(el.Local)
	attrs, err := in.attrs(el, el.Local, nil)
	if err != nil {
		return err
	}
	for _, a := range attrs {
		in.out.WriteByte(' ')
		in.out.WriteString(a.Name)
		in.out.WriteString(`="`)
		in.out.WriteString(color.EscAttr(a.Value))
		in.out.WriteByte('"')
	}
	beforeLen := in.out.Len()
	in.out.WriteByte('>')
	childInText := inText || textElements[el.Local]
	childInDefs := inDefs || wrap || el.Local == "defs"
	if err := in.children(el, childInText, childInDefs); err != nil {
		return err
	}
	if in.out.Len() == beforeLen+1 {
		in.out.Truncate(in.out.Len() - 1)
		in.out.WriteString("/>")
	} else {
		in.out.WriteString("</")
		in.out.WriteString(el.Local)
		in.out.WriteByte('>')
	}
	if wrap {
		in.out.WriteString("</defs>")
	}
	return nil
}

func inlineSVGNoClip(root *SVGElement, slot color.Slot) (string, error) {
	transform, err := placeViewport(root, slot)
	if err != nil {
		return "", err
	}
	inliner := &svgInliner{prefix: color.IDPrefix}
	if err := inliner.children(root, false, false); err != nil {
		return "", err
	}
	if inliner.drawn == 0 {
		return "", color.NewSkip("empty")
	}
	scope := color.ScopeID
	if rootID := root.Attr("id"); rootID != "" {
		scope = color.IDPrefix + rootID
	}
	rootAttrs, err := inliner.attrs(root, "svg", rootDropAttrs)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<g id="%s" transform="%s"`, color.EscAttr(scope), transform)
	for _, a := range rootAttrs {
		b.WriteByte(' ')
		b.WriteString(a.Name)
		b.WriteString(`="`)
		b.WriteString(color.EscAttr(a.Value))
		b.WriteByte('"')
	}
	b.WriteByte('>')
	b.WriteString(inliner.out.String())
	b.WriteString("</g>")
	return b.String(), nil
}
