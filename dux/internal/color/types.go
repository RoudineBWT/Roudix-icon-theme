package color

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const (
	Canvas          = 64.0
	ScaleMax        = 512
	ScaleMin        = 16
	ScaleSize       = 64
	IDPrefix        = "c-"
	ScopeID         = "dx-content"
	ClipID          = "dx-clip"
	MonoID          = "dx-mono"
	OurApps         = "dev.duxlabs."
	FillID          = "dx-fill"
	ShapeID         = "dx-shape"
	GlyphID         = "dx-glyph"
	CutID           = "dx-cut"
	HighlightID     = "dx-shine"
	ShadowID        = "dx-drop"
	BleedID         = "dx-bleed"
	GlassSheenID    = "dx-sheen"
	GlassSpecularID = "dx-specular"
)

// BuildError aborts the build without publishing output.
type BuildError struct {
	Msg string
}

func (e *BuildError) Error() string { return e.Msg }

// NewBuildError formats a BuildError.
func NewBuildError(format string, args ...any) error {
	return &BuildError{Msg: fmt.Sprintf(format, args...)}
}

// SkipError skips a single icon under Reason without failing the build.
type SkipError struct {
	Reason string
}

func (e *SkipError) Error() string { return e.Reason }

// NewSkip returns a SkipError for reason.
func NewSkip(reason string) error {
	return &SkipError{Reason: reason}
}

// SkipReason extracts the reason if err or any wrapped error is a *SkipError.
func SkipReason(err error) (string, bool) {
	var se *SkipError
	if errors.As(err, &se) {
		return se.Reason, true
	}
	return "", false
}

// Fmt formats a float to up to places (default 4) decimal digits without trailing zeros or "-0".
func Fmt(value float64, places ...int) string {
	p := 4
	if len(places) > 0 {
		p = places[0]
	}
	text := strconv.FormatFloat(value, 'f', p, 64)
	if strings.ContainsRune(text, '.') {
		text = strings.TrimRight(text, "0")
		text = strings.TrimRight(text, ".")
	}
	if text == "" || text == "-0" {
		return "0"
	}
	return text
}

// EscText escapes XML character data.
func EscText(text string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	return r.Replace(text)
}

// EscAttr escapes an XML attribute value delimited by double quotes.
func EscAttr(text string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(text)
}

// ParseViewBox parses an SVG viewBox string "minX minY width height".
func ParseViewBox(value string) ([4]float64, bool) {
	fields := strings.Fields(strings.ReplaceAll(value, ",", " "))
	if len(fields) != 4 {
		return [4]float64{}, false
	}
	var vb [4]float64
	for i, f := range fields {
		v, err := strconv.ParseFloat(f, 64)
		if err != nil {
			return [4]float64{}, false
		}
		vb[i] = v
	}
	if vb[2] < 0 || vb[3] < 0 {
		return [4]float64{}, false
	}
	return vb, true
}

// Slot defines the square region inside the 64x64 canvas where icon content is placed.
type Slot struct {
	X    float64
	Y    float64
	Size float64
}

// NewSlot constructs a Slot from padding fraction and canvas-unit offset.
func NewSlot(padding float64, offset [2]float64) (Slot, error) {
	inset := Canvas * padding
	size := Canvas - 2*inset
	if size <= 0 {
		return Slot{}, NewBuildError("padding %v leaves no room for content", padding)
	}
	return Slot{
		X:    inset + offset[0],
		Y:    inset + offset[1],
		Size: size,
	}, nil
}

// FitBox computes the largest centered rectangle inside the slot with the given aspect ratio.
func (s Slot) FitBox(width, height float64) (x, y, w, h float64) {
	m := width
	if height > m {
		m = height
	}
	k := s.Size / m
	w, h = width*k, height*k
	x = s.X + (s.Size-w)/2
	y = s.Y + (s.Size-h)/2
	return x, y, w, h
}
