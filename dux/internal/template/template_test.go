package template_test

import (
	"encoding/xml"
	"errors"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"

	duxicons "github.com/duxlabs-dev/dux-icons"
	"github.com/duxlabs-dev/dux-icons/internal/color"
	"github.com/duxlabs-dev/dux-icons/internal/template"
)

var testPalette = color.Palette{Tile: "#112233", Glyph: "#ffffff", Back: "#000000"}

func mustReadAsset(t *testing.T, rel string) string {
	t.Helper()
	data, err := fs.ReadFile(duxicons.Assets, rel)
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(data)
}

func assertValidXML(t *testing.T, doc string) *template.SVGElement {
	t.Helper()
	root, err := template.ParseSVGElements([]byte(doc))
	if err != nil {
		t.Fatalf("ParseSVGElements failed: %v\ndoc: %s", err, doc)
	}
	return root
}

func collectIDsAndURLRefs(root *template.SVGElement, doc string) (ids map[string]int, refs []string) {
	ids = make(map[string]int)
	var walk func(*template.SVGElement)
	walk = func(el *template.SVGElement) {
		if id := el.Attr("id"); id != "" {
			ids[id]++
		}
		for _, c := range el.Children {
			walk(c)
		}
	}
	walk(root)
	urlRE := regexp.MustCompile(`url\(#([^)]+)\)`)
	for _, m := range urlRE.FindAllStringSubmatch(doc, -1) {
		refs = append(refs, m[1])
	}
	return ids, refs
}

func TestShapesReadTemplateAndDirFS(t *testing.T) {
	shapes := template.Shapes(nil)
	if len(shapes) == 0 {
		t.Fatal("Shapes(nil) returned empty")
	}
	for _, want := range []string{"circle", "clover", "cookie", "hexagon", "rounded", "square", "squircle"} {
		found := false
		for _, got := range shapes {
			if got == want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("missing shipped shape %q in %v", want, shapes)
		}
		r, ok := template.InsetRadii[want]
		if !ok || r <= 0 || r > 32 {
			t.Errorf("InsetRadii[%q] = (%v, %v)", want, r, ok)
		}
	}
	if template.InsetRadii["circle"] != 31.0 {
		t.Fatalf("InsetRadii[circle] = %v, want 31.0", template.InsetRadii["circle"])
	}

	// Verify shipped templates load both flat and shaded.
	pal := color.Palette{Tile: "#6750a4", Glyph: "#ffffff", Back: "#473484"}.Map()
	for _, name := range shapes {
		for _, grad := range []bool{false, true} {
			painted, err := template.LoadTemplate(nil, name, pal, grad)
			if err != nil {
				t.Fatalf("LoadTemplate(%q, grad=%v): %v", name, grad, err)
			}
			root := assertValidXML(t, template.Assemble(painted, ""))
			if root.Attr("viewBox") != "0 0 64 64" {
				t.Errorf("%s viewBox = %q", name, root.Attr("viewBox"))
			}
		}
	}

	// Test os.DirFS on tests/fixtures.
	fixFS := os.DirFS(filepath.Join("..", "..", "tests", "fixtures"))
	fixShapes := template.Shapes(fixFS)
	if len(fixShapes) != 2 || fixShapes[0] != "circle" || fixShapes[1] != "square" {
		t.Fatalf("fixture shapes = %v, want [circle square]", fixShapes)
	}

	// Unknown shape and traversal names fail with *BuildError listing available shapes.
	if _, _, err := template.ReadTemplate(fixFS, "blob"); err == nil || !strings.Contains(err.Error(), "no shape 'blob'; there is circle, square") {
		t.Errorf("unexpected missing shape error: %v", err)
	}
	if _, _, err := template.ReadTemplate(fixFS, "../recipe"); err == nil {
		t.Errorf("bad shape name should fail")
	}

	// Invalid template validation cases in a temp DirFS.
	tmp := t.TempDir()
	tmplDir := filepath.Join(tmp, "src", "templates")
	if err := os.MkdirAll(tmplDir, 0o755); err != nil {
		t.Fatal(err)
	}
	badTemplates := map[string]string{
		"nocontent": `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 64 64"/>`,
		"noxlink":   `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64">@content</svg>`,
		"badvb":     `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 32 32">@content</svg>`,
		"badid":     `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 64 64"><g id="dx-x"/>@content</svg>`,
		"badcid":    `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 64 64"><g id="c-x"/>@content</svg>`,
	}
	for name, body := range badTemplates {
		if err := os.WriteFile(filepath.Join(tmplDir, name+".svg"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		_, _, err := template.ReadTemplate(os.DirFS(tmp), name)
		var be *color.BuildError
		if !errors.As(err, &be) {
			t.Errorf("%s: expected *BuildError, got %v", name, err)
		}
	}
}

func TestPaintTemplateHexURLAndMasks(t *testing.T) {
	raw := `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 64 64">` +
		`<defs><mask id="m"><rect width="64" height="64" fill="#fff"/></mask></defs>` +
		`<rect width="64" height="64" fill="@tile" mask="url(#m)" style="stroke:#abc;color:#123456}"/>` +
		`<circle cx="32" cy="32" r="8" fill="@glyph" stroke="@back"/>@content</svg>`
	pal := map[string]string{"tile": "#6750a4", "glyph": "#ffffff", "back": "#473484"}
	painted, err := template.PaintTemplate("test.svg", raw, pal, true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(painted, `fill="url(#dx-fill)"`) {
		t.Errorf("gradient tile fill missing: %s", painted)
	}
	if !strings.Contains(painted, `<mask id="m"><rect width="64" height="64" fill="#fff"/></mask>`) {
		t.Errorf("mask altered: %s", painted)
	}
	if !strings.Contains(painted, `mask="url(#m)"`) {
		t.Errorf("url(#m) altered: %s", painted)
	}
	if !strings.Contains(painted, `style="stroke:#abc;color:#123456}"`) {
		t.Errorf("#rgb / #rrggbb style altered: %s", painted)
	}
	if !strings.Contains(painted, `fill="#ffffff" stroke="#473484"`) {
		t.Errorf("tokens not painted: %s", painted)
	}

	// Unresolved stray token fails, while email/entity-@ forms do not.
	withStray := strings.ReplaceAll(raw, "@content", "@content @unknown")
	if _, err := template.PaintTemplate("test.svg", withStray, pal, false); err == nil || !strings.Contains(err.Error(), "@unknown") {
		t.Errorf("expected stray token error, got %v", err)
	}
	withSafeAt := strings.ReplaceAll(raw, "@content", `<text data="foo@bar &@ent">@content</text>`)
	if _, err := template.PaintTemplate("test.svg", withSafeAt, pal, false); err != nil {
		t.Errorf("email/entity @ triggered stray error: %v", err)
	}
}

func TestHighlightAndShadowFinish(t *testing.T) {
	ringedTile := color.Tile{
		Tile:  testPalette.Tile,
		Glyph: testPalette.Glyph,
		Back:  testPalette.Back,
		Ring:  "#ff0000",
	}
	for _, shape := range template.Shapes(nil) {
		tmpls, err := template.NewTemplates(nil, shape, true, template.WithHighlight(true))
		if err != nil {
			t.Fatal(err)
		}
		painted, err := tmpls.Get(ringedTile)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(painted, `<mask id="dx-shape"`) != 1 {
			t.Errorf("%s: expected 1 dx-shape mask", shape)
		}
		if strings.Contains(painted, "clip-path") || strings.Contains(painted, "filter") {
			t.Errorf("%s: forbidden clip-path or filter in %s", shape, painted)
		}
		root := assertValidXML(t, template.Assemble(painted, ""))
		var group *template.SVGElement
		for _, c := range root.Children {
			if c.Local == "g" && c.Attr("mask") == "url(#dx-shape)" {
				group = c
				break
			}
		}
		if group == nil {
			t.Fatalf("%s: missing <g mask=\"url(#dx-shape)\">", shape)
		}
		var strokes []string
		var grad *template.SVGElement
		for _, c := range group.Children {
			if s := c.Attr("stroke"); s != "" {
				strokes = append(strokes, s)
			}
			if c.Local == "linearGradient" {
				grad = c
			}
		}
		if len(strokes) == 0 || len(strokes)%2 != 0 {
			t.Fatalf("%s: unexpected stroke count %v", shape, strokes)
		}
		half := len(strokes) / 2
		for i := 0; i < half; i++ {
			if strokes[i] != "#ff0000" {
				t.Errorf("%s: stroke[%d] = %q, want #ff0000", shape, i, strokes[i])
			}
			if strokes[i+half] != "url(#dx-shine)" {
				t.Errorf("%s: stroke[%d] = %q, want url(#dx-shine)", shape, i+half, strokes[i+half])
			}
		}
		if grad == nil || grad.Attr("gradientUnits") != "userSpaceOnUse" || grad.Attr("y1") != "0" || grad.Attr("y2") != "64" {
			t.Fatalf("%s: invalid highlight gradient %+v", shape, grad)
		}
		firstStop := grad.Children[0]
		lastStop := grad.Children[len(grad.Children)-1]
		if firstStop.Attr("stop-color") != "#fff" || firstStop.Attr("stop-opacity") != color.Fmt(template.HighlightTop[0]) {
			t.Errorf("%s: first stop = %+v", shape, firstStop.Attrs)
		}
		if lastStop.Attr("stop-color") != "#000" || lastStop.Attr("stop-opacity") != color.Fmt(template.HighlightShade) {
			t.Errorf("%s: last stop = %+v", shape, lastStop.Attrs)
		}
		if strings.Index(painted, "@content") >= strings.Index(painted, "dx-shine") {
			t.Errorf("%s: highlight must come after @content", shape)
		}
	}

	// Light tile takes fainter highlight.
	fixFS := os.DirFS(filepath.Join("..", "..", "tests", "fixtures"))
	circleTmpl, err := template.NewTemplates(fixFS, "circle", false, template.WithHighlight(true))
	if err != nil {
		t.Fatal(err)
	}
	deep, _ := circleTmpl.Get(color.Tile{Tile: testPalette.Tile, Glyph: testPalette.Glyph, Back: testPalette.Back})
	light, _ := circleTmpl.Get(color.Tile{Tile: "#dde8ff", Glyph: testPalette.Glyph, Back: testPalette.Back})
	if !strings.Contains(deep, `stop-opacity="`+color.Fmt(template.HighlightTop[0])+`"`) {
		t.Errorf("deep tile missing top opacity: %s", deep)
	}
	if !strings.Contains(light, `stop-opacity="`+color.Fmt(template.HighlightTop[1])+`"`) {
		t.Errorf("light tile missing top opacity: %s", light)
	}
	if a0, _, _ := color.HighlightAlpha("#000000"); a0 != 0.2 {
		t.Errorf("HighlightAlpha(#000000)[0] = %v, want 0.2", a0)
	}
	if a0, _, _ := color.HighlightAlpha("#ffffff"); a0 != 0.1 {
		t.Errorf("HighlightAlpha(#ffffff)[0] = %v, want 0.1", a0)
	}

	// Finish strength scaling.
	for _, sc := range [][2]float64{{0.0, 0.0}, {50.0, 1.0}, {100.0, 2.0}} {
		tm, err := template.NewTemplates(fixFS, "circle", true, template.WithHighlight(true), template.WithStrength(sc[0]))
		if err != nil {
			t.Fatal(err)
		}
		wantTones := [2]float64{template.GradientTones[0] * sc[1], template.GradientTones[1] * sc[1]}
		if tm.Tones() != wantTones {
			t.Errorf("strength %v tones = %v, want %v", sc[0], tm.Tones(), wantTones)
		}
		top, shade, _ := color.HighlightAlpha("#000000", sc[0])
		if top != math.RoundToEven(template.HighlightTop[0]*sc[1]*1000)/1000 {
			t.Errorf("strength %v top = %v", sc[0], top)
		}
		if shade != math.RoundToEven(template.HighlightShade*sc[1]*1000)/1000 {
			t.Errorf("strength %v shade = %v", sc[0], shade)
		}
	}
	if capped, _, _ := color.HighlightAlpha("#000000", 900.0); capped != template.HighlightCap[0] {
		t.Errorf("capped highlight = %v, want %v", capped, template.HighlightCap[0])
	}

	// 3D shadow finish.
	shadowed, err := template.NewTemplates(fixFS, "circle", true, template.WithHighlight(true), template.WithShadow(true))
	if err != nil {
		t.Fatal(err)
	}
	baseTile := color.Tile{Tile: testPalette.Tile, Glyph: testPalette.Glyph, Back: testPalette.Back}
	pShadow, err := shadowed.Get(baseTile)
	if err != nil {
		t.Fatal(err)
	}
	assertValidXML(t, template.Assemble(pShadow, ""))
	if strings.Count(pShadow, `fill="#000"`) != template.ShadowLayers {
		t.Errorf("expected %d shadow layers in %s", template.ShadowLayers, pShadow)
	}
	scaleMarker := "scale(" + color.Fmt(template.ShadowScale, 4) + ")"
	groupIdx := strings.Index(pShadow, scaleMarker)
	if strings.LastIndex(pShadow, `fill="#000"`) >= groupIdx || groupIdx >= strings.Index(pShadow, "@content") {
		t.Errorf("shadow / scale / @content order wrong: %s", pShadow)
	}
	if strings.Contains(pShadow, color.ShadowID) {
		t.Errorf("opaque tile should not carry dx-drop mask")
	}

	glassTile := baseTile
	glassTile.Glass = 0.5
	glassTile.HasGlass = true
	pGlassShadow, err := shadowed.Get(glassTile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pGlassShadow, `mask="url(#`+color.ShadowID+`)"`) {
		t.Errorf("glass tile should mask shadow outside tile: %s", pGlassShadow)
	}

	flatShadowed, _ := template.NewTemplates(fixFS, "circle", true, template.WithHighlight(true), template.WithFlat(true), template.WithShadow(true))
	if pFlat, _ := flatShadowed.Get(baseTile); strings.Contains(pFlat, `fill="#000"`) {
		t.Errorf("flat template must omit shadow")
	}
	zeroShadowed, _ := template.NewTemplates(fixFS, "circle", true, template.WithShadow(true), template.WithStrength(0.0))
	if pZero, _ := zeroShadowed.Get(baseTile); strings.Contains(pZero, `fill="#000"`) {
		t.Errorf("strength 0 template must omit shadow")
	}

	// Clear glass (strength 0) has no rim.
	clearTmpl, _ := template.NewTemplates(fixFS, "circle", false, template.WithStrength(0.0))
	clearGlass, _ := color.Glass(baseTile, 0.0)
	if pClear, _ := clearTmpl.Get(clearGlass); strings.Contains(pClear, color.HighlightID) {
		t.Errorf("clear glass should have no highlight rim: %s", pClear)
	}

	// Without highlight or ring, Templates.Get matches LoadTemplate.
	plainTmpl, _ := template.NewTemplates(fixFS, "circle", false)
	plain, _ := plainTmpl.Get(baseTile)
	loaded, _ := template.LoadTemplate(fixFS, "circle", baseTile.Map(), false)
	if plain != loaded || strings.Contains(plain, "dx-shape") {
		t.Errorf("plain template mismatch")
	}
	ring1, _ := template.RingMarkup("x", `<circle r="32" fill="@tile"/>`, "#f00")
	edge1, _ := template.EdgeMarkup("x", `<circle r="32" fill="@tile"/>`, "#f00", nil, false)
	if ring1 != edge1 {
		t.Errorf("RingMarkup != EdgeMarkup: %q vs %q", ring1, edge1)
	}
}

func TestTileShapeRingReachAndSmallScale(t *testing.T) {
	fixFS := os.DirFS(filepath.Join("..", "..", "tests", "fixtures"))
	circleTmpls, _ := template.NewTemplates(fixFS, "circle", false)
	ringed, err := circleTmpls.Get(color.Tile{Tile: "#112233", Glyph: "#ffffff", Back: "#000000", Ring: "#ff0000"})
	if err != nil {
		t.Fatal(err)
	}
	wantRing := `@content<mask id="dx-shape" maskUnits="userSpaceOnUse" x="0" y="0" width="64" height="64">` +
		`<circle cx="32" cy="32" r="32" fill="#fff"/></mask>` +
		`<g mask="url(#dx-shape)"><circle cx="32" cy="32" r="32" fill="none" stroke="#ff0000" stroke-width="6"/></g>`
	if !strings.Contains(ringed, wantRing) {
		t.Errorf("ring markup mismatch:\ngot:  %s\nwant: %s", ringed, wantRing)
	}
	if strings.Contains(ringed, "clip") {
		t.Errorf("unexpected clip in %s", ringed)
	}
	assertValidXML(t, template.Assemble(ringed, ""))

	// Hexagon ring keeps gradient.
	hexTmpls, _ := template.NewTemplates(nil, "hexagon", true)
	hexRinged, err := hexTmpls.Get(color.Tile{Tile: "#112233", Glyph: "#ffffff", Back: "#000000", Ring: "#ff0000"})
	if err != nil {
		t.Fatal(err)
	}
	dMatch := regexp.MustCompile(`<path d="([^"]+)" fill="url\(#dx-fill\)"/>`).FindStringSubmatch(hexRinged)
	if dMatch == nil {
		t.Fatalf("hexagon gradient path missing: %s", hexRinged)
	}
	if !strings.Contains(hexRinged, `height="64"><path d="`+dMatch[1]+`" fill="#fff"/></mask>`) {
		t.Errorf("hexagon ring mask missing")
	}

	// Non-self-closing @tile rejects ring.
	tmp := t.TempDir()
	_ = os.MkdirAll(filepath.Join(tmp, "src", "templates"), 0o755)
	_ = os.WriteFile(
		filepath.Join(tmp, "src", "templates", "odd.svg"),
		[]byte(`<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 64 64"><circle cx="32" cy="32" r="32" fill="@tile"></circle>@content</svg>`),
		0o644,
	)
	oddTmpls, err := template.NewTemplates(os.DirFS(tmp), "odd", false)
	if err != nil || oddTmpls.Inset() != template.InsetDefault {
		t.Fatalf("odd template load = (%v, %v)", oddTmpls, err)
	}
	if _, err := oddTmpls.Get(color.Tile{Tile: "#112233", Glyph: "#ffffff", Back: "#000000", Ring: "#ff0000"}); err == nil {
		t.Errorf("non-self-closing @tile should reject ring")
	}

	// Reach drops gradient.
	gradCircle, _ := template.NewTemplates(fixFS, "circle", true)
	if flat, _ := gradCircle.Get(color.Tile{Tile: "#112233", Glyph: "#ffffff", Back: "#000000", Reach: 0.75}); strings.Contains(flat, "dx-fill") || !strings.Contains(flat, `fill="#112233"`) {
		t.Errorf("reach did not drop gradient: %s", flat)
	}

	// ReachScale & Grow.
	app, _ := color.NewSlot(0.16, [2]float64{0, 0})
	half := 32.0 * (1.0 - 2.0*0.16)
	if got := template.ReachScale(0.75, app, 32.0, false); math.Abs(got-(32.0-2.0)/(0.75*half)) > 1e-9 {
		t.Errorf("ReachScale = %v", got)
	}
	if got := template.ReachScale(0.75, app, 32.0, true); math.Abs(got-(32.0-5.0)/(0.75*half)) > 1e-9 {
		t.Errorf("ReachScale(ring) = %v", got)
	}
	if got := template.ReachScale(1.5, app, 32.0, false); got != 1.0 {
		t.Errorf("ReachScale(1.5) = %v, want 1.0", got)
	}
	if got := template.ReachScale(0.1, app, 32.0, false); got != 2.0 {
		t.Errorf("ReachScale(0.1) = %v, want 2.0", got)
	}
	moved, _ := color.NewSlot(0.16, [2]float64{0.0, -1.6})
	if got := template.ReachScale(0.75, moved, 32.0, false); math.Abs(got-30.0/(0.75*half+1.6)) > 1e-9 {
		t.Errorf("ReachScale(moved) = %v", got)
	}
	if got := template.Grow("<g/>", 1.0); got != "<g/>" {
		t.Errorf("Grow(1.0) = %q", got)
	}
	if got := template.Grow("<g/>", 1.5); got != `<g transform="translate(-16 -16) scale(1.5)"><g/></g>` {
		t.Errorf("Grow(1.5) = %q", got)
	}

	// SmallScale bounds across all shipped shapes.
	if got := template.SmallScale(0.82, 32.0, false); got != 1.0 {
		t.Errorf("SmallScale(0.82) = %v, want 1.0", got)
	}
	if got := template.SmallScale(color.GlyphSize, 32.0, true); math.Abs(got-0.72/0.58) > 1e-9 {
		t.Errorf("SmallScale(glyph) = %v", got)
	}
}

func TestColorIconAndColorFolder(t *testing.T) {
	pal := color.Palette{Tile: "#69b2ff", Glyph: "#003258", Back: "#4b8dd6"}

	// Fixture folder & mimetype color icons.
	fixFolder, err := os.ReadFile(filepath.Join("..", "..", "tests", "fixtures", "src", "own", "places", "folder.svg"))
	if err != nil {
		t.Fatal(err)
	}
	folderOut, err := template.ColorIcon(string(fixFolder), "places", "folder", pal, nil)
	if err != nil {
		t.Fatal(err)
	}
	root := assertValidXML(t, folderOut)
	for _, banned := range []string{"clip-path", "clipPath", "<filter", "<style", "<text"} {
		if strings.Contains(folderOut, banned) {
			t.Errorf("folderOut contains banned %q", banned)
		}
	}
	if !strings.Contains(folderOut, `<g id="dx-content" transform="translate(0 0) scale(1)">`) {
		t.Errorf("folder transform unexpected: %s", folderOut)
	}
	tones, _ := color.ColorTonesFor("places", "folder", pal, color.FolderTones, nil)
	for _, part := range []string{"back", "front"} {
		d := template.Folders["closed"].Back
		if part == "front" {
			d = template.Folders["closed"].Front
		}
		wantMask := `<mask id="c-m-` + part + `" maskUnits="userSpaceOnUse" x="0" y="0" width="64" height="64"><path d="` + d + `" fill="#fff"/></mask>`
		if !strings.Contains(folderOut, wantMask) {
			t.Errorf("missing %s mask in %s", part, folderOut)
		}
	}
	if !strings.Contains(folderOut, `<path fill="url(#c-cut)" d="M5 11h6v2H5z"/>`) {
		t.Errorf("missing cut-out mark gradient in %s", folderOut)
	}
	if !strings.Contains(folderOut, `<g transform="translate(32 39) scale(2.65) translate(-12 -13.75)">`) {
		t.Errorf("missing folder mark group in %s", folderOut)
	}
	if !strings.Contains(folderOut, `stop-color="`+tones["shadow"]+`" stop-opacity="0.34"`) {
		t.Errorf("missing shadow stop in %s", folderOut)
	}
	// Verify c-cut endpoints map back to c-front endpoints.
	gradEnds := func(id string) [4]float64 {
		re := regexp.MustCompile(`<linearGradient id="` + id + `" [^>]*x1="([^"]+)" y1="([^"]+)" x2="([^"]+)" y2="([^"]+)"`)
		m := re.FindStringSubmatch(folderOut)
		if m == nil {
			t.Fatalf("missing gradient %s", id)
		}
		var out [4]float64
		for i := 0; i < 4; i++ {
			out[i], _ = strconv.ParseFloat(m[i+1], 64)
		}
		return out
	}
	cut := gradEnds("c-cut")
	front := gradEnds("c-front")
	for i := 0; i < 4; i++ {
		from := template.FolderMarkFrom[i%2]
		to := template.FolderMarkTo[i%2]
		moved := (cut[i]-from)*template.FolderMarkScale + to
		if math.Abs(moved-front[i]) > 0.001 {
			t.Errorf("c-cut[%d] moved=%v != c-front[%d]=%v", i, moved, i, front[i])
		}
	}
	ids, refs := collectIDsAndURLRefs(root, folderOut)
	for id, count := range ids {
		if count != 1 {
			t.Errorf("duplicate id %q", id)
		}
		if id != "dx-content" && !strings.HasPrefix(id, "c-") {
			t.Errorf("unprefixed id %q", id)
		}
	}
	for _, ref := range refs {
		if ids[ref] == 0 {
			t.Errorf("unresolved url(#%s)", ref)
		}
	}

	// Mimetype text-x-generic rim mask & scale check.
	fixPage, err := os.ReadFile(filepath.Join("..", "..", "tests", "fixtures", "src", "own", "mimetypes", "text-x-generic.svg"))
	if err != nil {
		t.Fatal(err)
	}
	pageOut, err := template.ColorIcon(string(fixPage), "mimetypes", "text-x-generic", pal, nil)
	if err != nil {
		t.Fatal(err)
	}
	assertValidXML(t, pageOut)
	if strings.Contains(pageOut, "clip-path") || strings.Contains(pageOut, "clipPath") {
		t.Errorf("pageOut contains clipPath")
	}
	scaleM := regexp.MustCompile(`<g id="dx-content" transform="[^"]*scale\(([\d.]+)\)`).FindStringSubmatch(pageOut)
	if scaleM == nil {
		t.Fatalf("scale not found in %s", pageOut)
	}
	scale, _ := strconv.ParseFloat(scaleM[1], 64)
	if scale*24 <= 64 {
		t.Errorf("expected scale*24 > 64, got %v", scale*24)
	}
	strokeM := regexp.MustCompile(`<path [^>]*stroke-width="([\d.]+)"[^>]*mask="url\(#c-rim0\)"`).FindStringSubmatch(pageOut)
	if strokeM == nil {
		t.Fatalf("rim0 stroke missing in %s", pageOut)
	}
	sw, _ := strconv.ParseFloat(strokeM[1], 64)
	if math.Abs(sw*scale-2*template.ColorRim) > 0.01 {
		t.Errorf("rim stroke width*scale = %v, want %v", sw*scale, 2*template.ColorRim)
	}

	// Run ColorIcon on EVERY shipped src/own/{places,mimetypes,status}/*.svg file.
	for _, ctx := range []string{"places", "mimetypes", "status"} {
		entries, err := fs.ReadDir(duxicons.Assets, "src/own/"+ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".svg") {
				continue
			}
			name := strings.TrimSuffix(e.Name(), ".svg")
			src := mustReadAsset(t, "src/own/"+ctx+"/"+e.Name())
			out, err := template.ColorIcon(src, ctx, name, pal, nil)
			if err != nil {
				t.Fatalf("ColorIcon(%s/%s): %v", ctx, name, err)
			}
			if strings.Contains(out, "clip-path") || strings.Contains(out, "clipPath") {
				t.Errorf("%s/%s: must never use clip-path", ctx, name)
			}
			if regexp.MustCompile(`@[a-z]`).MatchString(out) {
				t.Errorf("%s/%s: unresolved token in %s", ctx, name, out)
			}
			r := assertValidXML(t, out)
			if r.Attr("viewBox") != "0 0 64 64" {
				t.Errorf("%s/%s: viewBox = %q", ctx, name, r.Attr("viewBox"))
			}
			ids, refs := collectIDsAndURLRefs(r, out)
			for id, count := range ids {
				if count != 1 || (id != "dx-content" && !strings.HasPrefix(id, "c-")) {
					t.Errorf("%s/%s: bad id %q (count=%d)", ctx, name, id, count)
				}
			}
			for _, ref := range refs {
				if ids[ref] == 0 {
					t.Errorf("%s/%s: unresolved ref #%s", ctx, name, ref)
				}
			}
			rule := template.ColorRuleFor(ctx + "/" + name)
			if rule.Folder != "" {
				if !strings.Contains(out, `<mask id="c-m-front" maskUnits="userSpaceOnUse"`) {
					t.Errorf("%s/%s: missing c-m-front mask", ctx, name)
				}
			} else if name != "start-here" {
				if !regexp.MustCompile(`<mask id="c-rim\d+" maskUnits="userSpaceOnUse"`).MatchString(out) {
					t.Errorf("%s/%s: missing c-rim mask", ctx, name)
				}
			}
		}
	}

	// Open folder uses open paths and cavity/paper2.
	openOut, err := template.ColorIcon(mustReadAsset(t, "src/own/status/folder-open.svg"), "status", "folder-open", pal, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(openOut, template.FolderOpenFront) || !strings.Contains(openOut, `fill="url(#c-cavity)"`) || !strings.Contains(openOut, `fill="url(#c-paper2)"`) {
		t.Errorf("open folder missing expected open layers: %s", openOut)
	}
	if strings.Contains(openOut, template.FolderFront) {
		t.Errorf("open folder should not contain closed front path")
	}

	// Package marks stay inside rim via c-marks mask.
	pkgOut, err := template.ColorIcon(mustReadAsset(t, "src/own/mimetypes/package-x-generic.svg"), "mimetypes", "package-x-generic", pal, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pkgOut, `<g mask="url(#c-marks)">`) {
		t.Errorf("package-x-generic missing c-marks mask: %s", pkgOut)
	}

	// Folder color tint overrides (e.g. red on gray theme).
	redSpec := color.FolderColors["red"]
	redFolder, err := template.ColorIcon(string(fixFolder), "places", "folder", color.Palette{Tile: "#9e9e9e"}, &redSpec)
	if err != nil {
		t.Fatal(err)
	}
	backMatch := regexp.MustCompile(`id="c-back"[^>]*><stop offset="0" stop-color="(#[0-9a-f]{6})"`).FindStringSubmatch(redFolder)
	if backMatch == nil {
		t.Fatalf("missing c-back stop in %s", redFolder)
	}
	lch, _ := color.LCHOf(backMatch[1])
	if lch[1] <= 6 || math.Abs(lch[2]-redSpec.Hue) > 20 {
		t.Errorf("red folder back LCH = %v", lch)
	}

	// Exact byte-for-byte lengths for reference color icons.
	wantLens := []struct {
		ctx, name string
		bytes     int
	}{
		{"places", "folder", 2452},
		{"status", "folder-open", 3115},
		{"places", "user-trash", 1014},
		{"status", "user-trash-full", 1595},
		{"places", "network-workgroup", 1918},
		{"places", "user-bookmarks", 1368},
		{"places", "start-here", 884},
		{"places", "folder-remote", 2988},
		{"mimetypes", "package-x-generic", 1614},
		{"mimetypes", "text-x-generic", 1593},
	}
	for _, wl := range wantLens {
		src := mustReadAsset(t, "src/own/"+wl.ctx+"/"+wl.name+".svg")
		out, err := template.ColorIcon(src, wl.ctx, wl.name, pal, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(out) != wl.bytes {
			t.Errorf("ColorIcon(%s/%s) len = %d, want %d\n%s", wl.ctx, wl.name, len(out), wl.bytes, out)
		}
	}

	circleShadow, err := template.NewTemplates(nil, "circle", true, template.WithHighlight(true), template.WithShadow(true))
	if err != nil {
		t.Fatal(err)
	}
	gotCircle, err := circleShadow.Get(color.Tile{Tile: "#6750a4", Glyph: "#ffffff", Back: "#473484", Ring: "#ff0000"})
	if err != nil {
		t.Fatal(err)
	}
	wantCircle := `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 64 64"><g transform="translate(32 31.5) scale(0.91) translate(-32 -32)" opacity="0.0577"><circle cx="32" cy="32" r="31" fill="#000"/></g><g transform="translate(32 31.5) scale(0.92) translate(-32 -32)" opacity="0.0577"><circle cx="32" cy="32" r="31" fill="#000"/></g><g transform="translate(32 31.5) scale(0.93) translate(-32 -32)" opacity="0.0577"><circle cx="32" cy="32" r="31" fill="#000"/></g><g transform="translate(32 31.5) scale(0.94) translate(-32 -32)" opacity="0.0577"><circle cx="32" cy="32" r="31" fill="#000"/></g><g transform="translate(32 31.5) scale(0.95) translate(-32 -32)" opacity="0.0577"><circle cx="32" cy="32" r="31" fill="#000"/></g><g transform="translate(32 31.5) scale(0.96) translate(-32 -32)" opacity="0.0577"><circle cx="32" cy="32" r="31" fill="#000"/></g><g transform="translate(32 30) scale(0.9) translate(-32 -32)"><linearGradient id="dx-fill" gradientUnits="userSpaceOnUse" x1="0" y1="0" x2="0" y2="64"><stop offset="0" stop-color="#7c63ba"/><stop offset="1" stop-color="#4d3989"/></linearGradient>` + "\n  " + `<circle cx="32" cy="32" r="31" fill="url(#dx-fill)"/>` + "\n  " + `@content<mask id="dx-shape" maskUnits="userSpaceOnUse" x="0" y="0" width="64" height="64"><circle cx="32" cy="32" r="31" fill="#fff"/></mask><g mask="url(#dx-shape)"><circle cx="32" cy="32" r="31" fill="none" stroke="#ff0000" stroke-width="6"/><linearGradient id="dx-shine" gradientUnits="userSpaceOnUse" x1="0" y1="0" x2="0" y2="64"><stop offset="0" stop-color="#fff" stop-opacity="0.2"/><stop offset="0.55" stop-color="#fff" stop-opacity="0"/><stop offset="0.55" stop-color="#000" stop-opacity="0"/><stop offset="1" stop-color="#000" stop-opacity="0.09"/></linearGradient><circle cx="32" cy="32" r="31" fill="none" stroke="url(#dx-shine)" stroke-width="3"/></g>` + "\n" + `</g></svg>` + "\n"
	if gotCircle != wantCircle {
		t.Errorf("circle template mismatch:\ngot:  %q\nwant: %q", gotCircle, wantCircle)
	}
	gotGlass, err := circleShadow.Get(color.Tile{Tile: "#1f578a", Glyph: "#e5efff", Back: "#0a4170", Glass: 0.3, HasGlass: true, Ring: "#ff0000"})
	if err != nil {
		t.Fatal(err)
	}
	wantGlass := `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 64 64"><mask id="dx-drop" maskUnits="userSpaceOnUse" x="0" y="0" width="64" height="64"><rect width="64" height="64" fill="#fff"/><g transform="translate(32 30) scale(0.9) translate(-32 -32)"><circle cx="32" cy="32" r="31" fill="#000"/></g></mask><g mask="url(#dx-drop)"><g transform="translate(32 31.5) scale(0.91) translate(-32 -32)" opacity="0.0577"><circle cx="32" cy="32" r="31" fill="#000"/></g><g transform="translate(32 31.5) scale(0.92) translate(-32 -32)" opacity="0.0577"><circle cx="32" cy="32" r="31" fill="#000"/></g><g transform="translate(32 31.5) scale(0.93) translate(-32 -32)" opacity="0.0577"><circle cx="32" cy="32" r="31" fill="#000"/></g><g transform="translate(32 31.5) scale(0.94) translate(-32 -32)" opacity="0.0577"><circle cx="32" cy="32" r="31" fill="#000"/></g><g transform="translate(32 31.5) scale(0.95) translate(-32 -32)" opacity="0.0577"><circle cx="32" cy="32" r="31" fill="#000"/></g><g transform="translate(32 31.5) scale(0.96) translate(-32 -32)" opacity="0.0577"><circle cx="32" cy="32" r="31" fill="#000"/></g></g><g transform="translate(32 30) scale(0.9) translate(-32 -32)">` + "\n  " + `<circle cx="32" cy="32" r="31" fill="#1f578a" fill-opacity="0.3"/>` + "\n  " + `<linearGradient id="dx-sheen" gradientUnits="userSpaceOnUse" x1="0" y1="0" x2="0" y2="64"><stop offset="0" stop-color="#fff" stop-opacity="0.28"/><stop offset="0.6" stop-color="#fff" stop-opacity="0"/></linearGradient><circle cx="32" cy="32" r="31" fill="url(#dx-sheen)"/><linearGradient id="dx-specular" gradientUnits="userSpaceOnUse" x1="0" y1="0" x2="0" y2="64"><stop offset="0" stop-color="#fff" stop-opacity="0.16"/><stop offset="0.12" stop-color="#fff" stop-opacity="0"/></linearGradient><circle cx="32" cy="32" r="31" fill="url(#dx-specular)"/>@content<mask id="dx-shape" maskUnits="userSpaceOnUse" x="0" y="0" width="64" height="64"><circle cx="32" cy="32" r="31" fill="#fff"/></mask><g mask="url(#dx-shape)"><circle cx="32" cy="32" r="31" fill="none" stroke="#ff0000" stroke-width="6"/><linearGradient id="dx-shine" gradientUnits="userSpaceOnUse" x1="0" y1="0" x2="0" y2="64"><stop offset="0" stop-color="#fff" stop-opacity="0.68"/><stop offset="0.55" stop-color="#fff" stop-opacity="0"/><stop offset="0.55" stop-color="#000" stop-opacity="0"/><stop offset="1" stop-color="#000" stop-opacity="0.18"/></linearGradient><circle cx="32" cy="32" r="31" fill="none" stroke="url(#dx-shine)" stroke-width="3"/></g>` + "\n" + `</g></svg>` + "\n"
	if gotGlass != wantGlass {
		t.Errorf("glass template mismatch:\ngot:  %q\nwant: %q", gotGlass, wantGlass)
	}
}

func TestTemplatesConcurrentCache(t *testing.T) {
	tmpls, err := template.NewTemplates(nil, "squircle", true, template.WithHighlight(true), template.WithShadow(true))
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for g := 0; g < 10; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				hex := color.LCH(float64(30+(i%5)*10), 35.0, float64((id*40+i*15)%360))
				tile := color.Tile{
					Tile:     hex,
					Glyph:    "#ffffff",
					Back:     "#000000",
					Ring:     "#ff0000",
					HasGlass: i%2 == 0,
					Glass:    0.5,
				}
				got, err := tmpls.Get(tile)
				if err != nil {
					t.Errorf("Get failed: %v", err)
					return
				}
				if _, err := xml.Marshal(got); err != nil {
					t.Errorf("unexpected error: %v", err)
				}
			}
		}(g)
	}
	wg.Wait()
}
