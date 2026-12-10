package ink

import (
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/duxlabs-dev/dux-icons/internal/color"
	"github.com/duxlabs-dev/dux-icons/internal/raster"
	"github.com/duxlabs-dev/dux-icons/internal/template"
)

var (
	transformRE = regexp.MustCompile(`translate\(([-\d.]+) ([-\d.]+)\) scale\(([-\d.]+)\)`)
	numberRE    = regexp.MustCompile(`[-+]?(?:\d+\.?\d*|\.\d+)(?:[eE][-+]?\d+)?`)
)

func rgbaGrid(t *testing.T, size int, paint func(x, y int) [4]uint8) *raster.InkGrid {
	t.Helper()
	pix := make([]byte, size*size*4)
	off := 0
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			c := paint(x, y)
			pix[off], pix[off+1], pix[off+2], pix[off+3] = c[0], c[1], c[2], c[3]
			off += 4
		}
	}
	pngBytes, err := raster.EncodePNG(size, size, pix)
	if err != nil {
		t.Fatalf("EncodePNG: %v", err)
	}
	r, err := raster.DecodeRaster(pngBytes)
	if err != nil {
		t.Fatalf("DecodeRaster: %v", err)
	}
	return raster.RasterGrid(r)
}

func rounded(x, y, size int, inset, radius float64) bool {
	if float64(x) < inset || float64(x) >= float64(size)-inset ||
		float64(y) < inset || float64(y) >= float64(size)-inset {
		return false
	}
	lo := inset + radius
	hi := float64(size) - inset - radius
	px, py := float64(x)+0.5, float64(y)+0.5
	cx := math.Min(math.Max(px, lo), hi)
	cy := math.Min(math.Max(py, lo), hi)
	return math.Hypot(px-cx, py-cy) <= radius
}

func platedPaint(size int, plate, mark [4]uint8, half, inset float64) func(x, y int) [4]uint8 {
	return func(x, y int) [4]uint8 {
		if !rounded(x, y, size, inset, 12) {
			return [4]uint8{0, 0, 0, 0}
		}
		if math.Abs(float64(x)+0.5-float64(size)/2.0) <= half &&
			math.Abs(float64(y)+0.5-float64(size)/2.0) <= half {
			return mark
		}
		return plate
	}
}

func parseTransform(t *testing.T, content string) (tx, ty, scale float64) {
	t.Helper()
	m := transformRE.FindStringSubmatch(content)
	if m == nil {
		t.Fatalf("missing translate/scale transform in %q", content)
	}
	var err error
	if tx, err = strconv.ParseFloat(m[1], 64); err != nil {
		t.Fatalf("bad tx %q: %v", m[1], err)
	}
	if ty, err = strconv.ParseFloat(m[2], 64); err != nil {
		t.Fatalf("bad ty %q: %v", m[2], err)
	}
	if scale, err = strconv.ParseFloat(m[3], 64); err != nil {
		t.Fatalf("bad scale %q: %v", m[3], err)
	}
	return tx, ty, scale
}

// testOutliner traces basic SVG tile shapes (<circle>, <rect>, <polygon>, and M/L/C/Z <path>)
// without importing internal/svg.
func testOutliner(markup string) ([][][2]float64, bool, error) {
	dec := xml.NewDecoder(strings.NewReader(markup))
	for {
		tok, err := dec.Token()
		if err != nil {
			return nil, false, err
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		attrs := make(map[string]string, len(se.Attr))
		for _, a := range se.Attr {
			attrs[a.Name.Local] = a.Value
		}
		numAttr := func(k string, def float64) float64 {
			if v, ok := attrs[k]; ok {
				if f, err := strconv.ParseFloat(v, 64); err == nil {
					return f
				}
			}
			return def
		}
		switch se.Name.Local {
		case "circle":
			cx, cy, r := numAttr("cx", 0), numAttr("cy", 0), numAttr("r", 0)
			if r <= 0 {
				return nil, false, nil
			}
			ring := make([][2]float64, 48)
			for k := 0; k < 48; k++ {
				ang := float64(k) * math.Pi / 24.0
				ring[k] = [2]float64{cx + r*math.Cos(ang), cy + r*math.Sin(ang)}
			}
			return [][][2]float64{ring}, true, nil
		case "rect":
			x, y, w, h := numAttr("x", 0), numAttr("y", 0), numAttr("width", 0), numAttr("height", 0)
			if w <= 0 || h <= 0 {
				return nil, false, nil
			}
			rx := numAttr("rx", 0)
			ry := numAttr("ry", rx)
			if _, hasRX := attrs["rx"]; !hasRX {
				rx = ry
			}
			rx = math.Min(rx, w/2.0)
			ry = math.Min(ry, h/2.0)
			if rx <= 0 || ry <= 0 {
				return [][][2]float64{{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}}}, true, nil
			}
			var ring [][2]float64
			corners := [4]struct {
				cx, cy, start float64
			}{
				{x + w - rx, y + ry, -90},
				{x + w - rx, y + h - ry, 0},
				{x + rx, y + h - ry, 90},
				{x + rx, y + ry, 180},
			}
			for _, c := range corners {
				for k := 0; k < 7; k++ {
					rad := (c.start + 15.0*float64(k)) * math.Pi / 180.0
					ring = append(ring, [2]float64{c.cx + rx*math.Cos(rad), c.cy + ry*math.Sin(rad)})
				}
			}
			return [][][2]float64{ring}, true, nil
		case "polygon":
			nums := numberRE.FindAllString(attrs["points"], -1)
			var ring [][2]float64
			for i := 0; i+1 < len(nums); i += 2 {
				px, _ := strconv.ParseFloat(nums[i], 64)
				py, _ := strconv.ParseFloat(nums[i+1], 64)
				ring = append(ring, [2]float64{px, py})
			}
			return [][][2]float64{ring}, true, nil
		case "path":
			return traceSimplePath(attrs["d"]), true, nil
		default:
			return nil, false, nil
		}
	}
}

func traceSimplePath(d string) [][][2]float64 {
	tokRe := regexp.MustCompile(`[MLCZmlcz]|[-+]?(?:\d+\.?\d*|\.\d+)(?:[eE][-+]?\d+)?`)
	toks := tokRe.FindAllString(d, -1)
	var rings [][][2]float64
	var cur [][2]float64
	var x, y float64
	cmd := ""
	idx := 0
	nextNum := func() float64 {
		v, _ := strconv.ParseFloat(toks[idx], 64)
		idx++
		return v
	}
	for idx < len(toks) {
		t := toks[idx]
		if len(t) == 1 && strings.ContainsRune("MLCZmlcz", rune(t[0])) {
			cmd = t
			idx++
			if cmd == "Z" || cmd == "z" {
				if len(cur) > 0 {
					rings = append(rings, cur)
					cur = nil
				}
				continue
			}
		}
		switch cmd {
		case "M":
			if len(cur) > 0 {
				rings = append(rings, cur)
				cur = nil
			}
			x, y = nextNum(), nextNum()
			cur = append(cur, [2]float64{x, y})
			cmd = "L"
		case "L":
			x, y = nextNum(), nextNum()
			cur = append(cur, [2]float64{x, y})
		case "C":
			x1, y1 := nextNum(), nextNum()
			x2, y2 := nextNum(), nextNum()
			x3, y3 := nextNum(), nextNum()
			x0, y0 := x, y
			const segs = 8
			for s := 1; s <= segs; s++ {
				u := float64(s) / segs
				iu := 1.0 - u
				px := iu*iu*iu*x0 + 3*iu*iu*u*x1 + 3*iu*u*u*x2 + u*u*u*x3
				py := iu*iu*iu*y0 + 3*iu*iu*u*y1 + 3*iu*u*u*y2 + u*u*u*y3
				cur = append(cur, [2]float64{px, py})
			}
			x, y = x3, y3
		default:
			idx++
		}
	}
	if len(cur) > 0 {
		rings = append(rings, cur)
	}
	return rings
}

func makeHexagonTemplate(r float64) string {
	var pts []string
	for k := 0; k < 6; k++ {
		ang := float64(k) * math.Pi / 3.0
		pts = append(pts, fmt.Sprintf("%.4f,%.4f", 32.0+r*math.Cos(ang), 32.0+r*math.Sin(ang)))
	}
	return fmt.Sprintf(
		`<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 64 64">`+
			`<polygon points="%s" fill="@tile"/>@content</svg>`,
		strings.Join(pts, " "),
	)
}

func makeTemplateWithText(t *testing.T, shape, svgText string) (*template.Templates, []float64) {
	t.Helper()
	dir := t.TempDir()
	tmplDir := filepath.Join(dir, "src", "templates")
	if err := os.MkdirAll(tmplDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmplDir, shape+".svg"), []byte(svgText), 0o644); err != nil {
		t.Fatal(err)
	}
	tmpls, err := template.NewTemplates(os.DirFS(dir), shape, false)
	if err != nil {
		t.Fatalf("NewTemplates(%s): %v", shape, err)
	}
	zone := TileZone(tmpls.Text(), testOutliner)
	return tmpls, zone
}

func loadShippedTemplate(t *testing.T, shape string) (*template.Templates, []float64) {
	t.Helper()
	tmpls, err := template.NewTemplates(os.DirFS(filepath.Join("..", "..")), shape, false)
	if err != nil {
		t.Fatalf("NewTemplates(%s): %v", shape, err)
	}
	return tmpls, TileZone(tmpls.Text(), testOutliner)
}

func TestInkDiscAndEmptyGrid(t *testing.T) {
	grid := rgbaGrid(t, 64, func(x, y int) [4]uint8 {
		if math.Hypot(float64(x)+0.5-32, float64(y)+0.5-32) <= 30 {
			return [4]uint8{0, 0, 0, 255}
		}
		return [4]uint8{0, 0, 0, 0}
	})
	ink, err := NewInk(grid)
	if err != nil {
		t.Fatalf("NewInk(disc): %v", err)
	}
	if math.Abs(ink.Cover-math.Pi/4) > 0.03 {
		t.Errorf("disc cover = %.4f, want ~%.4f", ink.Cover, math.Pi/4)
	}
	if math.Abs(ink.Center[0]-32.0) > 0.5 || math.Abs(ink.Center[1]-32.0) > 0.5 {
		t.Errorf("disc center = %v, want ~(32, 32)", ink.Center)
	}
	wantBox := [4]float64{2, 2, 62, 62}
	for i := 0; i < 4; i++ {
		if math.Abs(ink.Box[i]-wantBox[i]) > 1.0 {
			t.Errorf("disc box[%d] = %.3f, want ~%.3f", i, ink.Box[i], wantBox[i])
		}
	}
	if !ink.Reliable {
		t.Errorf("expected ink.Reliable = true")
	}
	if len(ink.Edge()) == 0 {
		t.Errorf("expected non-empty ink.Edge()")
	}

	// Empty or faint-only grids skip with "no-ink".
	empty := raster.NewInkGrid(InkGridSize)
	if _, err := NewInk(empty); err == nil {
		t.Fatal("expected Skip(no-ink) for empty grid")
	} else if reason, ok := color.SkipReason(err); !ok || reason != "no-ink" {
		t.Fatalf("empty grid err = %v, want Skip(no-ink)", err)
	}
	if _, err := NewInk(nil); err == nil {
		t.Fatal("expected Skip(no-ink) for nil grid")
	}

	// Sub-alpha cells below InkAlpha are skipped even if above InkFaint.
	faint := raster.NewInkGrid(InkGridSize)
	faint.Alpha[0] = InkAlpha - 0.01
	if _, err := NewInk(faint); err == nil {
		t.Fatal("expected Skip(no-ink) below InkAlpha")
	}
}

func TestOpticalFitBehaviors(t *testing.T) {
	squircleTmpl, squircleZone := loadShippedTemplate(t, "squircle")
	circleTmpl, circleZone := loadShippedTemplate(t, "circle")
	roundedTmpl, roundedZone := loadShippedTemplate(t, "rounded")
	hexTmpl, hexZone := makeTemplateWithText(t, "hexagon", makeHexagonTemplate(31.0))

	slot, err := color.NewSlot(0.09, [2]float64{0, 0})
	if err != nil {
		t.Fatal(err)
	}

	squareInk, err := NewInk(rgbaGrid(t, 64, func(x, y int) [4]uint8 {
		if 2 <= x && x < 62 && 2 <= y && y < 62 {
			return [4]uint8{200, 30, 30, 255}
		}
		return [4]uint8{0, 0, 0, 0}
	}))
	if err != nil {
		t.Fatal(err)
	}
	dense, how := FitVendor("<g/>", squareInk, slot, nil, squircleTmpl, squircleZone, "color", true, true, nil)
	if how != "optical" {
		t.Fatalf("dense square how = %q, want optical", how)
	}
	if want := `<g transform="translate(3.2974 3.2974) scale(0.896956)"><g/></g>`; dense != want {
		t.Errorf("dense square = %q, want %q", dense, want)
	}
	if _, _, sc := parseTransform(t, dense); sc >= 0.95 {
		t.Errorf("dense square scale = %v, want < 0.95", sc)
	}

	barInk, err := NewInk(rgbaGrid(t, 64, func(x, y int) [4]uint8 {
		if 2 <= x && x < 62 && 28 <= y && y < 36 && x%6 < 3 {
			return [4]uint8{30, 30, 200, 255}
		}
		return [4]uint8{0, 0, 0, 0}
	}))
	if err != nil {
		t.Fatal(err)
	}
	thin, how := FitVendor("<g/>", barInk, slot, nil, squircleTmpl, squircleZone, "color", true, true, nil)
	if how != "optical" {
		t.Fatalf("thin bar how = %q, want optical", how)
	}
	if want := `<g transform="translate(-4.2758 -4.0364) scale(1.126137)"><g/></g>`; thin != want {
		t.Errorf("thin bar = %q, want %q", thin, want)
	}
	if _, _, sc := parseTransform(t, thin); sc <= 1.0 {
		t.Errorf("thin bar scale = %v, want > 1.0", sc)
	}

	// Marks stay inside every tile shape.
	wideInk, err := NewInk(rgbaGrid(t, 64, func(x, y int) [4]uint8 {
		if 22 <= y && y < 42 && (x/4)%2 != 0 {
			return [4]uint8{0, 0, 0, 255}
		}
		return [4]uint8{0, 0, 0, 0}
	}))
	if err != nil {
		t.Fatal(err)
	}
	wideSlot, _ := color.NewSlot(0.18, [2]float64{0, 0})
	shapes := []struct {
		name string
		tmpl *template.Templates
		zone []float64
	}{
		{"squircle", squircleTmpl, squircleZone},
		{"circle", circleTmpl, circleZone},
		{"rounded", roundedTmpl, roundedZone},
		{"hexagon", hexTmpl, hexZone},
	}
	for _, sh := range shapes {
		content, _ := FitVendor("<g/>", wideInk, wideSlot, nil, sh.tmpl, sh.zone, "color", true, true, nil)
		tx, ty, sc := parseTransform(t, content)
		k := wideSlot.Size / color.Canvas
		for _, p := range wideInk.Edge() {
			x := tx + sc*(wideSlot.X+k*p[0])
			y := ty + sc*(wideSlot.Y+k*p[1])
			dx, dy := x-32.0, y-32.0
			if got, limit := math.Hypot(dx, dy), ZoneRadius(sh.zone, dx, dy)-OpticalMargin+1e-3; got > limit {
				t.Errorf("%s: placed edge point (%.2f, %.2f) dist %.4f > limit %.4f", sh.name, x, y, got, limit)
			}
		}
		_, _, _, outline := OpticalFit(wideInk, wideSlot, nil, sh.zone)
		for _, p := range outline {
			dx, dy := p[0]-32.0, p[1]-32.0
			if got, limit := math.Hypot(dx, dy), ZoneRadius(sh.zone, dx, dy)-OpticalMargin+1e-6; got > limit {
				t.Errorf("%s: outline point (%.2f, %.2f) dist %.4f > limit %.4f", sh.name, p[0], p[1], got, limit)
			}
		}
	}

	// Off-center ink moves toward the middle, clamped by OpticalShift.
	wedgeInk, err := NewInk(rgbaGrid(t, 64, func(x, y int) [4]uint8 {
		if 8 <= x && x < 56 && 8 <= y && y < 56 && x < y {
			return [4]uint8{0, 0, 0, 255}
		}
		return [4]uint8{0, 0, 0, 0}
	}))
	if err != nil {
		t.Fatal(err)
	}
	wedgeOut, _ := FitVendor("<g/>", wedgeInk, slot, nil, squircleTmpl, squircleZone, "color", true, true, nil)
	if want := `<g transform="translate(-3.8326 -9.5715) scale(1.209439)"><g/></g>`; wedgeOut != want {
		t.Errorf("wedge = %q, want %q", wedgeOut, want)
	}
	tx, _, sc := parseTransform(t, wedgeOut)
	midX := tx + sc*(slot.X+slot.Size/color.Canvas*(wedgeInk.Box[0]+wedgeInk.Box[2])/2.0)
	if midX <= 32.0 {
		t.Errorf("wedge midX = %v, want > 32.0", midX)
	}
	if midX-32.0 > OpticalShift*color.Canvas*sc+1e-6 {
		t.Errorf("wedge shift %v exceeded OpticalShift cap %v", midX-32.0, OpticalShift*color.Canvas*sc)
	}

	// Switched off, nil, or unreliable ink is left alone.
	if out, how := FitVendor("<g/>", nil, slot, nil, squircleTmpl, squircleZone, "color", true, true, nil); out != "<g/>" || how != "none" {
		t.Errorf("nil ink = (%q, %q), want (<g/>, none)", out, how)
	}
	halfGrid := rgbaGrid(t, 64, func(x, y int) [4]uint8 {
		if x > 20 {
			return [4]uint8{0, 0, 0, 255}
		}
		return [4]uint8{0, 0, 0, 0}
	})
	halfInk, err := NewInk(halfGrid)
	if err != nil {
		t.Fatal(err)
	}
	if out, how := FitVendor("<g/>", halfInk, slot, nil, squircleTmpl, squircleZone, "color", false, false, nil); out != "<g/>" || how != "none" {
		t.Errorf("fit off = (%q, %q), want (<g/>, none)", out, how)
	}
	halfGrid.Reliable = false
	unreliableInk, err := NewInk(halfGrid)
	if err != nil {
		t.Fatal(err)
	}
	if out, how := FitVendor("<g/>", unreliableInk, slot, &color.Tile{Tile: "#0000ff"}, squircleTmpl, squircleZone, "color", true, true, nil); out != "<g/>" || how != "none" {
		t.Errorf("unreliable ink = (%q, %q), want (<g/>, none)", out, how)
	}

	// Reach keeps growing art without a plate.
	noPlateInk, err := NewInk(rgbaGrid(t, 64, func(x, y int) [4]uint8 {
		if math.Hypot(float64(x)-32, float64(y)-32) < 28 {
			return [4]uint8{9, 9, 9, 255}
		}
		return [4]uint8{0, 0, 0, 0}
	}))
	if err != nil {
		t.Fatal(err)
	}
	if noPlateInk.Plate != nil {
		t.Fatalf("expected nil plate for plain disc, got %+v", noPlateInk.Plate)
	}
	reachTile := &color.Tile{Tile: "#000000", Reach: 0.9}
	wantReach := template.Grow("<g/>", template.ReachScale(0.9, slot, squircleTmpl.Inset(), false))
	if out, how := FitVendor("<g/>", noPlateInk, slot, reachTile, squircleTmpl, squircleZone, "color", true, true, nil); out != wantReach || how != "reach" {
		t.Errorf("reach = (%q, %q), want (%q, reach)", out, how, wantReach)
	}

	// A ring keeps its width clear.
	_, _, plainSc := parseTransform(t, func() string {
		c, _ := FitVendor("<g/>", wideInk, slot, &color.Tile{Tile: "#333333"}, squircleTmpl, squircleZone, "color", true, true, nil)
		return c
	}())
	_, _, ringSc := parseTransform(t, func() string {
		c, _ := FitVendor("<g/>", wideInk, slot, &color.Tile{Tile: "#333333", Ring: "#ff0000"}, squircleTmpl, squircleZone, "color", true, true, nil)
		return c
	}())
	if ringSc >= plainSc {
		t.Errorf("ring scale %v should be < plain scale %v", ringSc, plainSc)
	}
}

func TestPlateDetectionSerializationAndOutline(t *testing.T) {
	platedInk, err := NewInk(rgbaGrid(t, 64, platedPaint(64, [4]uint8{90, 90, 96, 255}, [4]uint8{250, 250, 250, 255}, 8, 4)))
	if err != nil {
		t.Fatal(err)
	}
	plate := platedInk.Plate
	if plate == nil {
		t.Fatal("expected detected plate")
	}
	if plate.Color != "#5a5a60" {
		t.Errorf("plate.Color = %q, want #5a5a60", plate.Color)
	}
	for i, want := range [4]float64{4, 4, 60, 60} {
		if math.Abs(plate.Box[i]-want) > 1.0 {
			t.Errorf("plate.Box[%d] = %.2f, want ~%.2f", i, plate.Box[i], want)
		}
	}
	if len(plate.Mark()) == 0 || len(plate.Edge()) == 0 {
		t.Errorf("expected non-empty plate.Mark() and plate.Edge()")
	}

	// JSON round-trip preserves plate cells, color, box, edge, reliable flag.
	dumped := platedInk.Dump()
	if dumped.Box != [4]float64{4, 4, 60, 60} || dumped.Cover != 0.9592 || dumped.Center != (Point{32, 32}) {
		t.Errorf("plated dump mismatch: %+v", dumped)
	}
	if dumped.Plate.Box != [4]float64{4, 4, 60, 60} || dumped.Plate.Cover != 0.9637 || len(dumped.Plate.Cells) != 1540 || len(dumped.Plate.Runs) != 256 {
		t.Errorf("plated plate dump mismatch: box=%v cover=%v cellsLen=%d runsLen=%d", dumped.Plate.Box, dumped.Plate.Cover, len(dumped.Plate.Cells), len(dumped.Plate.Runs))
	}
	if !strings.HasPrefix(dumped.Runs, "AAAAAAAAAAAAAAAAE00PUQ9RDVMMVAxU") {
		t.Errorf("plated runs prefix = %q", dumped.Runs[:32])
	}
	if dumped.Reliable != nil {
		t.Errorf("expected Reliable nil (omitted) when true, got %v", *dumped.Reliable)
	}
	rawJSON, err := json.Marshal(dumped)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	if strings.Contains(string(rawJSON), `"reliable"`) {
		t.Errorf("JSON unexpectedly contains reliable field when true: %s", rawJSON)
	}
	var decodedData InkData
	if err := json.Unmarshal(rawJSON, &decodedData); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	back, err := LoadInk(decodedData)
	if err != nil {
		t.Fatalf("LoadInk: %v", err)
	}
	if !back.Reliable {
		t.Errorf("expected back.Reliable = true")
	}
	if back.Plate == nil || back.Plate.Color != plate.Color {
		t.Fatalf("back.Plate mismatch: %+v", back.Plate)
	}
	gotCells, wantCells := back.Plate.Cells(), plate.Cells()
	if len(gotCells) != len(wantCells) {
		t.Fatalf("cells len %d != %d", len(gotCells), len(wantCells))
	}
	for i := range wantCells {
		if gotCells[i] != wantCells[i] {
			t.Fatalf("cells[%d] = %v, want %v", i, gotCells[i], wantCells[i])
		}
	}
	if len(back.Edge()) != len(platedInk.Edge()) {
		t.Errorf("edge len %d != %d", len(back.Edge()), len(platedInk.Edge()))
	}
	if len(back.Plate.Mark()) != len(plate.Mark()) {
		t.Errorf("plate mark len %d != %d", len(back.Plate.Mark()), len(plate.Mark()))
	}
	// Covers agrees with Cells on loaded Plate both before and after Cells() is called.
	if !back.Plate.Covers(32, 32) || back.Plate.Covers(1, 1) || back.Plate.Covers(-1, 32) || back.Plate.Covers(65, 32) {
		t.Errorf("unexpected Covers on loaded plate")
	}
	if !SameOutline(platedInk, back) {
		t.Errorf("expected SameOutline(platedInk, back) == true")
	}

	// Unreliable ink round-trip emits "reliable":false and reloads Reliable=false.
	unrelGrid := rgbaGrid(t, 64, func(x, y int) [4]uint8 {
		if 10 <= x && x < 54 && 10 <= y && y < 54 {
			return [4]uint8{0, 0, 255, 255}
		}
		return [4]uint8{0, 0, 0, 0}
	})
	unrelGrid.Reliable = false
	unrelInk, err := NewInk(unrelGrid)
	if err != nil {
		t.Fatal(err)
	}
	unrelJSON, err := json.Marshal(unrelInk.Dump())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(unrelJSON), `"reliable":false`) {
		t.Errorf("expected reliable:false in %s", unrelJSON)
	}
	var unrelData InkData
	if err := json.Unmarshal(unrelJSON, &unrelData); err != nil {
		t.Fatal(err)
	}
	unrelBack, err := LoadInk(unrelData)
	if err != nil {
		t.Fatal(err)
	}
	if unrelBack.Reliable {
		t.Errorf("expected unrelBack.Reliable == false")
	}

	// Shaded bezel is one plate (plane fit across L*).
	bezelInk, err := NewInk(rgbaGrid(t, 64, func(x, y int) [4]uint8 {
		shade := uint8(150 + y)
		return platedPaint(64, [4]uint8{shade, shade, shade, 255}, [4]uint8{20, 40, 200, 255}, 8, 4)(x, y)
	}))
	if err != nil || bezelInk.Plate == nil {
		t.Fatalf("expected bezel plate, err=%v", err)
	}

	// A rim around the plate is not its color.
	ringedInk, err := NewInk(rgbaGrid(t, 64, func(x, y int) [4]uint8 {
		d := math.Hypot(float64(x)+0.5-32, float64(y)+0.5-32)
		if d > 30 {
			return [4]uint8{0, 0, 0, 0}
		}
		if d > 27 {
			return [4]uint8{246, 248, 250, 255}
		}
		if d < 10 {
			return [4]uint8{240, 240, 240, 255}
		}
		return [4]uint8{37, 41, 46, 255}
	}))
	if err != nil || ringedInk.Plate == nil {
		t.Fatalf("expected ringed plate, err=%v", err)
	}
	if ringedInk.Plate.Color != "#25292e" {
		t.Errorf("ringed plate color = %q, want #25292e", ringedInk.Plate.Color)
	}
	if !ringedInk.Plate.Covers(32, 32-24) {
		t.Errorf("expected plate to cover inner disc")
	}
	if ringedInk.Plate.Covers(32, 32-28.6) {
		t.Errorf("expected plate to stop before outer rim")
	}

	// Frame around multi-color face is detected via rim band (kind=1).
	framedInk, err := NewInk(rgbaGrid(t, 64, func(x, y int) [4]uint8 {
		if !rounded(x, y, 64, 4, 10) {
			return [4]uint8{0, 0, 0, 0}
		}
		if !rounded(x, y, 64, 10, 4) {
			return [4]uint8{181, 181, 181, 255}
		}
		return [4]uint8{uint8((x * 37) % 256), uint8((y * 91) % 256), uint8(((x + y) * 53) % 256), 255}
	}))
	if err != nil || framedInk.Plate == nil {
		t.Fatalf("expected framed plate, err=%v", err)
	}
	if framedInk.Plate.Color != "#b5b5b5" {
		t.Errorf("framed plate color = %q, want #b5b5b5", framedInk.Plate.Color)
	}

	// Logos that are not plates.
	nonPlates := map[string]func(x, y int) [4]uint8{
		"plain": platedPaint(64, [4]uint8{90, 90, 96, 255}, [4]uint8{90, 90, 96, 255}, 8, 4),
		"quadrants": func(x, y int) [4]uint8 {
			if !rounded(x, y, 64, 4, 12) {
				return [4]uint8{0, 0, 0, 0}
			}
			if math.Hypot(float64(x)-32, float64(y)-32) <= 9 {
				return [4]uint8{255, 255, 255, 255}
			}
			colors := [4][4]uint8{{230, 40, 40, 255}, {40, 180, 60, 255}, {250, 200, 30, 255}, {40, 90, 230, 255}}
			idx := 0
			if x >= 32 {
				idx++
			}
			if y >= 32 {
				idx += 2
			}
			return colors[idx]
		},
		"small": func(x, y int) [4]uint8 {
			if 8 <= x && x < 56 && 8 <= y && y < 56 {
				return platedPaint(64, [4]uint8{90, 90, 96, 255}, [4]uint8{250, 250, 250, 255}, 8, 4)(x*2-16, y*2-16)
			}
			return [4]uint8{0, 0, 0, 0}
		},
		"outline": func(x, y int) [4]uint8 {
			if rounded(x, y, 64, 4, 12) && !rounded(x, y, 64, 10, 6) {
				return [4]uint8{0, 0, 0, 255}
			}
			return [4]uint8{0, 0, 0, 0}
		},
	}
	for name, paint := range nonPlates {
		got, err := NewInk(rgbaGrid(t, 64, paint))
		if err != nil {
			t.Fatalf("%s: NewInk: %v", name, err)
		}
		if got.Plate != nil {
			t.Errorf("%s: expected nil Plate, got %+v", name, got.Plate)
		}
	}

	// SameOutline checks: plate vs non-plate, shifted within slack, shifted beyond slack.
	if SameOutline(platedInk, unrelInk) {
		t.Errorf("plated vs non-plated should not have SameOutline")
	}
	shiftedWithin, err := NewInk(rgbaGrid(t, 64, func(x, y int) [4]uint8 {
		if 11 <= x && x < 55 && 10 <= y && y < 54 {
			return [4]uint8{0, 0, 255, 255}
		}
		return [4]uint8{0, 0, 0, 0}
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !SameOutline(unrelInk, shiftedWithin) {
		t.Errorf("1px shift should still satisfy SameOutline")
	}
	shiftedFar, err := NewInk(rgbaGrid(t, 64, func(x, y int) [4]uint8 {
		if 16 <= x && x < 60 && 10 <= y && y < 54 {
			return [4]uint8{0, 0, 255, 255}
		}
		return [4]uint8{0, 0, 0, 0}
	}))
	if err != nil {
		t.Fatal(err)
	}
	if SameOutline(unrelInk, shiftedFar) {
		t.Errorf("6px shift should fail SameOutline")
	}
}

func TestLoadInkValidationErrors(t *testing.T) {
	platedInk, err := NewInk(rgbaGrid(t, 64, platedPaint(64, [4]uint8{90, 90, 96, 255}, [4]uint8{250, 250, 250, 255}, 8, 4)))
	if err != nil {
		t.Fatal(err)
	}
	valid := platedInk.Dump()

	// Invalid JSON box type fails Unmarshal.
	if err := json.Unmarshal([]byte(`{"box":"bad"}`), &InkData{}); err == nil {
		t.Errorf("expected error for string box")
	}

	cases := []struct {
		name   string
		mutate func(*InkData)
	}{
		{"bad runs base64", func(d *InkData) { d.Runs = "not-base64!" }},
		{"runs with newline", func(d *InkData) { d.Runs = d.Runs[:10] + "\n" + d.Runs[10:] }},
		{"wrong runs length", func(d *InkData) { d.Runs = base64.StdEncoding.EncodeToString([]byte{1, 2}) }},
		{"invalid run span", func(d *InkData) {
			raw := make([]byte, 2*InkGridSize)
			raw[0], raw[1] = 10, 5 // first >= end
			d.Runs = base64.StdEncoding.EncodeToString(raw)
		}},
		{"empty runs", func(d *InkData) {
			d.Runs = base64.StdEncoding.EncodeToString(make([]byte, 2*InkGridSize))
		}},
		{"inverted box", func(d *InkData) { d.Box = [4]float64{10, 10, 10, 20} }},
		{"negative cover", func(d *InkData) { d.Cover = -0.1 }},
		{"nan center", func(d *InkData) { d.Center[0] = math.NaN() }},
		{"bad plate cells length", func(d *InkData) { d.Plate.Cells = base64.StdEncoding.EncodeToString([]byte{0, 1}) }},
		{"overflow bit in plate cells", func(d *InkData) {
			raw, _ := base64.StdEncoding.DecodeString(d.Plate.Cells)
			raw[0] = 1 // bit >= 9216 set!
			d.Plate.Cells = base64.StdEncoding.EncodeToString(raw)
		}},
		{"bad plate runs", func(d *InkData) { d.Plate.Runs = "bad" }},
		{"bad plate marks", func(d *InkData) { d.Plate.Marks = "bad" }},
		{"empty plate color", func(d *InkData) { d.Plate.Color = "" }},
	}

	for _, tc := range cases {
		// Deep copy InkData via JSON round-trip.
		b, _ := json.Marshal(valid)
		var cp InkData
		_ = json.Unmarshal(b, &cp)
		tc.mutate(&cp)
		if _, err := LoadInk(cp); err == nil {
			t.Errorf("%s: expected LoadInk error, got nil", tc.name)
		}
	}
}

func TestBleedMarkAndSmallGrowth(t *testing.T) {
	squircleTmpl, squircleZone := loadShippedTemplate(t, "squircle")
	circleTmpl, circleZone := loadShippedTemplate(t, "circle")
	hexTmpl, hexZone := makeTemplateWithText(t, "hexagon", makeHexagonTemplate(31.0))

	slot, err := color.NewSlot(0.09, [2]float64{0, 0})
	if err != nil {
		t.Fatal(err)
	}

	platedInk, err := NewInk(rgbaGrid(t, 64, platedPaint(64, [4]uint8{90, 90, 96, 255}, [4]uint8{250, 250, 250, 255}, 8, 4)))
	if err != nil {
		t.Fatal(err)
	}
	for _, tile := range []*color.Tile{
		{Tile: "#5a5a60", Reach: 1.3},
		{Tile: "#223344"},
	} {
		content, how := FitVendor("<g/>", platedInk, slot, tile, squircleTmpl, squircleZone, "color", true, true, nil)
		if how != "bleed" {
			t.Fatalf("tile %+v how = %q, want bleed", tile, how)
		}
		if !strings.Contains(content, `mask="url(#`+BleedID+`)"`) {
			t.Errorf("missing bleed mask in %s", content)
		}
		tx, ty, sc := parseTransform(t, content)
		k := slot.Size / color.Canvas
		for degree := 0; degree < 360; degree += 3 {
			r := squircleZone[degree]
			rad := float64(degree) * math.Pi / 180.0
			x := 32.0 + r*math.Cos(rad)
			y := 32.0 + r*math.Sin(rad)
			px := ((x-tx)/sc - slot.X) / k
			py := ((y-ty)/sc - slot.Y) / k
			if !platedInk.Plate.Covers(px, py) {
				t.Errorf("degree %d mapped (%.2f, %.2f) outside plate", degree, px, py)
			}
		}
	}

	// No bleed on theme tile, ring tile, tinted style, or bleed=false.
	noBleedCases := []struct {
		tile  *color.Tile
		style string
		bleed bool
	}{
		{nil, "color", true},
		{&color.Tile{Tile: "#223344", Ring: "#ff0000"}, "color", true},
		{&color.Tile{Tile: "#223344"}, "tinted", true},
		{&color.Tile{Tile: "#223344"}, "color", false},
	}
	for _, nc := range noBleedCases {
		content, how := FitVendor("<g/>", platedInk, slot, nc.tile, squircleTmpl, squircleZone, nc.style, true, nc.bleed, nil)
		if how != "plate" {
			t.Errorf("case %+v how = %q, want plate", nc, how)
		}
		if strings.Contains(content, BleedID) {
			t.Errorf("case %+v unexpectedly contains BleedID", nc)
		}
	}

	// Plates on the theme tile share one margin.
	if content, how := FitVendor("<g/>", platedInk, slot, nil, squircleTmpl, squircleZone, "color", true, true, nil); how != "plate" || content != `<g transform="translate(0.9618 0.9618) scale(0.969944)"><g/></g>` {
		t.Errorf("plated fit on theme tile = (%q, %q)", content, how)
	}
	biggerInk, err := NewInk(rgbaGrid(t, 64, platedPaint(64, [4]uint8{90, 90, 96, 255}, [4]uint8{250, 250, 250, 255}, 8, 0)))
	if err != nil {
		t.Fatal(err)
	}
	var plateWidths [2]float64
	for i, pInk := range []*Ink{platedInk, biggerInk} {
		content, _ := FitVendor("<g/>", pInk, slot, nil, squircleTmpl, squircleZone, "color", true, true, nil)
		_, _, sc := parseTransform(t, content)
		plateWidths[i] = sc * (pInk.Plate.Box[2] - pInk.Plate.Box[0]) * slot.Size / color.Canvas
	}
	if math.Abs(plateWidths[0]-plateWidths[1]) > 0.6 {
		t.Errorf("plate widths %v vs %v differ by more than 0.6", plateWidths[0], plateWidths[1])
	}

	// Round plate on a squircle tile keeps its reach; on a circle tile it bleeds.
	discPlateInk, err := NewInk(rgbaGrid(t, 64, func(x, y int) [4]uint8 {
		d := math.Hypot(float64(x)+0.5-32, float64(y)+0.5-32)
		if d <= 6 {
			return [4]uint8{10, 10, 10, 255}
		}
		if d <= 30 {
			return [4]uint8{30, 200, 90, 255}
		}
		return [4]uint8{0, 0, 0, 0}
	}))
	if err != nil || discPlateInk.Plate == nil {
		t.Fatalf("expected disc plate, err=%v", err)
	}
	reachTile := &color.Tile{Tile: "#1ec85a", Reach: 0.95}
	if _, how := FitVendor("<g/>", discPlateInk, slot, reachTile, squircleTmpl, squircleZone, "color", true, true, nil); how != "reach" {
		t.Errorf("round plate on squircle how = %q, want reach", how)
	}
	if _, how := FitVendor("<g/>", discPlateInk, slot, reachTile, circleTmpl, circleZone, "color", true, true, nil); how != "bleed" {
		t.Errorf("round plate on circle how = %q, want bleed", how)
	}

	// A mark the tile would crop stops the bleed.
	wideMarkInk, err := NewInk(rgbaGrid(t, 64, func(x, y int) [4]uint8 {
		if rounded(x, y, 64, 4, 12) &&
			math.Abs(float64(x)+0.5-32) <= 27 &&
			math.Abs(float64(y)+0.5-32) <= 6 {
			return [4]uint8{10, 20, 160, 255}
		}
		return platedPaint(64, [4]uint8{90, 90, 96, 255}, [4]uint8{250, 250, 250, 255}, 8, 4)(x, y)
	}))
	if err != nil || wideMarkInk.Plate == nil {
		t.Fatalf("expected wideMark plate, err=%v", err)
	}
	if _, how := FitVendor("<g/>", wideMarkInk, slot, &color.Tile{Tile: "#223344"}, squircleTmpl, squircleZone, "color", true, true, nil); how != "plate" {
		t.Errorf("cropped mark how = %q, want plate", how)
	}

	// Mark-alone path when plate matches tile color, cannot bleed, and markFn returns mark art + Ink:
	// #8a8a8a bezel (2..62, rx=6), #203040 plate (8..56), tall orange A mark M32 11L48 53H41L32 28L23 53H16Z (#ff7a00).
	inTri := func(px, py, ax, ay, bx, by, cx, cy float64) bool {
		s1 := (px-bx)*(ay-by) - (ax-bx)*(py-by)
		s2 := (px-cx)*(by-cy) - (bx-cx)*(py-cy)
		s3 := (px-ax)*(cy-ay) - (cx-ax)*(py-ay)
		hasNeg := s1 < 0 || s2 < 0 || s3 < 0
		hasPos := s1 > 0 || s2 > 0 || s3 > 0
		return !(hasNeg && hasPos)
	}
	isMarkA := func(x, y int) bool {
		px, py := float64(x)+0.5, float64(y)+0.5
		return inTri(px, py, 32, 11, 48, 53, 16, 53) && !inTri(px, py, 32, 28, 41, 53, 23, 53)
	}
	framedArtInk, err := NewInk(rgbaGrid(t, 64, func(x, y int) [4]uint8 {
		if !rounded(x, y, 64, 2, 6) {
			return [4]uint8{0, 0, 0, 0}
		}
		if isMarkA(x, y) {
			return [4]uint8{255, 122, 0, 255}
		}
		if 8 <= x && x < 56 && 8 <= y && y < 56 {
			return [4]uint8{0x20, 0x30, 0x40, 255}
		}
		return [4]uint8{0x8a, 0x8a, 0x8a, 255}
	}))
	if err != nil || framedArtInk.Plate == nil {
		t.Fatalf("expected framedArt plate, err=%v", err)
	}
	markOnlyInk, err := NewInk(rgbaGrid(t, 64, func(x, y int) [4]uint8 {
		if isMarkA(x, y) {
			return [4]uint8{255, 122, 0, 255}
		}
		return [4]uint8{0, 0, 0, 0}
	}))
	if err != nil {
		t.Fatal(err)
	}
	markFn := func() (string, *Ink, bool) {
		return `<path fill="#ff7a00"/>`, markOnlyInk, true
	}
	for _, sh := range []struct {
		name string
		tmpl *template.Templates
		zone []float64
	}{
		{"squircle", squircleTmpl, squircleZone},
		{"circle", circleTmpl, circleZone},
		{"hexagon", hexTmpl, hexZone},
	} {
		content, how := FitVendor("<g/>", framedArtInk, slot, &color.Tile{Tile: "#203040"}, sh.tmpl, sh.zone, "color", true, true, markFn)
		if how != "mark" {
			t.Fatalf("%s: how = %q, want mark", sh.name, how)
		}
		if !strings.Contains(content, `mask="url(#`+BleedID+`)"`) || !strings.Contains(content, "#ff7a00") {
			t.Errorf("%s: mark output malformed: %s", sh.name, content)
		}
		tx, ty, sc := parseTransform(t, content)
		if sc <= 1.0 {
			t.Errorf("%s: mark scale = %v, want > 1.0", sh.name, sc)
		}
		k := slot.Size / color.Canvas
		for _, p := range markOnlyInk.Edge() {
			dx := tx + sc*(slot.X+k*p[0]) - 32.0
			dy := ty + sc*(slot.Y+k*p[1]) - 32.0
			limit := ZoneRadius(sh.zone, dx, dy) - OpticalMargin + 1e-3
			if math.Hypot(dx, dy) > limit {
				t.Errorf("%s: mark edge dist %.4f > limit %.4f", sh.name, math.Hypot(dx, dy), limit)
			}
		}
	}
	// Far tile color skips markFn and falls back to plate.
	if _, how := FitVendor("<g/>", framedArtInk, slot, &color.Tile{Tile: "#b03040"}, squircleTmpl, squircleZone, "color", true, true, markFn); how != "plate" {
		t.Errorf("far tile color how = %q, want plate", how)
	}
	// markFn returning false falls back to plate.
	if _, how := FitVendor("<g/>", framedArtInk, slot, &color.Tile{Tile: "#203040"}, squircleTmpl, squircleZone, "color", true, true, func() (string, *Ink, bool) {
		return "", nil, false
	}); how != "plate" {
		t.Errorf("declined markFn how = %q, want plate", how)
	}

	// SmallGrowth respects ring width and cap.
	var ringPts []Point
	for a := 0; a < 63; a++ {
		ang := float64(a) / 10.0
		ringPts = append(ringPts, Point{32.0 + 20.0*math.Cos(ang), 32.0 + 20.0*math.Sin(ang)})
	}
	plainGrowth := SmallGrowth(ringPts, circleZone, false, 2.0)
	ringedGrowth := SmallGrowth(ringPts, circleZone, true, 2.0)
	if math.Abs(plainGrowth-(31.0-template.SmallMargin)/20.0) > 0.01 {
		t.Errorf("plain SmallGrowth = %.4f, want ~%.4f", plainGrowth, (31.0-template.SmallMargin)/20.0)
	}
	if math.Abs(ringedGrowth-(31.0-template.SmallMargin-template.RingWidth)/20.0) > 0.01 {
		t.Errorf("ringed SmallGrowth = %.4f, want ~%.4f", ringedGrowth, (31.0-template.SmallMargin-template.RingWidth)/20.0)
	}
	if capped := SmallGrowth(ringPts, circleZone, false, 1.1); capped != 1.1 {
		t.Errorf("capped SmallGrowth = %v, want 1.1", capped)
	}
}

func TestTileZoneAndZoneScaleEdgeCases(t *testing.T) {
	// Caching calls outliner once per unique template text.
	var calls atomic.Int32
	uniqueTmpl := `<svg viewBox="0 0 64 64"><circle cx="32" cy="32" r="29.5" fill="@tile"/>@content</svg>`
	countingOutliner := func(markup string) ([][][2]float64, bool, error) {
		calls.Add(1)
		return testOutliner(markup)
	}
	z1 := TileZone(uniqueTmpl, countingOutliner)
	z2 := TileZone(uniqueTmpl, countingOutliner)
	if calls.Load() != 1 {
		t.Errorf("TileZone called outliner %d times, want 1", calls.Load())
	}
	if len(z1) != 360 || &z1[0] != &z2[0] {
		t.Errorf("TileZone did not return cached 360-element slice")
	}
	// Radius at cardinal and negative-angle directions.
	if r := ZoneRadius(z1, -1, -1); math.Abs(r-29.5) > 0.25 {
		t.Errorf("ZoneRadius(-1,-1) = %v, want ~29.5", r)
	}

	// Missing @tile shape or nil outliner falls back to InsetDefault (28.0).
	fallbackZone := TileZone(`<svg viewBox="0 0 64 64">@content</svg>`, countingOutliner)
	for d, r := range fallbackZone {
		if r != template.InsetDefault {
			t.Fatalf("fallbackZone[%d] = %v, want %v", d, r, template.InsetDefault)
		}
	}
	nilOutZone := TileZone(`<svg viewBox="0 0 64 64"><circle cx="32" cy="32" r="30" fill="@tile"/></svg>`, nil)
	if nilOutZone[0] != template.InsetDefault {
		t.Errorf("nil outliner zone[0] = %v, want %v", nilOutZone[0], template.InsetDefault)
	}

	// Off-center target binary search in ZoneScale.
	_, circleZone := loadShippedTemplate(t, "circle")
	pts := []Point{{22, 22}, {42, 22}, {42, 42}, {22, 42}}
	anchor := Point{32, 32}
	offTarget := Point{36, 32}
	sc := ZoneScale(circleZone, pts, anchor, offTarget, OpticalMargin)
	// Furthest corner from (36, 32) is (36 + 10*sc, 32 + 10*sc), whose distance from (32, 32) <= 31 - 4 = 27.
	for _, p := range pts {
		dx := offTarget[0] + sc*(p[0]-anchor[0]) - 32.0
		dy := offTarget[1] + sc*(p[1]-anchor[1]) - 32.0
		if math.Hypot(dx, dy) > ZoneRadius(circleZone, dx, dy)-OpticalMargin+1e-4 {
			t.Errorf("off-center scaled point outside margin: dist=%.4f", math.Hypot(dx, dy))
		}
	}
	// Very high scale caps at OpticalScale[1]*4.
	if big := ZoneScale(circleZone, []Point{{32.1, 32.1}}, Point{32, 32}, Point{33, 32}, 0); big != OpticalScale[1]*4.0 {
		t.Errorf("uncapped off-center ZoneScale = %v, want %v", big, OpticalScale[1]*4.0)
	}
}

func TestConcurrencySafety(t *testing.T) {
	circleTmpl, _ := loadShippedTemplate(t, "circle")
	squircleTmpl, _ := loadShippedTemplate(t, "squircle")
	raceTmpl, _ := makeTemplateWithText(t, "racecircle", `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 64 64"><circle cx="32" cy="32" r="30" fill="@tile"/>@content</svg>`)
	// Create a template whose TileZone is not yet cached so all goroutines race to compute/read it.
	uncachedText := `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 64 64"><circle cx="32" cy="32" r="28.5" fill="@tile"/>@content</svg>`
	platedInk, err := NewInk(rgbaGrid(t, 64, platedPaint(64, [4]uint8{90, 90, 96, 255}, [4]uint8{250, 250, 250, 255}, 8, 4)))
	if err != nil {
		t.Fatal(err)
	}
	loadedInk, err := LoadInk(platedInk.Dump())
	if err != nil {
		t.Fatal(err)
	}
	plainInk, err := NewInk(rgbaGrid(t, 64, func(x, y int) [4]uint8 {
		if 10 <= x && x < 50 && 12 <= y && y < 48 {
			return [4]uint8{20, 120, 220, 255}
		}
		return [4]uint8{0, 0, 0, 0}
	}))
	if err != nil {
		t.Fatal(err)
	}

	slot, _ := color.NewSlot(0.09, [2]float64{0, 0})
	slot2, _ := color.NewSlot(0.16, [2]float64{1, -1})

	var wg sync.WaitGroup
	for g := 0; g < 16; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			tmpl := circleTmpl
			if id%3 == 1 {
				tmpl = squircleTmpl
			} else if id%3 == 2 {
				tmpl = raceTmpl
			}
			for i := 0; i < 20; i++ {
				_ = TileZone(uncachedText, testOutliner)
				z := TileZone(tmpl.Text(), testOutliner)
				_ = ZoneRadius(z, float64(id-8), float64(i-10))
				_ = loadedInk.Edge()
				_ = loadedInk.Plate.Edge()
				_ = loadedInk.Plate.Mark()
				_ = loadedInk.Plate.Cells()
				_ = loadedInk.Plate.Covers(float64(10+i), float64(20+id))

				s := slot
				if i%2 == 1 {
					s = slot2
				}
				_, _, _, outline := OpticalFit(plainInk, s, nil, z)
				_ = SmallGrowth(outline, z, i%3 == 0, 1.5)
				_, _ = FitVendor("<g/>", loadedInk, s, &color.Tile{Tile: "#223344"}, tmpl, z, "color", true, true, nil)
			}
		}(g)
	}
	wg.Wait()
}
