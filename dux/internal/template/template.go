package template

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/duxlabs-dev/dux-icons/internal/color"
)

// DefaultAssets supplies fallback embedded assets when callers pass nil fs.FS.
var DefaultAssets fs.FS

var (
	// TileShapeRE matches self-closing tile shape elements filled with @tile.
	TileShapeRE = regexp.MustCompile(`<[A-Za-z][^<>]*\sfill="@tile"[^<>]*/>`)

	svgHeadRE    = regexp.MustCompile(`<svg\b[^>]*>`)
	viewBoxRE    = regexp.MustCompile(`viewBox="([^"]*)"`)
	reservedIDRE = regexp.MustCompile(`\bid="(?:c-|dx-)`)
)

func defaultFS(fsys fs.FS) fs.FS {
	if fsys == nil {
		return DefaultAssets
	}
	return fsys
}

// Shapes returns sorted template shape names found under src/templates in fsys (defaults to DefaultAssets).
func Shapes(fsys fs.FS) []string {
	fsys = defaultFS(fsys)
	if fsys == nil {
		return nil
	}
	entries, err := fs.ReadDir(fsys, "src/templates")
	if err != nil {
		return nil
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".svg") {
			names = append(names, strings.TrimSuffix(entry.Name(), ".svg"))
		}
	}
	sort.Strings(names)
	return names
}

// ReadTemplate reads and validates a template SVG under src/templates/<name>.svg, keeping its tokens intact.
func ReadTemplate(fsys fs.FS, name string) (string, string, error) {
	if !color.NameRE.MatchString(name) {
		return "", "", color.NewBuildError("bad shape name: %q", name)
	}
	fsys = defaultFS(fsys)
	if fsys == nil {
		return "", "", color.NewBuildError("no template filesystem configured")
	}
	relPath := "src/templates/" + name + ".svg"
	data, err := fs.ReadFile(fsys, relPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			avail := Shapes(fsys)
			availText := "none"
			if len(avail) > 0 {
				availText = strings.Join(avail, ", ")
			}
			return "", "", color.NewBuildError("no shape '%s'; there is %s", name, availText)
		}
		return "", "", color.NewBuildError("cannot read template %s: %v", relPath, err)
	}
	text := string(data)
	if strings.Count(text, "@content") != 1 {
		return "", "", color.NewBuildError("%s must contain @content exactly once", relPath)
	}
	head := svgHeadRE.FindString(text)
	if head == "" || !strings.Contains(head, "xmlns:xlink=") {
		return "", "", color.NewBuildError("%s: the root <svg> must declare xmlns:xlink", relPath)
	}
	vbMatch := viewBoxRE.FindStringSubmatch(head)
	if vbMatch == nil {
		return "", "", color.NewBuildError(`%s: the template canvas must be viewBox="0 0 64 64"`, relPath)
	}
	vb, ok := color.ParseViewBox(vbMatch[1])
	if !ok || vb != [4]float64{0.0, 0.0, color.Canvas, color.Canvas} {
		return "", "", color.NewBuildError(`%s: the template canvas must be viewBox="0 0 64 64"`, relPath)
	}
	if reservedIDRE.MatchString(text) {
		return "", "", color.NewBuildError("%s: ids starting with c- or dx- are reserved for content", relPath)
	}
	return relPath, text, nil
}

// PaintTemplate renders a template from ReadTemplate in palette's colors, optionally adding a tile gradient.
func PaintTemplate(path, text string, palette map[string]string, gradient bool, tones ...[2]float64) (string, error) {
	t := GradientTones
	if len(tones) > 0 {
		t = tones[0]
	}
	pal := palette
	if gradient {
		headLoc := svgHeadRE.FindStringIndex(text)
		if headLoc == nil {
			return "", color.NewBuildError("%s: missing <svg> root element", path)
		}
		topHex, err := color.Darker(palette["tile"], -t[0])
		if err != nil {
			return "", err
		}
		botHex, err := color.Darker(palette["tile"], t[1])
		if err != nil {
			return "", err
		}
		grad := fmt.Sprintf(
			`<linearGradient id="%s" gradientUnits="userSpaceOnUse" x1="0" y1="0" x2="0" y2="%s">`+
				`<stop offset="0" stop-color="%s"/><stop offset="1" stop-color="%s"/></linearGradient>`,
			color.FillID, color.Fmt(color.Canvas), topHex, botHex,
		)
		text = text[:headLoc[1]] + grad + text[headLoc[1]:]
		cloned := make(map[string]string, len(palette)+1)
		for k, v := range palette {
			cloned[k] = v
		}
		cloned["tile"] = "url(#" + color.FillID + ")"
		pal = cloned
	}
	painted := color.PaintTokens(strings.TrimSpace(text), pal)
	straySet := make(map[string]struct{})
	for _, tok := range color.FindStrayTokens(painted) {
		if tok != "@content" {
			straySet[tok] = struct{}{}
		}
	}
	if len(straySet) > 0 {
		stray := make([]string, 0, len(straySet))
		for tok := range straySet {
			stray = append(stray, tok)
		}
		sort.Strings(stray)
		return "", color.NewBuildError("%s: unresolved tokens: %s", path, strings.Join(stray, ", "))
	}
	return painted + "\n", nil
}

// LoadTemplate reads, validates, and paints template name in one step.
func LoadTemplate(fsys fs.FS, name string, palette map[string]string, gradient bool) (string, error) {
	path, text, err := ReadTemplate(fsys, name)
	if err != nil {
		return "", err
	}
	return PaintTemplate(path, text, palette, gradient)
}

// RingMarkup returns a RingWidth line in ringColor masked inside the template's tile shape.
func RingMarkup(path, text, ringColor string) (string, error) {
	return EdgeMarkup(path, text, ringColor, nil, false)
}

// EdgeMarkup renders an optional inner ring and/or highlight rim masked to the template's tile shape.
// Uses <mask> rather than clip-path because QtSvg ignores clip-path.
func EdgeMarkup(path, text, ring string, highlight *[2]float64, light bool) (string, error) {
	shapes := TileShapeRE.FindAllString(text, -1)
	if len(shapes) == 0 {
		return "", color.NewBuildError(`%s: a ring needs the tile drawn by self-closing elements with fill="@tile"`, path)
	}
	var fillB strings.Builder
	for _, s := range shapes {
		fillB.WriteString(strings.ReplaceAll(s, `fill="@tile"`, `fill="#fff"`))
	}

	var lines strings.Builder
	if ring != "" {
		stroke := fmt.Sprintf(`fill="none" stroke="%s" stroke-width="%s"`, ring, color.Fmt(2*RingWidth))
		for _, s := range shapes {
			lines.WriteString(strings.ReplaceAll(s, `fill="@tile"`, stroke))
		}
	}
	if highlight != nil {
		top, bottom := highlight[0], highlight[1]
		middle := ""
		if !light {
			fade := color.Fmt(HighlightFade)
			middle = fmt.Sprintf(
				`<stop offset="%s" stop-color="#fff" stop-opacity="0"/>`+
					`<stop offset="%s" stop-color="#000" stop-opacity="0"/>`,
				fade, fade,
			)
		}
		endColor := "#000"
		if light {
			endColor = "#fff"
		}
		fmt.Fprintf(
			&lines,
			`<linearGradient id="%s" gradientUnits="userSpaceOnUse" x1="0" y1="0" x2="0" y2="%s">`+
				`<stop offset="0" stop-color="#fff" stop-opacity="%s"/>%s`+
				`<stop offset="1" stop-color="%s" stop-opacity="%s"/></linearGradient>`,
			color.HighlightID, color.Fmt(color.Canvas), color.Fmt(top), middle, endColor, color.Fmt(bottom),
		)
		stroke := fmt.Sprintf(`fill="none" stroke="url(#%s)" stroke-width="%s"`, color.HighlightID, color.Fmt(2*HighlightWidth))
		for _, s := range shapes {
			lines.WriteString(strings.ReplaceAll(s, `fill="@tile"`, stroke))
		}
	}

	size := color.Fmt(color.Canvas)
	return fmt.Sprintf(
		`<mask id="%s" maskUnits="userSpaceOnUse" x="0" y="0" width="%s" height="%s">%s</mask>`+
			`<g mask="url(#%s)">%s</g>`,
		color.ShapeID, size, size, fillB.String(), color.ShapeID, lines.String(),
	), nil
}

// ShadowMarkup returns (before, open, close) SVG markup for the 3D drop shadow finish.
func ShadowMarkup(path, text string, strength float64, cut bool) (string, string, string, error) {
	shapes := TileShapeRE.FindAllString(text, -1)
	if len(shapes) == 0 {
		return "", "", "", color.NewBuildError(`%s: a shadow needs the tile drawn by self-closing elements with fill="@tile"`, path)
	}
	scale := color.FinishScale(strength)
	drop := math.Min(ShadowDrop[1], ShadowDrop[0]*scale)
	alpha := math.Min(ShadowAlpha[1], ShadowAlpha[0]*scale)
	layerOpacity := 1.0 - math.Pow(1.0-alpha, 1.0/float64(ShadowLayers))
	middle := color.Canvas / 2.0
	top := middle - ShadowLift

	placed := func(size, y float64) string {
		return fmt.Sprintf(
			"translate(%s %s) scale(%s) translate(%s %s)",
			color.Fmt(middle), color.Fmt(y), color.Fmt(size, 4), color.Fmt(-middle), color.Fmt(-middle),
		)
	}

	var blackB strings.Builder
	for _, s := range shapes {
		blackB.WriteString(strings.ReplaceAll(s, `fill="@tile"`, `fill="#000"`))
	}
	black := blackB.String()

	var layersB strings.Builder
	if layerOpacity > 0 {
		opStr := color.Fmt(layerOpacity, 4)
		for i := 0; i < ShadowLayers; i++ {
			fmt.Fprintf(
				&layersB,
				`<g transform="%s" opacity="%s">%s</g>`,
				placed(ShadowScale+float64(i+1)*ShadowSpread, top+drop), opStr, black,
			)
		}
	}
	layers := layersB.String()
	if cut && layers != "" {
		size := color.Fmt(color.Canvas)
		hole := fmt.Sprintf(`<g transform="%s">%s</g>`, placed(ShadowScale, top), black)
		layers = fmt.Sprintf(
			`<mask id="%s" maskUnits="userSpaceOnUse" x="0" y="0" width="%s" height="%s">`+
				`<rect width="%s" height="%s" fill="#fff"/>%s</mask><g mask="url(#%s)">%s</g>`,
			color.ShadowID, size, size, size, size, hole, color.ShadowID, layers,
		)
	}
	return layers, fmt.Sprintf(`<g transform="%s">`, placed(ShadowScale, top)), "</g>", nil
}

// Option configures a Templates instance.
type Option func(*Templates)

// WithHighlight enables or disables the inner rim highlight.
func WithHighlight(on bool) Option {
	return func(t *Templates) { t.highlight = on }
}

// WithFlat marks the template as flat (disabling 3D shadow and glass sheen/rim).
func WithFlat(on bool) Option {
	return func(t *Templates) { t.flat = on }
}

// WithShadow enables or disables the 3D drop shadow finish (ignored when Flat is true).
func WithShadow(on bool) Option {
	return func(t *Templates) { t.shadow = on }
}

// WithStrength sets --finish-strength (0..100, default FinishStrength=50).
func WithStrength(strength float64) Option {
	return func(t *Templates) { t.strength = strength }
}

type templateCacheKey struct {
	tile     string
	glyph    string
	back     string
	ring     string
	gradient bool
	hasGlass bool
	glass    float64
}

// Templates caches painted variations of a single tile shape in a goroutine-safe map.
type Templates struct {
	path      string
	text      string
	gradient  bool
	highlight bool
	flat      bool
	shadow    bool
	strength  float64
	tones     [2]float64
	inset     float64

	mu      sync.RWMutex
	painted map[templateCacheKey]string
}

// NewTemplates loads and validates template name from fsys (defaulting to DefaultAssets).
func NewTemplates(fsys fs.FS, name string, gradient bool, opts ...Option) (*Templates, error) {
	path, text, err := ReadTemplate(fsys, name)
	if err != nil {
		return nil, err
	}
	inset, ok := InsetRadii[name]
	if !ok {
		inset = InsetDefault
	}
	t := &Templates{
		path:     path,
		text:     text,
		gradient: gradient,
		strength: FinishStrength,
		inset:    inset,
		painted:  make(map[templateCacheKey]string),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(t)
		}
	}
	if t.flat {
		t.shadow = false
	}
	scale := color.FinishScale(t.strength)
	t.tones = [2]float64{GradientTones[0] * scale, GradientTones[1] * scale}
	return t, nil
}

func (t *Templates) Path() string      { return t.path }
func (t *Templates) Text() string      { return t.text }
func (t *Templates) Gradient() bool    { return t.gradient }
func (t *Templates) Highlight() bool   { return t.highlight }
func (t *Templates) Flat() bool        { return t.flat }
func (t *Templates) Shadow() bool      { return t.shadow }
func (t *Templates) Strength() float64 { return t.strength }
func (t *Templates) Tones() [2]float64 { return t.tones }
func (t *Templates) Inset() float64    { return t.inset }

// Get returns the painted template SVG for tile, caching by effective visual parameters.
func (t *Templates) Get(tile color.Tile) (string, error) {
	ring := tile.Ring
	gradient := t.gradient && tile.Reach == 0
	isGlass := tile.HasGlass || tile.Glass > 0
	key := templateCacheKey{
		tile:     tile.Tile,
		glyph:    tile.Glyph,
		back:     tile.Back,
		ring:     ring,
		gradient: gradient,
		hasGlass: isGlass,
		glass:    tile.Glass,
	}

	t.mu.RLock()
	if cached, ok := t.painted[key]; ok {
		t.mu.RUnlock()
		return cached, nil
	}
	t.mu.RUnlock()

	var painted string
	var err error
	if isGlass {
		painted, err = t.renderGlass(tile, ring)
	} else {
		text := t.text
		var shine *[2]float64
		if t.highlight {
			top, bot, err := color.HighlightAlpha(tile.Tile, t.strength)
			if err != nil {
				return "", err
			}
			s := [2]float64{top, bot}
			shine = &s
		}
		if ring != "" || shine != nil {
			edge, err := EdgeMarkup(t.path, text, ring, shine, false)
			if err != nil {
				return "", err
			}
			text = strings.ReplaceAll(text, "@content", "@content"+edge)
		}
		painted, err = PaintTemplate(t.path, text, tile.Map(), gradient, t.tones)
	}
	if err != nil {
		return "", err
	}
	if t.shadow {
		painted, err = t.raised(painted, isGlass)
		if err != nil {
			return "", err
		}
	}

	t.mu.Lock()
	if existing, ok := t.painted[key]; ok {
		t.mu.Unlock()
		return existing, nil
	}
	t.painted[key] = painted
	t.mu.Unlock()
	return painted, nil
}

func (t *Templates) raised(painted string, glass bool) (string, error) {
	before, start, end, err := ShadowMarkup(t.path, t.text, t.strength, glass)
	if err != nil {
		return "", err
	}
	headLoc := svgHeadRE.FindStringIndex(painted)
	tailIdx := strings.LastIndex(painted, "</svg>")
	if headLoc == nil || tailIdx < 0 {
		return "", color.NewBuildError("%s: invalid painted template markup", t.path)
	}
	return painted[:headLoc[1]] + before + start + painted[headLoc[1]:tailIdx] + end + painted[tailIdx:], nil
}

func (t *Templates) renderGlass(tile color.Tile, ring string) (string, error) {
	text := t.text
	under, over := "", ""
	if !t.flat {
		shapes := TileShapeRE.FindAllString(text, -1)
		if len(shapes) == 0 {
			return "", color.NewBuildError(`%s: a glass tile needs the tile drawn by self-closing elements with fill="@tile"`, t.path)
		}
		var underB strings.Builder
		scale := color.FinishScale(t.strength)
		fmt.Fprintf(
			&underB,
			`<linearGradient id="%s" gradientUnits="userSpaceOnUse" x1="0" y1="0" x2="0" y2="%s">`+
				`<stop offset="0" stop-color="#fff" stop-opacity="%s"/>`+
				`<stop offset="%s" stop-color="#fff" stop-opacity="0"/></linearGradient>`,
			color.GlassSheenID,
			color.Fmt(color.Canvas),
			color.Fmt(color.GlassSheen(t.strength), 3),
			color.Fmt(GlassSheenFade),
		)
		sheenFill := fmt.Sprintf(`fill="url(#%s)"`, color.GlassSheenID)
		for _, s := range shapes {
			underB.WriteString(strings.ReplaceAll(s, `fill="@tile"`, sheenFill))
		}
		specular := math.Min(color.GlassSpecularCap, color.GlassSpecularBase*scale)
		fmt.Fprintf(
			&underB,
			`<linearGradient id="%s" gradientUnits="userSpaceOnUse" x1="0" y1="0" x2="0" y2="%s">`+
				`<stop offset="0" stop-color="#fff" stop-opacity="%s"/>`+
				`<stop offset="%s" stop-color="#fff" stop-opacity="0"/></linearGradient>`,
			color.GlassSpecularID,
			color.Fmt(color.Canvas),
			color.Fmt(specular, 3),
			color.Fmt(color.GlassSpecularFade),
		)
		specularFill := fmt.Sprintf(`fill="url(#%s)"`, color.GlassSpecularID)
		for _, s := range shapes {
			underB.WriteString(strings.ReplaceAll(s, `fill="@tile"`, specularFill))
		}
		under = underB.String()

		rim0 := math.RoundToEven(math.Min(GlassRimCap[0], GlassRim[0]*scale)*1000.0) / 1000.0
		rim1 := math.RoundToEven(math.Min(GlassRimCap[1], GlassRim[1]*scale)*1000.0) / 1000.0
		var rimPtr *[2]float64
		if rim0 > 0 {
			rim := [2]float64{rim0, rim1}
			rimPtr = &rim
		}
		var err error
		over, err = EdgeMarkup(t.path, text, ring, rimPtr, false)
		if err != nil {
			return "", err
		}
	} else if ring != "" {
		var err error
		over, err = EdgeMarkup(t.path, text, ring, nil, false)
		if err != nil {
			return "", err
		}
	}
	fillOpacity := fmt.Sprintf(`fill="@tile" fill-opacity="%s"`, color.Fmt(tile.Glass))
	text = strings.ReplaceAll(text, `fill="@tile"`, fillOpacity)
	text = strings.ReplaceAll(text, "@content", under+"@content"+over)
	return PaintTemplate(t.path, text, tile.Map(), false)
}

// SmallScale computes growth about the canvas center taking content spanning share of the canvas
// to its small-icon target span inside a tile shape of inset radius.
func SmallScale(share, inset float64, glyph bool) float64 {
	target := SmallFill
	if glyph {
		target = SmallGlyphSize
	}
	room := 2.0 * (inset - SmallMargin) / color.Canvas
	return math.Max(1.0, math.Min(target, room)/share)
}

// ReachScale computes growth about the canvas center placing content of reach at ReachMargin
// inside the tile inset (minus RingWidth when ring is true).
func ReachScale(reach float64, slot color.Slot, inset float64, ring bool) float64 {
	half := slot.Size / 2.0
	off := math.Hypot(slot.X+half-color.Canvas/2.0, slot.Y+half-color.Canvas/2.0)
	room := inset - ReachMargin
	if ring {
		room -= RingWidth
	}
	return math.Min(ReachScaleRange[1], math.Max(ReachScaleRange[0], room/(reach*half+off)))
}

// Grow wraps content in a scale transform centered on the 64x64 canvas.
func Grow(content string, scale float64) string {
	if scale == 1.0 {
		return content
	}
	shift := color.Fmt(color.Canvas / 2.0 * (1.0 - scale))
	return fmt.Sprintf(`<g transform="translate(%s %s) scale(%s)">%s</g>`, shift, shift, color.Fmt(scale, 6), content)
}

// Assemble inserts content at the @content placeholder in tmpl.
func Assemble(tmpl, content string) string {
	return strings.ReplaceAll(tmpl, "@content", content)
}
