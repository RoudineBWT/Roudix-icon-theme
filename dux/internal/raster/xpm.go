package raster

import (
	"image"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/duxlabs-dev/dux-icons/internal/color"
)

var xpmNamed = map[string][3]uint8{
	"black":   {0, 0, 0},
	"white":   {255, 255, 255},
	"red":     {255, 0, 0},
	"green":   {0, 255, 0},
	"blue":    {0, 0, 255},
	"yellow":  {255, 255, 0},
	"cyan":    {0, 255, 255},
	"magenta": {255, 0, 255},
	"gray":    {190, 190, 190},
	"grey":    {190, 190, 190},
}

var (
	xpmGrayRe = regexp.MustCompile(`^gr[ae]y(\d{1,3})$`)
	xpmHexRe  = regexp.MustCompile(`^[0-9a-fA-F]+$`)
)

func xpmStrings(data []byte) [][]rune {
	var stringsOut [][]rune
	n := len(data)
	i := 0
	for i < n {
		if i+1 < n && data[i] == '/' && data[i+1] == '*' {
			end := -1
			for j := i + 2; j+1 < n; j++ {
				if data[j] == '*' && data[j+1] == '/' {
					end = j
					break
				}
			}
			if end < 0 {
				i = n
			} else {
				i = end + 2
			}
		} else if data[i] == '"' {
			end := i + 1
			var buf []rune
			for end < n && data[end] != '"' {
				if data[end] == '\\' && end+1 < n {
					end++
				}
				buf = append(buf, rune(data[end]))
				end++
			}
			stringsOut = append(stringsOut, buf)
			i = end + 1
		} else {
			i++
		}
	}
	return stringsOut
}

func xpmColor(spec string) ([4]uint8, error) {
	name := strings.TrimSpace(spec)
	if strings.EqualFold(name, "none") {
		return [4]uint8{0, 0, 0, 0}, nil
	}
	if strings.HasPrefix(name, "#") {
		digits := name[1:]
		if (len(digits) == 3 || len(digits) == 6 || len(digits) == 12) && xpmHexRe.MatchString(digits) {
			step := len(digits) / 3
			var rgba [4]uint8
			for i := range 3 {
				c := digits[i*step : (i+1)*step]
				pair := (c + c)[:2]
				v, err := strconv.ParseUint(pair, 16, 8)
				if err != nil {
					return [4]uint8{}, color.NewSkip("xpm-color")
				}
				rgba[i] = uint8(v)
			}
			rgba[3] = 255
			return rgba, nil
		}
		return [4]uint8{}, color.NewSkip("xpm-color")
	}
	lowered := strings.ReplaceAll(strings.ToLower(name), " ", "")
	if m := xpmGrayRe.FindStringSubmatch(lowered); m != nil {
		pct, err := strconv.Atoi(m[1])
		if err == nil && pct <= 100 {
			level := uint8(math.RoundToEven(float64(pct) * 255.0 / 100.0))
			return [4]uint8{level, level, level, 255}, nil
		}
	}
	if rgb, ok := xpmNamed[lowered]; ok {
		return [4]uint8{rgb[0], rgb[1], rgb[2], 255}, nil
	}
	return [4]uint8{}, color.NewSkip("xpm-color")
}

// XPMSize parses the width and height from an XPM3 header string.
func XPMSize(data []byte) (int, int, error) {
	strs := xpmStrings(data)
	if len(strs) == 0 {
		return 0, 0, color.NewSkip("bad-xpm")
	}
	fields := strings.Fields(string(strs[0]))
	if len(fields) < 2 {
		return 0, 0, color.NewSkip("bad-xpm")
	}
	w, err1 := strconv.Atoi(fields[0])
	h, err2 := strconv.Atoi(fields[1])
	if err1 != nil || err2 != nil {
		return 0, 0, color.NewSkip("bad-xpm")
	}
	return w, h, nil
}

// XPMRGBA decodes an XPM3 pixmap into straight 8-bit RGBA bytes.
func XPMRGBA(data []byte) (int, int, []byte, error) {
	strs := xpmStrings(data)
	if len(strs) == 0 {
		return 0, 0, nil, color.NewSkip("bad-xpm")
	}
	fields := strings.Fields(string(strs[0]))
	if len(fields) < 4 {
		return 0, 0, nil, color.NewSkip("bad-xpm")
	}
	width, err1 := strconv.Atoi(fields[0])
	height, err2 := strconv.Atoi(fields[1])
	colors, err3 := strconv.Atoi(fields[2])
	cpp, err4 := strconv.Atoi(fields[3])
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
		return 0, 0, nil, color.NewSkip("bad-xpm")
	}
	if width <= 0 || width > MaxRasterSide || height <= 0 || height > MaxRasterSide || cpp <= 0 || cpp > 4 || colors <= 0 {
		return 0, 0, nil, color.NewSkip("bad-xpm")
	}
	if int64(len(strs)) < 1+int64(colors)+int64(height) {
		return 0, 0, nil, color.NewSkip("bad-xpm")
	}

	table := make(map[string][4]uint8, colors)
	for _, line := range strs[1 : 1+colors] {
		var key, rest string
		if len(line) >= cpp {
			key = string(line[:cpp])
			rest = string(line[cpp:])
		} else {
			key = string(line)
		}
		values := make(map[string]string)
		current := ""
		for _, word := range strings.Fields(rest) {
			if (word == "c" || word == "m" || word == "g" || word == "g4" || word == "s") && (current == "" || values[current] != "") {
				current = word
			} else if current != "" {
				if prev := values[current]; prev != "" {
					values[current] = prev + " " + word
				} else {
					values[current] = word
				}
			}
		}
		spec := values["c"]
		if spec == "" {
			spec = values["g"]
		}
		if spec == "" {
			spec = values["m"]
		}
		if spec == "" {
			return 0, 0, nil, color.NewSkip("bad-xpm")
		}
		rgba, err := xpmColor(spec)
		if err != nil {
			return 0, 0, nil, err
		}
		table[key] = rgba
	}

	rgbaOut := make([]byte, 0, width*height*4)
	for _, line := range strs[1+colors : 1+colors+height] {
		if len(line) < width*cpp {
			return 0, 0, nil, color.NewSkip("bad-xpm")
		}
		for x := 0; x < width*cpp; x += cpp {
			px, ok := table[string(line[x:x+cpp])]
			if !ok {
				return 0, 0, nil, color.NewSkip("bad-xpm")
			}
			rgbaOut = append(rgbaOut, px[0], px[1], px[2], px[3])
		}
	}
	return width, height, rgbaOut, nil
}

// XPMToPNG decodes an XPM3 pixmap and re-encodes it as an 8-bit RGBA PNG.
func XPMToPNG(data []byte) ([]byte, int, int, error) {
	w, h, rgba, err := XPMRGBA(data)
	if err != nil {
		return nil, 0, 0, err
	}
	pngBytes, err := EncodePNG(w, h, rgba)
	if err != nil {
		return nil, 0, 0, err
	}
	return pngBytes, w, h, nil
}

// DecodeXPM decodes an XPM3 pixmap into an *image.NRGBA, enforcing MaxDecodePixels.
func DecodeXPM(data []byte) (*image.NRGBA, error) {
	w, h, rgba, err := XPMRGBA(data)
	if err != nil {
		return nil, err
	}
	if int64(w)*int64(h) > MaxDecodePixels {
		return nil, color.NewSkip("bad-image-size")
	}
	return &image.NRGBA{
		Pix:    rgba,
		Stride: w * 4,
		Rect:   image.Rect(0, 0, w, h),
	}, nil
}
