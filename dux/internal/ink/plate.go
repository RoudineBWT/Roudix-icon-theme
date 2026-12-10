package ink

import (
	"encoding/base64"
	"fmt"
	"image"
	imgcolor "image/color"
	"math"
	"slices"
	"strings"
	"sync"

	"github.com/duxlabs-dev/dux-icons/internal/color"
	"github.com/duxlabs-dev/dux-icons/internal/raster"
)

const (
	// SpreadBuckets splits the eighth of a turn from an axis to a diagonal that Spread measures.
	SpreadBuckets = 9

	plateImageMinAlpha   = 250
	plateImageShapeAlpha = 128
)

// PlateMeasure describes whether an image is drawn on a backing plate, along with band and cover metrics.
type PlateMeasure struct {
	Plate         [3]uint8
	Plated, Rim   bool
	Square, Round float64
	Band, Cover   float64
	Outer         float64
}

// Plate describes a solid backing shape detected under vendor art: its bounding box,
// fill cover, row runs, mark runs, cell mask, and representative hex color.
type Plate struct {
	Box   [4]float64
	Cover float64
	Runs  map[int]Run
	Marks map[int]Run
	Color string
	N     int

	places    int
	cellsBits []byte

	edgeOnce  sync.Once
	edge      []Point
	markOnce  sync.Once
	mark      []Point
	cellsOnce sync.Once
	cells     []bool
}

// Edge returns the outer corner points of the plate's row runs in canvas units.
func (p *Plate) Edge() []Point {
	p.edgeOnce.Do(func() {
		p.edge = runEdge(p.Runs, color.Canvas/float64(p.N), p.places)
	})
	return p.edge
}

// Mark returns the outer corner points of the plate's interior mark runs in canvas units.
func (p *Plate) Mark() []Point {
	p.markOnce.Do(func() {
		p.mark = runEdge(p.Marks, color.Canvas/float64(p.N), p.places)
	})
	return p.mark
}

// Cells returns the flat row-major N*N cell mask covered by the plate.
func (p *Plate) Cells() []bool {
	p.cellsOnce.Do(func() {
		if p.cells == nil && len(p.cellsBits) > 0 {
			p.cells = unpackCells(p.cellsBits, p.N*p.N)
		}
	})
	return p.cells
}

// Covers reports whether canvas coordinate (x, y) lies inside a cell covered by the plate.
func (p *Plate) Covers(x, y float64) bool {
	if p == nil || p.N <= 0 || math.IsNaN(x) || math.IsNaN(y) {
		return false
	}
	col := int(math.Floor(x * float64(p.N) / color.Canvas))
	row := int(math.Floor(y * float64(p.N) / color.Canvas))
	if col < 0 || col >= p.N || row < 0 || row >= p.N {
		return false
	}
	if len(p.cellsBits) > 0 {
		count := p.N * p.N
		bit := count - 1 - row*p.N - col
		byteIdx := len(p.cellsBits) - 1 - (bit >> 3)
		if byteIdx < 0 || byteIdx >= len(p.cellsBits) {
			return false
		}
		return (p.cellsBits[byteIdx]>>uint(bit&7))&1 != 0
	}
	if p.cells == nil {
		return false
	}
	return p.cells[row*p.N+col]
}

func runsOf(flags []bool, n int) map[int]Run {
	runs := make(map[int]Run)
	for row := 0; row < n; row++ {
		base := row * n
		first, last, count := -1, -1, 0
		for col := 0; col < n; col++ {
			if flags[base+col] {
				if first < 0 {
					first = col
				}
				last = col
				count++
			}
		}
		if count > 0 {
			runs[row] = Run{First: first, Last: last, Count: count}
		}
	}
	return runs
}

func sortedRunRows(runs map[int]Run) []int {
	rows := make([]int, 0, len(runs))
	for row := range runs {
		rows = append(rows, row)
	}
	slices.Sort(rows)
	return rows
}

func runEdge(runs map[int]Run, unit float64, places int) []Point {
	if len(runs) == 0 {
		return nil
	}
	rows := sortedRunRows(runs)
	top := 0
	for _, row := range rows {
		if row+1 > top {
			top = row + 1
		}
		if last := runs[row].Last + 1; last > top {
			top = last
		}
	}
	at := make([]float64, top+1)
	for k := 0; k <= top; k++ {
		v := float64(k) * unit
		if places >= 0 {
			v = roundTo(v, places)
		}
		at[k] = v
	}
	edge := make([]Point, 0, len(rows)*4)
	for _, row := range rows {
		r := runs[row]
		y0, y1 := at[row], at[row+1]
		for _, x := range [2]float64{at[r.First], at[r.Last+1]} {
			edge = append(edge, Point{x, y0}, Point{x, y1})
		}
	}
	return edge
}

func boxOf(runs map[int]Run, unit float64) [4]float64 {
	firstRow := true
	var x0, x1, y0, y1 int
	for row, r := range runs {
		if firstRow {
			x0, x1, y0, y1 = r.First, r.Last+1, row, row+1
			firstRow = false
			continue
		}
		if r.First < x0 {
			x0 = r.First
		}
		if r.Last+1 > x1 {
			x1 = r.Last + 1
		}
		if row < y0 {
			y0 = row
		}
		if row+1 > y1 {
			y1 = row + 1
		}
	}
	return [4]float64{float64(x0) * unit, float64(y0) * unit, float64(x1) * unit, float64(y1) * unit}
}

func packRuns(runs map[int]Run, n int) string {
	data := make([]byte, 2*n)
	for row, r := range runs {
		if row >= 0 && row < n {
			data[2*row] = byte(r.First)
			data[2*row+1] = byte(r.Last + 1)
		}
	}
	return base64.StdEncoding.EncodeToString(data)
}

func unpackRuns(text string, n int) (map[int]Run, error) {
	if strings.ContainsAny(text, "\r\n") {
		return nil, fmt.Errorf("runs: invalid base64")
	}
	data, err := base64.StdEncoding.DecodeString(text)
	if err != nil {
		return nil, fmt.Errorf("runs: %w", err)
	}
	if len(data) != 2*n {
		return nil, fmt.Errorf("runs: expected %d bytes, got %d", 2*n, len(data))
	}
	runs := make(map[int]Run)
	for row := 0; row < n; row++ {
		first, end := int(data[2*row]), int(data[2*row+1])
		if end != 0 {
			if !(first < end && end <= n) {
				return nil, fmt.Errorf("runs: invalid span (%d, %d) at row %d", first, end, row)
			}
			runs[row] = Run{First: first, Last: end - 1, Count: end - first}
		}
	}
	return runs, nil
}

func packCells(cells []bool) []byte {
	count := len(cells)
	byteLen := count/8 + 1
	bits := make([]byte, byteLen)
	for idx, c := range cells {
		if c {
			bit := count - 1 - idx
			bits[byteLen-1-(bit>>3)] |= 1 << uint(bit&7)
		}
	}
	return bits
}

func unpackCells(bits []byte, count int) []bool {
	out := make([]bool, count)
	byteLen := len(bits)
	for idx := 0; idx < count; idx++ {
		bit := count - 1 - idx
		if (bits[byteLen-1-(bit>>3)]>>uint(bit&7))&1 != 0 {
			out[idx] = true
		}
	}
	return out
}

func outlineDepth(shape []bool, w, h int) []float64 {
	pw, ph := w+2, h+2
	depth := make([]float64, pw*ph)
	inf := math.Inf(1)
	for row := 0; row < h; row++ {
		start := (row+1)*pw + 1
		sOff := row * w
		for col := 0; col < w; col++ {
			if shape[sOff+col] {
				depth[start+col] = inf
			}
		}
	}
	diag := math.Sqrt2
	for i := pw + 1; i < pw*(h+1)-1; i++ {
		if depth[i] != 0 {
			d := depth[i]
			d = math.Min(d, depth[i-1]+1)
			d = math.Min(d, depth[i-pw]+1)
			d = math.Min(d, depth[i-pw-1]+diag)
			d = math.Min(d, depth[i-pw+1]+diag)
			depth[i] = d
		}
	}
	for i := pw*(h+1) - 2; i > pw; i-- {
		if depth[i] != 0 {
			d := depth[i]
			d = math.Min(d, depth[i+1]+1)
			d = math.Min(d, depth[i+pw]+1)
			d = math.Min(d, depth[i+pw+1]+diag)
			d = math.Min(d, depth[i+pw-1]+diag)
			depth[i] = d
		}
	}
	out := make([]float64, w*h)
	for row := 0; row < h; row++ {
		copy(out[row*w:(row+1)*w], depth[(row+1)*pw+1:(row+1)*pw+1+w])
	}
	return out
}

type plateCell struct {
	index int
	x, y  float64
	rgb   [3]uint8
	lab   [3]float64
}

type labPlane [3][3]float64

func cellNearPlane(plane labPlane, c plateCell) bool {
	if math.Abs(c.lab[0]-(plane[0][0]+plane[0][1]*c.x+plane[0][2]*c.y)) >= PlateLightNear {
		return false
	}
	da := c.lab[1] - (plane[1][0] + plane[1][1]*c.x + plane[1][2]*c.y)
	db := c.lab[2] - (plane[2][0] + plane[2][1]*c.x + plane[2][2]*c.y)
	return da*da+db*db < PlateChromaNear*PlateChromaNear
}

func nearPlane(plane labPlane, cells []plateCell) []plateCell {
	var near []plateCell
	for _, c := range cells {
		if cellNearPlane(plane, c) {
			near = append(near, c)
		}
	}
	return near
}

func det3(a [3][3]float64) float64 {
	return a[0][0]*(a[1][1]*a[2][2]-a[1][2]*a[2][1]) -
		a[0][1]*(a[1][0]*a[2][2]-a[1][2]*a[2][0]) +
		a[0][2]*(a[1][0]*a[2][1]-a[1][1]*a[2][0])
}

func fitPlane(cells []plateCell) (labPlane, bool) {
	if len(cells) < PlateMinFitted {
		return labPlane{}, false
	}
	var sx, sy, sxx, sxy, syy float64
	var sums [3][3]float64
	for _, c := range cells {
		sx += c.x
		sy += c.y
		sxx += c.x * c.x
		sxy += c.x * c.y
		syy += c.y * c.y
		for ch, val := range c.lab {
			sums[ch][0] += val
			sums[ch][1] += c.x * val
			sums[ch][2] += c.y * val
		}
	}
	m := [3][3]float64{
		{float64(len(cells)), sx, sy},
		{sx, sxx, sxy},
		{sy, sxy, syy},
	}
	d := det3(m)
	if math.Abs(d) < 1e-6 {
		return labPlane{}, false
	}
	var out labPlane
	for ch := 0; ch < 3; ch++ {
		rhs := sums[ch]
		for col := 0; col < 3; col++ {
			sub := m
			sub[0][col] = rhs[0]
			sub[1][col] = rhs[1]
			sub[2][col] = rhs[2]
			out[ch][col] = det3(sub) / d
		}
	}
	return out, true
}

func sameCellSlice(a, b []plateCell) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].index != b[i].index {
			return false
		}
	}
	return true
}

type bandBucket struct {
	key   int
	count int
	sumL  float64
	sumA  float64
	sumB  float64
}

type bandFit struct {
	plane   labPlane
	members []plateCell
}

func readBand(band, shape []plateCell) (plane labPlane, share float64, covered []plateCell, rgb [3]uint8, ok bool) {
	if len(band) == 0 {
		return labPlane{}, 0, nil, [3]uint8{}, false
	}
	bucketsMap := make(map[int]*bandBucket)
	for _, c := range band {
		key := (int(c.rgb[0]>>4) << 8) | (int(c.rgb[1]>>4) << 4) | int(c.rgb[2]>>4)
		b := bucketsMap[key]
		if b == nil {
			b = &bandBucket{key: key}
			bucketsMap[key] = b
		}
		b.count++
		b.sumL += c.lab[0]
		b.sumA += c.lab[1]
		b.sumB += c.lab[2]
	}
	buckets := make([]*bandBucket, 0, len(bucketsMap))
	for _, b := range bucketsMap {
		buckets = append(buckets, b)
	}
	slices.SortFunc(buckets, func(a, b *bandBucket) int {
		if a.count != b.count {
			return b.count - a.count
		}
		return a.key - b.key
	})
	if len(buckets) > PlateStarts {
		buckets = buckets[:PlateStarts]
	}
	fits := make([]bandFit, 0, len(buckets))
	for _, b := range buckets {
		cnt := float64(b.count)
		p := labPlane{
			{b.sumL / cnt, 0, 0},
			{b.sumA / cnt, 0, 0},
			{b.sumB / cnt, 0, 0},
		}
		members := nearPlane(p, band)
		for step := 0; step < PlateFitSteps; step++ {
			fitted, valid := fitPlane(members)
			if !valid {
				break
			}
			found := nearPlane(fitted, band)
			p = fitted
			if sameCellSlice(found, members) {
				break
			}
			members = found
		}
		fits = append(fits, bandFit{plane: p, members: members})
	}
	order := make([]int, len(fits))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int {
		if len(fits[a].members) != len(fits[b].members) {
			return len(fits[b].members) - len(fits[a].members)
		}
		return a - b
	})
	var bestMembers []plateCell
	hasBest := false
	for _, idx := range order {
		found := nearPlane(fits[idx].plane, shape)
		if !hasBest {
			plane, bestMembers, covered = fits[idx].plane, fits[idx].members, found
			hasBest = true
		}
		if float64(len(found)) < PlateMaxCover*float64(len(shape)) {
			plane, bestMembers, covered = fits[idx].plane, fits[idx].members, found
			break
		}
	}
	if len(bestMembers) == 0 {
		return labPlane{}, 0, nil, [3]uint8{}, false
	}
	sortedMembers := slices.Clone(bestMembers)
	slices.SortStableFunc(sortedMembers, func(a, b plateCell) int {
		if a.lab[0] < b.lab[0] {
			return -1
		}
		if a.lab[0] > b.lab[0] {
			return 1
		}
		return 0
	})
	middle := sortedMembers[len(sortedMembers)/2]
	return plane, float64(len(bestMembers)) / float64(len(band)), covered, middle.rgb, true
}

func bandFillShares(opaque func(x, y int) bool, x0, y0, x1, y1 int) (square, round float64) {
	cx := float64(x0+x1-1) / 2.0
	cy := float64(y0+y1-1) / 2.0
	rx := float64(x1-x0-1) / 2.0
	ry := float64(y1-y0-1) / 2.0
	if rx <= 0 || ry <= 0 {
		return 0, 0
	}
	var sqTotal, sqOpaque, rdTotal, rdOpaque int
	for y := y0; y < y1; y++ {
		ey := math.Abs(float64(y)-cy) / ry
		for x := x0; x < x1; x++ {
			ex := math.Abs(float64(x)-cx) / rx
			outer := math.Max(ex, ey)
			op := 0
			if opaque(x, y) {
				op = 1
			}
			if PlateSquareBand[0] < outer && outer < PlateSquareBand[1] {
				sqTotal++
				sqOpaque += op
			}
			if r := math.Hypot(ex, ey); PlateRoundBand[0] < r && r < PlateRoundBand[1] {
				rdTotal++
				rdOpaque += op
			}
		}
	}
	return float64(sqOpaque) / float64(max(sqTotal, 1)), float64(rdOpaque) / float64(max(rdTotal, 1))
}

func bandFill(alpha []float64, n int, box [4]int) float64 {
	sq, rd := bandFillShares(func(x, y int) bool {
		return alpha[y*n+x] >= PlateAlpha
	}, box[0], box[1], box[2], box[3])
	return math.Max(sq, rd)
}

func nrgbaOf(img image.Image) *image.NRGBA {
	if n, ok := img.(*image.NRGBA); ok {
		return n
	}
	b := img.Bounds()
	n := image.NewNRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			n.SetNRGBA(x, y, imgcolor.NRGBAModel.Convert(img.At(x, y)).(imgcolor.NRGBA))
		}
	}
	return n
}

// MeasureImage detects whether img sits on a backing plate and reports its band fill and coverage metrics.
func MeasureImage(img image.Image) PlateMeasure {
	if img == nil || img.Bounds().Empty() {
		return PlateMeasure{}
	}
	nrgba := nrgbaOf(img)
	b := nrgba.Bounds()
	minX, minY, maxX, maxY := b.Max.X, b.Max.Y, b.Min.X-1, b.Min.Y-1
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if nrgba.NRGBAAt(x, y).A >= plateImageShapeAlpha {
				minX, minY, maxX, maxY = min(minX, x), min(minY, y), max(maxX, x), max(maxY, y)
			}
		}
	}
	if maxX < minX {
		return PlateMeasure{}
	}
	box := image.Rect(minX, minY, maxX+1, maxY+1)
	cx, cy := float64(box.Min.X+box.Max.X-1)/2, float64(box.Min.Y+box.Max.Y-1)/2
	rx, ry := float64(box.Dx()-1)/2, float64(box.Dy()-1)/2
	if rx <= 0 || ry <= 0 {
		return PlateMeasure{}
	}

	sqShare, rdShare := bandFillShares(func(x, y int) bool {
		return nrgba.NRGBAAt(x, y).A >= plateImageMinAlpha
	}, box.Min.X, box.Min.Y, box.Max.X, box.Max.Y)

	w, h := b.Dx(), b.Dy()
	flags := make([]bool, w*h)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		rowOff := (y - b.Min.Y) * w
		for x := b.Min.X; x < b.Max.X; x++ {
			flags[rowOff+(x-b.Min.X)] = nrgba.NRGBAAt(x, y).A >= plateImageShapeAlpha
		}
	}
	depth := outlineDepth(flags, w, h)
	half := max(rx, ry)
	labs := make(map[[3]uint8][3]float64)
	var shape, outer, edge []plateCell
	for y := b.Min.Y; y < b.Max.Y; y++ {
		rowOff := (y - b.Min.Y) * w
		for x := b.Min.X; x < b.Max.X; x++ {
			p := nrgba.NRGBAAt(x, y)
			if p.A < plateImageShapeAlpha {
				continue
			}
			rgb := [3]uint8{p.R, p.G, p.B}
			lab, ok := labs[rgb]
			if !ok {
				lab = color.RGBToLab(rgb)
				labs[rgb] = lab
			}
			idx := rowOff + (x - b.Min.X)
			px := plateCell{
				index: idx,
				x:     (float64(x) - cx) / half,
				y:     (float64(y) - cy) / half,
				rgb:   rgb,
				lab:   lab,
			}
			shape = append(shape, px)
			if p.A < plateImageMinAlpha {
				continue
			}
			switch d := depth[idx] / half; {
			case PlateOuter[0] < d && d <= PlateOuter[1]:
				outer = append(outer, px)
			case d <= PlateRim:
				edge = append(edge, px)
			}
		}
	}

	shapeLen := float64(max(len(shape), 1))
	_, innerShare, innerCovered, innerRGB, innerOK := readBand(outer, shape)
	innerCover := float64(len(innerCovered)) / shapeLen
	_, rimShare, rimCovered, rimRGB, rimOK := readBand(edge, shape)
	rimCover := float64(len(rimCovered)) / shapeLen

	m := PlateMeasure{Square: sqShare, Round: rdShare, Outer: innerShare}
	fill := max(sqShare, rdShare)
	if innerOK && fill >= PlateBandFill && innerShare > PlateBandShare[0] && innerCover > PlateArtCover[0] && innerCover < PlateMaxCover {
		m.Plate, m.Plated, m.Rim, m.Band, m.Cover = innerRGB, true, false, innerShare, innerCover
		return m
	}
	if rimOK && fill >= PlateBandFill && rimShare > PlateBandShare[1] && rimCover > PlateArtCover[1] && rimCover < PlateMaxCover {
		m.Plate, m.Plated, m.Rim, m.Band, m.Cover = rimRGB, true, true, rimShare, rimCover
		return m
	}
	m.Plate, m.Band, m.Cover = innerRGB, innerShare, innerCover
	return m
}

// Spread returns Reach in each of SpreadBuckets equal slices between an axis and a diagonal.
func Spread(img image.Image) []float64 {
	spread := make([]float64, SpreadBuckets)
	b := img.Bounds()
	half := float64(max(b.Dx(), b.Dy())) / 2
	if half == 0 {
		return spread
	}
	cx, cy := float64(b.Min.X+b.Max.X)/2, float64(b.Min.Y+b.Max.Y)/2
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a>>8 < plateImageShapeAlpha {
				continue
			}
			dx := max(math.Abs(float64(x)-cx), math.Abs(float64(x+1)-cx))
			dy := max(math.Abs(float64(y)-cy), math.Abs(float64(y+1)-cy))
			along, across := max(dx, dy), min(dx, dy)
			slice := min(int(math.Atan2(across, along)/(math.Pi/4)*SpreadBuckets), SpreadBuckets-1)
			spread[slice] = max(spread[slice], math.Hypot(dx, dy)/half)
		}
	}
	return spread
}

// Reach returns how far the icon's at least half-opaque pixels reach from center in half-side units.
func Reach(img image.Image) float64 {
	return slices.Max(Spread(img))
}

func gridBoxCoords(runs map[int]Run, unit float64) (int, int, int, int) {
	b := boxOf(runs, unit)
	return int(math.RoundToEven(b[0] / unit)),
		int(math.RoundToEven(b[1] / unit)),
		int(math.RoundToEven(b[2] / unit)),
		int(math.RoundToEven(b[3] / unit))
}

// FindPlate detects and returns the backing Plate under grid, or nil when the art has none.
func FindPlate(grid *raster.InkGrid) *Plate {
	if grid == nil || grid.N < 2 || len(grid.Alpha) != grid.N*grid.N || len(grid.RGB) != grid.N*grid.N {
		return nil
	}
	n := grid.N
	unit := color.Canvas / float64(n)
	flags := make([]bool, n*n)
	for i, a := range grid.Alpha {
		flags[i] = a >= InkAlpha
	}
	drawn := runsOf(flags, n)
	if len(drawn) == 0 {
		return nil
	}
	x0, y0, x1, y1 := gridBoxCoords(drawn, unit)
	if float64(min(x1-x0, y1-y0)) < PlateSpan*float64(n) {
		return nil
	}
	m := n / 2
	halfAlpha := make([]float64, m*m)
	for i := 0; i < m*m; i++ {
		halfAlpha[i] = grid.Alpha[2*(i/m)*n+2*(i%m)]
	}
	if bandFill(halfAlpha, m, [4]int{x0 / 2, y0 / 2, x1 / 2, y1 / 2}) < PlateBandFill {
		return nil
	}
	cx := float64(x0+x1-1) / 2.0
	cy := float64(y0+y1-1) / 2.0
	half := float64(max(x1-x0-1, y1-y0-1)) / 2.0
	if half <= 0 {
		return nil
	}
	depth := outlineDepth(flags, n, n)
	labs := make(map[[3]uint8][3]float64)
	cells := make(map[int]plateCell)
	cellOf := func(index int) plateCell {
		if c, ok := cells[index]; ok {
			return c
		}
		a := grid.Alpha[index]
		if a == 0 {
			a = 1.0
		}
		k := 255.0 / a
		rgbF := grid.RGB[index]
		rgb := [3]uint8{
			uint8(max(0, min(255, int(math.RoundToEven(rgbF[0]*k))))),
			uint8(max(0, min(255, int(math.RoundToEven(rgbF[1]*k))))),
			uint8(max(0, min(255, int(math.RoundToEven(rgbF[2]*k))))),
		}
		lab, ok := labs[rgb]
		if !ok {
			lab = color.RGBToLab(rgb)
			labs[rgb] = lab
		}
		c := plateCell{
			index: index,
			x:     (float64(index%n) - cx) / half,
			y:     (float64(index/n) - cy) / half,
			rgb:   rgb,
			lab:   lab,
		}
		cells[index] = c
		return c
	}

	var sampled []int
	var bands [2][]int
	for index, inside := range flags {
		if !inside || index%2 != 0 || (index/n)%2 != 0 {
			continue
		}
		sampled = append(sampled, index)
		if grid.Alpha[index] >= PlateAlpha {
			deep := depth[index] / half
			if PlateOuter[0] < deep && deep <= PlateOuter[1] {
				bands[0] = append(bands[0], index)
			} else if deep <= PlateRim {
				bands[1] = append(bands[1], index)
			}
		}
	}
	shape := make([]plateCell, len(sampled))
	for i, idx := range sampled {
		shape[i] = cellOf(idx)
	}
	for kind := 0; kind < 2; kind++ {
		bandCells := make([]plateCell, len(bands[kind]))
		for i, idx := range bands[kind] {
			bandCells[i] = cellOf(idx)
		}
		plane, share, covered, rgb, ok := readBand(bandCells, shape)
		if !ok {
			continue
		}
		coverShare := float64(len(covered)) / float64(len(shape))
		if share > PlateBandShare[kind] && PlateArtCover[kind] < coverShare && coverShare < PlateMaxCover {
			nearSampled := make([]bool, n*n)
			for _, c := range covered {
				nearSampled[c.index] = true
			}
			near := func(index int) bool {
				if index%2 != 0 || (index/n)%2 != 0 {
					return cellNearPlane(plane, cellOf(index))
				}
				return nearSampled[index]
			}
			return plateShape(grid, flags, near, rgb)
		}
	}
	return nil
}

func plateShape(grid *raster.InkGrid, shapeFlags []bool, near func(int) bool, rgb [3]uint8) *Plate {
	n := grid.N
	unit := color.Canvas / float64(n)
	cells := make([]bool, n*n)
	for row := 0; row < n; row++ {
		start := row * n
		first := -1
		for col := 0; col < n; col++ {
			if shapeFlags[start+col] && near(start+col) {
				first = col
				break
			}
		}
		if first < 0 {
			continue
		}
		last := first
		for col := n - 1; col >= first; col-- {
			if shapeFlags[start+col] && near(start+col) {
				last = col
				break
			}
		}
		copy(cells[start+first:start+last+1], shapeFlags[start+first:start+last+1])
	}
	rows := runsOf(cells, n)
	if len(rows) == 0 {
		return nil
	}
	rawBox := boxOf(rows, unit)
	x0, y0, x1, y1 := gridBoxCoords(rows, unit)
	if float64(min(x1-x0, y1-y0)) < PlateSpan*float64(n) {
		return nil
	}
	solid, area := 0, 0
	for row := y0; row < y1; row++ {
		if r, ok := rows[row]; ok && r.Count == r.Last-r.First+1 {
			solid++
		}
	}
	for _, r := range rows {
		area += r.Count
	}
	if float64(solid) < PlateSolid*float64(y1-y0) || float64(area) < PlateFill*float64((x1-x0)*(y1-y0)) {
		return nil
	}

	band := make([]bool, n*n)
	for row, r := range rows {
		for col := max(0, r.First); col < min(n, r.First+PlateBand); col++ {
			band[row*n+col] = true
		}
		for col := max(0, r.Last-PlateBand+1); col <= min(n-1, r.Last); col++ {
			band[row*n+col] = true
		}
	}
	for col := x0; col < x1; col++ {
		top, bottom := -1, -1
		for row := 0; row < n; row++ {
			if cells[row*n+col] {
				top = row
				break
			}
		}
		if top < 0 {
			continue
		}
		for row := n - 1; row >= top; row-- {
			if cells[row*n+col] {
				bottom = row
				break
			}
		}
		for row := max(0, top); row < min(n, top+PlateBand); row++ {
			band[row*n+col] = true
		}
		for row := max(0, bottom-PlateBand+1); row <= min(n-1, bottom); row++ {
			band[row*n+col] = true
		}
	}

	marked := make([]bool, n*n)
	markCount := 0
	for row := y0 - (y0 % 2); row < y1; row += 2 {
		r, ok := rows[row]
		if !ok {
			continue
		}
		for col := r.First + (r.First % 2); col <= r.Last; col += 2 {
			idx := row*n + col
			if cells[idx] && !band[idx] && !near(idx) {
				for dr := 0; dr < 2 && row+dr < n; dr++ {
					for dc := 0; dc < 2 && col+dc < n; dc++ {
						bIdx := (row+dr)*n + col + dc
						if !marked[bIdx] {
							marked[bIdx] = true
							markCount++
						}
					}
				}
			}
		}
	}
	if float64(markCount) < PlateMark*float64(area) {
		return nil
	}
	cover := float64(area) / float64((x1-x0)*(y1-y0))
	return &Plate{
		Box:    rawBox,
		Cover:  cover,
		Runs:   rows,
		Marks:  runsOf(marked, n),
		Color:  color.ToHex(rgb),
		N:      n,
		places: -1,
		cells:  cells,
	}
}
