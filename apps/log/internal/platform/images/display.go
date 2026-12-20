package images

import (
	"bytes"
	"encoding/binary"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"

	"golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
	_ "golang.org/x/image/webp"
)

const (
	displayLongestSide = 800
	displayQuality     = 85
)

func DisplaySize(body []byte) ([]byte, error) {
	src, _, err := image.Decode(bytes.NewReader(body))
	if err != nil {
		return nil, ErrNotAnImage
	}
	turn := orientationOf(body)
	width, height := src.Bounds().Dx(), src.Bounds().Dy()
	if turn.swapsSides() {
		width, height = height, width
	}
	scale := min(1, float64(displayLongestSide)/float64(max(width, height)))
	dst := image.NewRGBA(image.Rect(0, 0, scaled(width, scale), scaled(height, scale)))
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.CatmullRom.Transform(dst, turn.placing(src.Bounds(), scale), src, src.Bounds(), draw.Over, nil)
	var out bytes.Buffer
	if err := jpeg.Encode(&out, dst, &jpeg.Options{Quality: displayQuality}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func scaled(side int, scale float64) int {
	return max(1, int(float64(side)*scale+0.5))
}

type orientation uint16

const (
	upright orientation = iota + 1
	mirrored
	upsideDown
	upsideDownMirrored
	sidewaysMirroredCounterClockwise
	turnedClockwise
	sidewaysMirroredClockwise
	turnedCounterClockwise
)

func (o orientation) swapsSides() bool {
	return o >= sidewaysMirroredCounterClockwise && o <= turnedCounterClockwise
}

func (o orientation) placing(bounds image.Rectangle, k float64) f64.Aff3 {
	w, h := float64(bounds.Dx()), float64(bounds.Dy())
	x0, y0 := float64(bounds.Min.X), float64(bounds.Min.Y)
	var m f64.Aff3
	switch o {
	case mirrored:
		m = f64.Aff3{-k, 0, k * w, 0, k, 0}
	case upsideDown:
		m = f64.Aff3{-k, 0, k * w, 0, -k, k * h}
	case upsideDownMirrored:
		m = f64.Aff3{k, 0, 0, 0, -k, k * h}
	case sidewaysMirroredCounterClockwise:
		m = f64.Aff3{0, k, 0, k, 0, 0}
	case turnedClockwise:
		m = f64.Aff3{0, -k, k * h, k, 0, 0}
	case sidewaysMirroredClockwise:
		m = f64.Aff3{0, -k, k * h, -k, 0, k * w}
	case turnedCounterClockwise:
		m = f64.Aff3{0, k, 0, -k, 0, k * w}
	default:
		m = f64.Aff3{k, 0, 0, 0, k, 0}
	}
	m[2] -= m[0]*x0 + m[1]*y0
	m[5] -= m[3]*x0 + m[4]*y0
	return m
}

const (
	jpegStart       = 0xD8
	jpegScanStart   = 0xDA
	exifSegment     = 0xE1
	orientationTag  = 0x0112
	gpsInfoTag      = 0x8825
	ifdEntryLength  = 12
	tiffHeaderBytes = 8
)

var exifHeader = []byte("Exif\x00\x00")

func exifTIFF(body []byte) []byte {
	if len(body) < 4 || body[0] != 0xFF || body[1] != jpegStart {
		return nil
	}
	for at := 2; at+4 <= len(body) && body[at] == 0xFF; {
		marker := body[at+1]
		length := int(binary.BigEndian.Uint16(body[at+2:]))
		if marker == jpegScanStart || at+2+length > len(body) {
			return nil
		}
		segment := body[at+4 : at+2+length]
		if marker == exifSegment && bytes.HasPrefix(segment, exifHeader) {
			return segment[len(exifHeader):]
		}
		at += 2 + length
	}
	return nil
}

func orientationOf(body []byte) orientation {
	tiff := exifTIFF(body)
	if tiff == nil {
		return upright
	}
	return orientationInTIFF(tiff)
}

func HasGPS(body []byte) bool {
	tiff := exifTIFF(body)
	if len(tiff) < tiffHeaderBytes {
		return false
	}
	var order binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return false
	}
	ifd := int(order.Uint32(tiff[4:]))
	if ifd+2 > len(tiff) {
		return false
	}
	for i := range int(order.Uint16(tiff[ifd:])) {
		entry := ifd + 2 + i*ifdEntryLength
		if entry+ifdEntryLength > len(tiff) {
			return false
		}
		if order.Uint16(tiff[entry:]) == gpsInfoTag {
			return true
		}
	}
	return false
}

func orientationInTIFF(tiff []byte) orientation {
	if len(tiff) < tiffHeaderBytes {
		return upright
	}
	var order binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return upright
	}
	ifd := int(order.Uint32(tiff[4:]))
	if ifd+2 > len(tiff) {
		return upright
	}
	entries := int(order.Uint16(tiff[ifd:]))
	for i := range entries {
		entry := ifd + 2 + i*ifdEntryLength
		if entry+ifdEntryLength > len(tiff) {
			return upright
		}
		if order.Uint16(tiff[entry:]) == orientationTag {
			found := orientation(order.Uint16(tiff[entry+8:]))
			if found < upright || found > turnedCounterClockwise {
				return upright
			}
			return found
		}
	}
	return upright
}
