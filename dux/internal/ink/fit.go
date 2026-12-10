package ink

import (
	"fmt"
	"math"
	"strings"
	"sync"

	"github.com/duxlabs-dev/dux-icons/internal/color"
	"github.com/duxlabs-dev/dux-icons/internal/template"
)

const (
	maxZoneCache     = 256
	maxZoneNearCache = 256
)

type fitKey struct {
	x, y, size float64
	ring       bool
	zone       *[360]float64
}

type fitEntry struct {
	scale   float64
	anchor  Point
	target  Point
	outline []Point
}

var (
	zoneCacheMu sync.RWMutex
	zoneCache   = make(map[string][]float64)

	zoneNearMu    sync.RWMutex
	zoneNearCache = make(map[*[360]float64]*[360]float64)
)

func degIndex(dx, dy float64) int {
	d := int(math.Floor(math.Atan2(dy, dx) * 180.0 / math.Pi))
	return ((d % 360) + 360) % 360
}

func defaultZone(inset float64) []float64 {
	radii := make([]float64, 360)
	for i := range radii {
		radii[i] = inset
	}
	return radii
}

// TileZone returns the 360-degree distance from the canvas center to the tile shape edge
// in templateText, using outliner to trace each matched tile shape element.
func TileZone(templateText string, outliner func(markup string) ([][][2]float64, bool, error)) []float64 {
	zoneCacheMu.RLock()
	if cached, ok := zoneCache[templateText]; ok {
		zoneCacheMu.RUnlock()
		return cached
	}
	zoneCacheMu.RUnlock()

	if outliner == nil {
		return defaultZone(template.InsetDefault)
	}

	var radiiArr [360]float64
	radii := radiiArr[:]
	half := color.Canvas / 2.0
	inf := math.Inf(1)

	for _, markup := range template.TileShapeRE.FindAllString(templateText, -1) {
		rings, _, err := outliner(markup)
		if err != nil || len(rings) == 0 {
			continue
		}
		var mine [360]float64
		for i := range mine {
			mine[i] = inf
		}
		for _, ring := range rings {
			if len(ring) == 0 {
				continue
			}
			for j := 0; j < len(ring); j++ {
				p0 := ring[j]
				p1 := ring[(j+1)%len(ring)]
				dx, dy := p1[0]-p0[0], p1[1]-p0[1]
				steps := max(1, int(math.Ceil(math.Hypot(dx, dy)/0.25)))
				for i := 0; i < steps; i++ {
					frac := float64(i) / float64(steps)
					x := p0[0] + dx*frac - half
					y := p0[1] + dy*frac - half
					deg := degIndex(x, y)
					if d := math.Hypot(x, y); d < mine[deg] {
						mine[deg] = d
					}
				}
			}
		}
		for degree := 0; degree < 360; degree++ {
			if math.IsInf(mine[degree], 1) {
				mine[degree] = math.Min(mine[(degree+359)%360], mine[(degree+1)%360])
			}
			val := mine[degree]
			if math.IsInf(val, 1) {
				val = 0.0
			}
			if val > radii[degree] {
				radii[degree] = val
			}
		}
	}

	hasRadius := false
	for _, r := range radii {
		if r != 0 {
			hasRadius = true
			break
		}
	}
	if !hasRadius {
		for i := range radii {
			radii[i] = template.InsetDefault
		}
	}

	zoneCacheMu.Lock()
	if existing, ok := zoneCache[templateText]; ok {
		zoneCacheMu.Unlock()
		return existing
	}
	if len(zoneCache) >= maxZoneCache {
		clear(zoneCache)
	}
	zoneCache[templateText] = radii
	zoneCacheMu.Unlock()
	return radii
}

// ZoneRadius returns the tile edge's distance from the canvas center toward (dx, dy),
// taking the nearer of the two adjacent whole degrees.
func ZoneRadius(zone []float64, dx, dy float64) float64 {
	if len(zone) < 360 {
		return template.InsetDefault
	}
	deg := degIndex(dx, dy)
	return math.Min(zone[deg], zone[(deg+1)%360])
}

func zoneNear(zone []float64) [360]float64 {
	if len(zone) < 360 {
		var def [360]float64
		for i := range def {
			def[i] = template.InsetDefault
		}
		return def
	}
	key := (*[360]float64)(zone)
	zoneNearMu.RLock()
	if cached, ok := zoneNearCache[key]; ok {
		zoneNearMu.RUnlock()
		return *cached
	}
	zoneNearMu.RUnlock()

	var computed [360]float64
	for d := 0; d < 360; d++ {
		computed[d] = math.Min(zone[d], zone[(d+1)%360])
	}

	zoneNearMu.Lock()
	if existing, ok := zoneNearCache[key]; ok {
		zoneNearMu.Unlock()
		return *existing
	}
	if len(zoneNearCache) >= maxZoneNearCache {
		clear(zoneNearCache)
	}
	zoneNearCache[key] = &computed
	zoneNearMu.Unlock()
	return computed
}

func dedupPoints(points []Point) []Point {
	if len(points) == 0 {
		return nil
	}
	seen := make(map[Point]struct{}, len(points))
	out := make([]Point, 0, len(points))
	for _, p := range points {
		if _, ok := seen[p]; !ok {
			seen[p] = struct{}{}
			out = append(out, p)
		}
	}
	return out
}

// ZoneScale returns the largest scale about anchor, moved onto target, keeping every point
// at least margin inside the tile edge defined by zone.
func ZoneScale(zone []float64, points []Point, anchor, target Point, margin float64) float64 {
	cx, cy := color.Canvas/2.0, color.Canvas/2.0
	near := zoneNear(zone)
	ax, ay := anchor[0], anchor[1]
	unique := dedupPoints(points)
	if math.Hypot(target[0]-cx, target[1]-cy) < 1e-9 {
		scale := math.Inf(1)
		for _, p := range unique {
			dx, dy := p[0]-ax, p[1]-ay
			if dx != 0 || dy != 0 {
				fits := (near[degIndex(dx, dy)] - margin) / math.Hypot(dx, dy)
				if fits < scale {
					scale = fits
				}
			}
		}
		return math.Max(scale, 0.0)
	}
	tx, ty := target[0], target[1]
	inside := func(scale float64) bool {
		for _, p := range unique {
			dx := tx + scale*(p[0]-ax) - cx
			dy := ty + scale*(p[1]-ay) - cy
			if math.Hypot(dx, dy) > near[degIndex(dx, dy)]-margin {
				return false
			}
		}
		return true
	}
	low, high := 0.0, OpticalScale[1]*4.0
	if inside(high) {
		return high
	}
	for i := 0; i < 24; i++ {
		middle := (low + high) / 2.0
		if inside(middle) {
			low = middle
		} else {
			high = middle
		}
	}
	return low
}

// Placed wraps content in a transform scaling by scale about anchor and translating anchor onto target.
func Placed(content string, scale float64, anchor, target Point) string {
	tx := target[0] - scale*anchor[0]
	ty := target[1] - scale*anchor[1]
	return fmt.Sprintf(`<g transform="translate(%s %s) scale(%s)">%s</g>`,
		color.Fmt(tx), color.Fmt(ty), color.Fmt(scale, 6), content)
}

// CoverScale returns (limit, least, ok) scales about anchor: BleedRatio times the scale where
// the plate's sides meet zone, and the smallest scale up to limit covering zone plus BleedOver.
func CoverScale(plate *Plate, zone []float64, at func(Point) Point, anchor Point) (limit, least float64, ok bool) {
	if plate == nil || len(zone) < 360 {
		return 0, 0, false
	}
	center := Point{color.Canvas / 2.0, color.Canvas / 2.0}
	x0, y0, x1, y1 := plate.Box[0], plate.Box[1], plate.Box[2], plate.Box[3]
	sides := []Point{
		at(Point{(x0 + x1) / 2.0, y0}),
		at(Point{x1, (y0 + y1) / 2.0}),
		at(Point{(x0 + x1) / 2.0, y1}),
		at(Point{x0, (y0 + y1) / 2.0}),
	}
	touch := ZoneScale(zone, sides, anchor, center, 0.0)
	corner := at(Point{0.0, 0.0})
	k := (at(Point{color.Canvas, color.Canvas})[0] - corner[0]) / color.Canvas
	if k == 0 {
		return touch * BleedRatio, 0, false
	}
	covered := func(scale float64) bool {
		for degree := 0; degree < 360; degree += 2 {
			r := zone[degree] + BleedOver
			rad := float64(degree) * math.Pi / 180.0
			px := anchor[0] + r*math.Cos(rad)/scale
			py := anchor[1] + r*math.Sin(rad)/scale
			if !plate.Covers((px-corner[0])/k, (py-corner[1])/k) {
				return false
			}
		}
		return true
	}
	low, high := touch, touch*BleedRatio
	if touch == 0 || !covered(high) {
		return high, 0, false
	}
	for i := 0; i < 20; i++ {
		middle := (low + high) / 2.0
		if covered(middle) {
			high = middle
		} else {
			low = middle
		}
	}
	return touch * BleedRatio, high, true
}

// BleedScale returns CoverScale's least bleed scale, or false when unachievable or when it would crop the mark.
func BleedScale(plate *Plate, zone []float64, at func(Point) Point, anchor Point) (float64, bool) {
	if plate == nil {
		return 0, false
	}
	_, scale, ok := CoverScale(plate, zone, at, anchor)
	if !ok {
		return 0, false
	}
	markPts := plate.Mark()
	pts := make([]Point, len(markPts))
	for i, p := range markPts {
		pts[i] = at(p)
	}
	center := Point{color.Canvas / 2.0, color.Canvas / 2.0}
	if ZoneScale(zone, pts, anchor, center, BleedMargin) < scale {
		return 0, false
	}
	return scale, true
}

// MarkScale returns the placement scale about anchor for a plate's mark drawn alone without its plate.
func MarkScale(plate *Plate, mark *Ink, zone []float64, at func(Point) Point, anchor Point) float64 {
	limit, least, ok := CoverScale(plate, zone, at, anchor)
	use := limit
	if ok {
		use = least
	}
	edgePts := mark.Edge()
	pts := make([]Point, len(edgePts))
	for i, p := range edgePts {
		pts[i] = at(p)
	}
	center := Point{color.Canvas / 2.0, color.Canvas / 2.0}
	safe := ZoneScale(zone, pts, anchor, center, OpticalMargin)
	return math.Min(use, safe)
}

// Masked wraps content in an SVG mask matching the tile shapes of tmpl under BleedID.
func Masked(content string, tmpl *template.Templates) string {
	var text string
	if tmpl != nil {
		text = tmpl.Text()
	}
	var shapesB strings.Builder
	for _, m := range template.TileShapeRE.FindAllString(text, -1) {
		shapesB.WriteString(strings.ReplaceAll(m, `fill="@tile"`, `fill="#fff"`))
	}
	size := color.Fmt(color.Canvas)
	return fmt.Sprintf(
		`<mask id="%s" maskUnits="userSpaceOnUse" x="0" y="0" width="%s" height="%s">%s</mask>`+
			`<g mask="url(#%s)">%s</g>`,
		BleedID, size, size, shapesB.String(), BleedID, content,
	)
}

func labDistance(a, b [3]float64) float64 {
	d0, d1, d2 := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return math.Sqrt(d0*d0 + d1*d1 + d2*d2)
}

// FitVendor places vendor art content inside slot on tile according to ink, style, optical, bleed, and markFn,
// returning the transformed SVG markup and the fit mode ("bleed", "mark", "reach", "plate", "optical", or "none").
func FitVendor(
	content string,
	ink *Ink,
	slot color.Slot,
	tile *color.Tile,
	tmpl *template.Templates,
	zone []float64,
	style string,
	optical, bleed bool,
	markFn func() (string, *Ink, bool),
) (string, string) {
	inset := template.InsetDefault
	if tmpl != nil {
		inset = tmpl.Inset()
	}
	if len(zone) < 360 {
		zone = defaultZone(inset)
	}
	hasReach := tile != nil && tile.Reach > 0
	hasRing := tile != nil && tile.Ring != ""
	if ink != nil && !ink.Reliable {
		ink = nil
	}
	var plate *Plate
	if ink != nil {
		plate = ink.Plate
	}
	k := slot.Size / color.Canvas
	at := func(p Point) Point {
		return Point{slot.X + k*p[0], slot.Y + k*p[1]}
	}

	if plate != nil {
		anchor := at(Point{(plate.Box[0] + plate.Box[2]) / 2.0, (plate.Box[1] + plate.Box[3]) / 2.0})
		if bleed && style == "color" && tile != nil && !hasRing {
			center := Point{color.Canvas / 2.0, color.Canvas / 2.0}
			if scale, ok := BleedScale(plate, zone, at, anchor); ok {
				return Masked(Placed(content, scale, anchor, center), tmpl), "bleed"
			}
			if markFn != nil {
				tileRGB, err1 := color.ParseHex(tile.Tile)
				plateRGB, err2 := color.ParseHex(plate.Color)
				if err1 == nil && err2 == nil {
					near := labDistance(color.RGBToLab(tileRGB), color.RGBToLab(plateRGB))
					if near <= MarkNear[0] {
						if aloneContent, aloneInk, ok := markFn(); ok && aloneInk != nil {
							drawn := Placed(aloneContent, MarkScale(plate, aloneInk, zone, at, anchor), anchor, center)
							return Masked(drawn, tmpl), "mark"
						}
					}
				}
			}
		}
	}

	if hasReach {
		return template.Grow(content, template.ReachScale(tile.Reach, slot, inset, hasRing)), "reach"
	}
	if ink == nil || !optical {
		return content, "none"
	}
	scale, anchor, target, _ := OpticalFit(ink, slot, tile, zone)
	how := "optical"
	if plate != nil {
		how = "plate"
	}
	return Placed(content, scale, anchor, target), how
}

// OpticalFit computes and caches (scale, anchor, target, outline) for placing ink inside slot and tile shape zone.
func OpticalFit(ink *Ink, slot color.Slot, tile *color.Tile, zone []float64) (scale float64, anchor Point, target Point, outline []Point) {
	ring := tile != nil && tile.Ring != ""
	var zp *[360]float64
	if len(zone) >= 360 {
		zp = (*[360]float64)(zone)
	} else {
		zone = defaultZone(template.InsetDefault)
	}
	key := fitKey{x: slot.X, y: slot.Y, size: slot.Size, ring: ring, zone: zp}
	if zp != nil {
		ink.fitsMu.RLock()
		if entry, ok := ink.fits[key]; ok {
			ink.fitsMu.RUnlock()
			return entry.scale, entry.anchor, entry.target, entry.outline
		}
		ink.fitsMu.RUnlock()
	}

	plate := ink.Plate
	k := slot.Size / color.Canvas
	target = Point{slot.X + slot.Size/2.0, slot.Y + slot.Size/2.0}
	var box [4]float64
	var cover float64
	if plate != nil {
		box, cover = plate.Box, plate.Cover
	} else {
		box, cover = ink.Box, ink.Cover
	}
	edge := ink.Edge()
	mid := Point{(box[0] + box[2]) / 2.0, (box[1] + box[3]) / 2.0}
	if plate != nil {
		anchor = Point{slot.X + k*mid[0], slot.Y + k*mid[1]}
	} else {
		limit := OpticalShift * color.Canvas
		ax := mid[0] + math.Max(-limit, math.Min(limit, OpticalPull*(ink.Center[0]-mid[0])))
		ay := mid[1] + math.Max(-limit, math.Min(limit, OpticalPull*(ink.Center[1]-mid[1])))
		anchor = Point{slot.X + k*ax, slot.Y + k*ay}
	}
	area := (box[2] - box[0]) * (box[3] - box[1]) * k * k
	span := math.Max(box[2]-box[0], box[3]-box[1]) * k
	if area <= 0 || span <= 0 {
		return 1.0, target, target, nil
	}
	scale = slot.Size / math.Sqrt(area) * math.Pow(OpticalCover/math.Max(cover, 0.01), OpticalDensity)
	scale = math.Min(scale, slot.Size*OpticalSpan/span)
	low, high := OpticalScale[0], OpticalScale[1]
	margin := OpticalMargin
	if ring {
		margin += template.RingWidth
	}
	x0, y0 := slot.X, slot.Y
	uniqueEdge := dedupPoints(edge)
	points := make([]Point, len(uniqueEdge))
	for i, p := range uniqueEdge {
		points[i] = Point{x0 + k*p[0], y0 + k*p[1]}
	}
	scale = math.Max(low, math.Min(high, math.Min(scale, ZoneScale(zone, points, anchor, target, margin))))
	outline = make([]Point, len(points))
	for i, p := range points {
		outline[i] = Point{
			target[0] + scale*(p[0]-anchor[0]),
			target[1] + scale*(p[1]-anchor[1]),
		}
	}

	if zp != nil {
		ink.fitsMu.Lock()
		if ink.fits == nil {
			ink.fits = make(map[fitKey]fitEntry)
		}
		if existing, ok := ink.fits[key]; ok {
			ink.fitsMu.Unlock()
			return existing.scale, existing.anchor, existing.target, existing.outline
		}
		ink.fits[key] = fitEntry{scale: scale, anchor: anchor, target: target, outline: outline}
		ink.fitsMu.Unlock()
	}
	return scale, anchor, target, outline
}

// SmallGrowth computes growth about the canvas center up to cap for fitted art at small sizes,
// keeping outline SmallMargin (plus RingWidth if ring) inside zone.
func SmallGrowth(outline []Point, zone []float64, ring bool, cap float64) float64 {
	center := Point{color.Canvas / 2.0, color.Canvas / 2.0}
	margin := template.SmallMargin
	if ring {
		margin += template.RingWidth
	}
	return math.Max(1.0, math.Min(cap, ZoneScale(zone, outline, center, center, margin)))
}
