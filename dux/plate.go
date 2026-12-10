package duxicons

import (
	"image"

	"github.com/duxlabs-dev/dux-icons/internal/ink"
)

// SpreadBuckets splits the eighth of a turn from an axis to a diagonal measured by Spread.
const SpreadBuckets = ink.SpreadBuckets

// PlateMeasure reports whether an icon sits on a backing plate, its color, and band/cover metrics.
type PlateMeasure struct {
	Plate         [3]uint8
	Plated, Rim   bool
	Square, Round float64
	Band, Cover   float64
	Outer         float64
}

// MeasurePlate detects whether img has a solid or shaded backing plate and returns its metrics.
func MeasurePlate(img image.Image) PlateMeasure {
	m := ink.MeasureImage(img)
	return PlateMeasure{
		Plate:  m.Plate,
		Plated: m.Plated,
		Rim:    m.Rim,
		Square: m.Square,
		Round:  m.Round,
		Band:   m.Band,
		Cover:  m.Cover,
		Outer:  m.Outer,
	}
}

// Spread returns Reach in each of SpreadBuckets slices between an axis and a diagonal.
func Spread(img image.Image) []float64 {
	return ink.Spread(img)
}

// Reach returns how far the icon's at least half-opaque pixels reach from center in half-side units.
func Reach(img image.Image) float64 {
	return ink.Reach(img)
}
