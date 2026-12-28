package tray

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
)

const iconSize = 32

var (
	brand = color.NRGBA{0x25, 0x63, 0xeb, 0xff}
	white = color.NRGBA{0xff, 0xff, 0xff, 0xff}
	green = color.NRGBA{0x22, 0xc5, 0x5e, 0xff}
	amber = color.NRGBA{0xf5, 0x9e, 0x0b, 0xff}
)

// draw is a placeholder icon: three lines on a tile, like website/icon.svg,
// with a badge for the states that aren't idle.
func draw(state State) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, iconSize, iconSize))
	fill := func(r image.Rectangle, c color.NRGBA) {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				img.SetNRGBA(x, y, c)
			}
		}
	}
	fill(image.Rect(2, 1, 30, 31), brand)
	fill(image.Rect(1, 2, 31, 30), brand)
	fill(image.Rect(8, 8, 24, 11), white)
	fill(image.Rect(8, 14, 24, 17), white)
	fill(image.Rect(8, 20, 16, 23), white)

	// The badges differ in shape as well as colour.
	switch state {
	case Syncing:
		for y := range 14 {
			for x := range 14 {
				if dx, dy := 2*x-13, 2*y-13; dx*dx+dy*dy <= 13*13 {
					img.SetNRGBA(18+x, 18+y, green)
				}
			}
		}
	case Attention:
		for y := range 16 {
			fill(image.Rect(23-y/2, 16+y, 25+y/2, 17+y), amber)
		}
	}
	return img
}

// ico encodes img as a one-image .ico holding a 32-bit bitmap, which every
// Windows icon API reads.
func ico(img *image.NRGBA) []byte {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	mask := make([]byte, (w+31)/32*4*h) // unused: the alpha channel decides
	pixels := make([]byte, 0, w*h*4)
	for y := h - 1; y >= 0; y-- { // bitmaps are bottom-up
		for x := range w {
			c := img.NRGBAAt(x, y)
			pixels = append(pixels, c.B, c.G, c.R, c.A)
		}
	}
	const headerSize, dirSize = 40, 6 + 16
	var out bytes.Buffer
	put := func(values ...any) {
		for _, v := range values {
			_ = binary.Write(&out, binary.LittleEndian, v) // a Buffer never fails
		}
	}
	put(uint16(0), uint16(1), uint16(1))
	put(uint8(w), uint8(h), uint8(0), uint8(0), uint16(1), uint16(32), uint32(headerSize+len(pixels)+len(mask)), uint32(dirSize))
	// The height counts the pixels and the mask.
	put(uint32(headerSize), int32(w), int32(2*h), uint16(1), uint16(32), uint32(0), uint32(len(pixels)), int32(0), int32(0), uint32(0), uint32(0))
	out.Write(pixels)
	out.Write(mask)
	return out.Bytes()
}
