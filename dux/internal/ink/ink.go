package ink

import (
	"encoding/base64"
	"fmt"
	"math"
	"strings"
	"sync"

	"github.com/duxlabs-dev/dux-icons/internal/color"
	"github.com/duxlabs-dev/dux-icons/internal/raster"
)

// Ink measures vendor art on the 64x64 canvas: its drawn bounding box, fill cover,
// center of ink, row runs, optional backing plate, and cached optical placements.
type Ink struct {
	Box      [4]float64
	Cover    float64
	Center   Point
	Runs     map[int]Run
	Unit     float64
	Plate    *Plate
	Reliable bool

	places   int
	edgeOnce sync.Once
	edge     []Point

	fitsMu sync.RWMutex
	fits   map[fitKey]fitEntry
}

// NewInk measures grid and returns its Ink summary, or Skip("no-ink") when empty.
func NewInk(grid *raster.InkGrid) (*Ink, error) {
	if grid == nil || grid.N <= 0 || len(grid.Alpha) != grid.N*grid.N {
		return nil, color.NewSkip("no-ink")
	}
	n := grid.N
	unit := color.Canvas / float64(n)
	flags := make([]bool, n*n)
	for i, a := range grid.Alpha {
		flags[i] = a >= InkAlpha
	}
	runs := runsOf(flags, n)
	if len(runs) == 0 {
		return nil, color.NewSkip("no-ink")
	}
	box := boxOf(runs, unit)
	var weight, wx, wy float64
	for index, a := range grid.Alpha {
		if a >= InkFaint {
			weight += a
			wx += a * (float64(index%n) + 0.5)
			wy += a * (float64(index/n) + 0.5)
		}
	}
	area := (box[2] - box[0]) * (box[3] - box[1]) / unit / unit
	cover := math.Min(1.0, weight/area)
	center := Point{wx / weight * unit, wy / weight * unit}
	return &Ink{
		Box:      box,
		Cover:    cover,
		Center:   center,
		Runs:     runs,
		Unit:     unit,
		Plate:    FindPlate(grid),
		Reliable: grid.Reliable,
		places:   -1,
		fits:     make(map[fitKey]fitEntry),
	}, nil
}

// Edge returns the outer corner points of the ink's drawn runs in canvas units.
func (ink *Ink) Edge() []Point {
	ink.edgeOnce.Do(func() {
		ink.edge = runEdge(ink.Runs, ink.Unit, ink.places)
	})
	return ink.edge
}

func roundTo(v float64, places int) float64 {
	scale := math.Pow10(places)
	r := math.Round(v*scale) / scale
	if r == 0 {
		return 0
	}
	return r
}

func round3(v float64) float64 {
	r := math.Round(v*1000.0) / 1000.0
	if r == 0 {
		return 0
	}
	return r
}

func round4(v float64) float64 {
	r := math.Round(v*10000.0) / 10000.0
	if r == 0 {
		return 0
	}
	return r
}

func roundBox3(b [4]float64) [4]float64 {
	return [4]float64{round3(b[0]), round3(b[1]), round3(b[2]), round3(b[3])}
}

// Dump serializes the ink measurements into JSON-ready InkData.
func (ink *Ink) Dump() InkData {
	data := InkData{
		Box:    roundBox3(ink.Box),
		Cover:  round4(ink.Cover),
		Center: Point{round3(ink.Center[0]), round3(ink.Center[1])},
		Runs:   packRuns(ink.Runs, InkGridSize),
	}
	if !ink.Reliable {
		f := false
		data.Reliable = &f
	}
	if ink.Plate != nil {
		p := ink.Plate
		var bits []byte
		if len(p.cellsBits) > 0 {
			bits = p.cellsBits
		} else {
			bits = packCells(p.Cells())
		}
		data.Plate = &PlateData{
			Box:   roundBox3(p.Box),
			Cover: round4(p.Cover),
			Color: p.Color,
			Runs:  packRuns(p.Runs, InkGridSize),
			Marks: packRuns(p.Marks, InkGridSize),
			Cells: base64.StdEncoding.EncodeToString(bits),
		}
	}
	return data
}

func finiteFloats(vals ...float64) bool {
	for _, v := range vals {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

// LoadInk reconstructs an Ink from serialized InkData, validating runs and plate cells.
func LoadInk(data InkData) (*Ink, error) {
	if !finiteFloats(data.Box[0], data.Box[1], data.Box[2], data.Box[3], data.Cover, data.Center[0], data.Center[1]) {
		return nil, fmt.Errorf("ink: non-finite measurement")
	}
	if data.Box[2] <= data.Box[0] || data.Box[3] <= data.Box[1] || data.Cover < 0 {
		return nil, fmt.Errorf("ink: invalid box or cover")
	}
	runs, err := unpackRuns(data.Runs, InkGridSize)
	if err != nil {
		return nil, err
	}
	if len(runs) == 0 {
		return nil, fmt.Errorf("ink: empty runs")
	}
	reliable := true
	if data.Reliable != nil {
		reliable = *data.Reliable
	}
	ink := &Ink{
		Box:      data.Box,
		Cover:    data.Cover,
		Center:   data.Center,
		Runs:     runs,
		Unit:     color.Canvas / float64(InkGridSize),
		Reliable: reliable,
		places:   3,
		fits:     make(map[fitKey]fitEntry),
	}
	if data.Plate != nil {
		pd := data.Plate
		if !finiteFloats(pd.Box[0], pd.Box[1], pd.Box[2], pd.Box[3], pd.Cover) {
			return nil, fmt.Errorf("plate: non-finite measurement")
		}
		if pd.Box[2] <= pd.Box[0] || pd.Box[3] <= pd.Box[1] || pd.Cover < 0 || pd.Color == "" {
			return nil, fmt.Errorf("plate: invalid box, cover, or color")
		}
		if strings.ContainsAny(pd.Cells, "\r\n") {
			return nil, fmt.Errorf("plate cells: invalid base64")
		}
		cellBytes, err := base64.StdEncoding.DecodeString(pd.Cells)
		if err != nil {
			return nil, fmt.Errorf("plate cells: %w", err)
		}
		count := InkGridSize * InkGridSize
		if len(cellBytes) != count/8+1 || (cellBytes[0]>>uint(count%8)) != 0 {
			return nil, fmt.Errorf("plate cells: invalid length or overflow bits")
		}
		pRuns, err := unpackRuns(pd.Runs, InkGridSize)
		if err != nil {
			return nil, err
		}
		pMarks, err := unpackRuns(pd.Marks, InkGridSize)
		if err != nil {
			return nil, err
		}
		ink.Plate = &Plate{
			Box:       pd.Box,
			Cover:     pd.Cover,
			Runs:      pRuns,
			Marks:     pMarks,
			Color:     pd.Color,
			N:         InkGridSize,
			places:    3,
			cellsBits: cellBytes,
		}
	}
	return ink, nil
}

// SameOutline reports whether two Ink measurements share matching row outlines and plate boxes within SmallAlikeSlack.
func SameOutline(a, b *Ink) bool {
	if a == nil || b == nil {
		return false
	}
	if (a.Plate == nil) != (b.Plate == nil) || a.Unit != b.Unit {
		return false
	}
	slack := SmallAlikeSlack
	if a.Plate != nil {
		for i := 0; i < 4; i++ {
			if math.Abs(a.Plate.Box[i]-b.Plate.Box[i]) > float64(slack)*a.Unit {
				return false
			}
		}
	}
	covered := func(one, other map[int]Run) bool {
		for row, r := range one {
			found := false
			var minFirst, maxLast int
			for cand := row - slack; cand <= row+slack; cand++ {
				if o, ok := other[cand]; ok {
					if !found {
						minFirst, maxLast = o.First, o.Last
						found = true
					} else {
						if o.First < minFirst {
							minFirst = o.First
						}
						if o.Last > maxLast {
							maxLast = o.Last
						}
					}
				}
			}
			if !found || r.First < minFirst-slack || r.Last > maxLast+slack {
				return false
			}
		}
		return true
	}
	return covered(a.Runs, b.Runs) && covered(b.Runs, a.Runs)
}
