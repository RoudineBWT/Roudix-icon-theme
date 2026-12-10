package raster

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/jpeg"

	"github.com/duxlabs-dev/dux-icons/internal/color"
)

// JPEGSize extracts the image width and height from JPEG SOF markers.
func JPEGSize(data []byte) (int, int, error) {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return 0, 0, color.NewSkip("bad-jpeg")
	}
	i := 2
	for i+9 <= len(data) {
		if data[i] != 0xFF {
			i++
			continue
		}
		marker := data[i+1]
		if marker == 0xFF {
			i++
			continue
		}
		if marker == 0xD9 { // EOI
			break
		}
		if marker == 0x00 || marker == 0x01 || marker == 0xD8 || (marker >= 0xD0 && marker <= 0xD7) {
			i += 2
			continue
		}
		segLen := int(binary.BigEndian.Uint16(data[i+2 : i+4]))
		if segLen < 2 {
			return 0, 0, color.NewSkip("bad-jpeg")
		}
		if marker >= 0xC0 && marker <= 0xCF && marker != 0xC4 && marker != 0xC8 && marker != 0xCC {
			if segLen < 7 {
				return 0, 0, color.NewSkip("bad-jpeg")
			}
			h := int(binary.BigEndian.Uint16(data[i+5 : i+7]))
			w := int(binary.BigEndian.Uint16(data[i+7 : i+9]))
			return w, h, nil
		}
		i += 2 + segLen
	}
	return 0, 0, color.NewSkip("bad-jpeg")
}

// DecodeJPEG checks SOF dimensions against MaxRasterSide and MaxDecodePixels before calling image/jpeg.Decode.
func DecodeJPEG(data []byte) (*image.NRGBA, error) {
	w, h, err := JPEGSize(data)
	if err != nil {
		return nil, err
	}
	if w <= 0 || w > MaxRasterSide || h <= 0 || h > MaxRasterSide || int64(w)*int64(h) > MaxDecodePixels {
		return nil, color.NewSkip("bad-image-size")
	}
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, color.NewSkip("bad-jpeg")
	}
	b := img.Bounds()
	if b.Dx() <= 0 || b.Dx() > MaxRasterSide || b.Dy() <= 0 || b.Dy() > MaxRasterSide || int64(b.Dx())*int64(b.Dy()) > MaxDecodePixels {
		return nil, color.NewSkip("bad-image-size")
	}
	return toNRGBA(img), nil
}
