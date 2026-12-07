// Package icons draws the two icons of the Windows "Next boot" desktop shortcut:
//
//	default.ico  grey tile with three lines (an ordered list)   next boot follows BootOrder
//	armed.ico    green disc with a forward arrow                 next boot is the shortcut's entry, once
//
// They are deliberately neutral: the shortcut can point at any boot entry, so they show the
// state, not an operating system. They are drawn rather than embedded: shapes are sampled 4x4
// per pixel for anti-aliasing, encoded as PNG, and packed into one ICO per icon (PNG entries,
// Windows Vista and later).
package icons

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
)

// The file names of the two icons
const (
	Default = "default.ico"
	Armed   = "armed.ico"
)

var sizes = []int{16, 24, 32, 48, 256}

const subsamples = 4

var (
	grey  = color.RGBA{107, 114, 128, 255}
	green = color.RGBA{22, 163, 74, 255}
	white = color.RGBA{255, 255, 255, 255}
)

// A shape returns the colour at (x, y) in the unit square, or false for transparent
type shape func(x, y float64) (color.RGBA, bool)

// A rounded tile with three lines: the next boot follows the boot order
func defaultShape(x, y float64) (color.RGBA, bool) {
	m, r := 0.06, 0.16 // outer margin, corner radius
	if x < m || x > 1-m || y < m || y > 1-m {
		return color.RGBA{}, false
	}
	cx := math.Min(math.Max(x, m+r), 1-m-r)
	cy := math.Min(math.Max(y, m+r), 1-m-r)
	if (x-cx)*(x-cx)+(y-cy)*(y-cy) > r*r {
		return color.RGBA{}, false
	}
	for _, line := range []float64{0.31, 0.5, 0.69} {
		if x >= 0.26 && x <= 0.74 && math.Abs(y-line) <= 0.045 {
			return white, true
		}
	}
	return grey, true
}

// A disc with a forward arrow: the next boot goes to the shortcut's entry, once
func armedShape(x, y float64) (color.RGBA, bool) {
	if math.Hypot(x-0.5, y-0.5) > 0.46 {
		return color.RGBA{}, false
	}
	shaft := x >= 0.25 && x <= 0.55 && math.Abs(y-0.5) <= 0.07
	head := x >= 0.5 && x <= 0.77 && math.Abs(y-0.5) <= (0.77-x)*0.85
	if shaft || head {
		return white, true
	}
	return green, true
}

func render(s shape, size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for j := 0; j < size; j++ {
		for i := 0; i < size; i++ {
			var r, g, b, n int
			for sj := 0; sj < subsamples; sj++ {
				for si := 0; si < subsamples; si++ {
					x := (float64(i) + (float64(si)+0.5)/subsamples) / float64(size)
					y := (float64(j) + (float64(sj)+0.5)/subsamples) / float64(size)
					if c, ok := s(x, y); ok {
						r, g, b, n = r+int(c.R), g+int(c.G), b+int(c.B), n+1
					}
				}
			}
			if n > 0 {
				img.SetNRGBA(i, j, color.NRGBA{uint8(r / n), uint8(g / n), uint8(b / n), uint8(255 * n / (subsamples * subsamples))})
			}
		}
	}
	return img
}

func ico(s shape) ([]byte, error) {
	images := [][]byte{}
	for _, size := range sizes {
		var buffer bytes.Buffer
		if err := png.Encode(&buffer, render(s, size)); err != nil {
			return nil, err
		}
		images = append(images, buffer.Bytes())
	}

	var out bytes.Buffer
	binary.Write(&out, binary.LittleEndian, [3]uint16{0, 1, uint16(len(images))})
	offset := 6 + 16*len(images)
	for index, size := range sizes {
		dimension := uint8(size % 256) // 0 means 256
		binary.Write(&out, binary.LittleEndian, struct {
			Width, Height, Colors, Reserved uint8
			Planes, BitCount                uint16
			Size, Offset                    uint32
		}{dimension, dimension, 0, 0, 1, 32, uint32(len(images[index])), uint32(offset)})
		offset += len(images[index])
	}
	for _, data := range images {
		out.Write(data)
	}
	return out.Bytes(), nil
}

// Returns the two icon files, keyed by file name
func Files() (map[string][]byte, error) {
	files := map[string][]byte{}
	for name, s := range map[string]shape{Default: defaultShape, Armed: armedShape} {
		data, err := ico(s)
		if err != nil {
			return nil, err
		}
		files[name] = data
	}
	return files, nil
}
