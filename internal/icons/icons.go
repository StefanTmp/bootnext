// Package icons draws the two icons of the Windows "Next boot" desktop shortcut:
//
//	default.ico  blue tile with four panes    next boot follows BootOrder
//	armed.ico    orange disc, ring and dots   next boot is the shortcut's target, once
//
// They are drawn rather than embedded: shapes are sampled 4x4 per pixel for anti-aliasing,
// encoded as PNG, and packed into one ICO per icon (PNG entries, Windows Vista and later).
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
	blue   = color.RGBA{0, 120, 212, 255}
	orange = color.RGBA{233, 84, 32, 255}
	white  = color.RGBA{255, 255, 255, 255}
)

// A shape returns the colour at (x, y) in the unit square, or false for transparent
type shape func(x, y float64) (color.RGBA, bool)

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
	lo, hi, gap := 0.25, 0.75, 0.035 // pane grid, centred
	if x >= lo && x <= hi && y >= lo && y <= hi && math.Abs(x-0.5) > gap && math.Abs(y-0.5) > gap {
		return white, true
	}
	return blue, true
}

func armedShape(x, y float64) (color.RGBA, bool) {
	d := math.Hypot(x-0.5, y-0.5)
	if d > 0.46 {
		return color.RGBA{}, false
	}
	for _, degrees := range []float64{90, 210, 330} {
		a := degrees * math.Pi / 180
		dd := math.Hypot(x-(0.5+0.27*math.Cos(a)), y-(0.5-0.27*math.Sin(a)))
		if dd <= 0.085 {
			return white, true
		}
		if dd <= 0.125 {
			return orange, true // halo that cuts the ring around each dot
		}
	}
	if d >= 0.17 && d <= 0.235 {
		return white, true
	}
	return orange, true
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
