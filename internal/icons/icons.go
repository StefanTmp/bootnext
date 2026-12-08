// Package icons draws the icons of the Windows "bootnext next boot" desktop shortcut. The shape shows the
// state, and the mark and colour show which kind of system that boot starts:
//
//	default-<kind>.ico  rounded tile   the next boot follows BootOrder
//	armed-<kind>.ico    disc           the next boot goes to the shortcut's entry, once
//
//	W on blue          the entry starts Windows Boot Manager
//	L on orange        the entry starts a Linux loader (shim, GRUB, systemd-boot, a unified kernel image)
//	lines/arrow        anything else: an ordered list on a grey tile, a forward arrow on a green disc
//
// All six combinations are written under their own names, so the shortcut changes icon by pointing
// at another file: Explorer caches icons by path, and would keep showing a file rewritten in place.
// Everything is drawn in code, so no font or image files are needed: shapes are sampled 4x4 per
// pixel for anti-aliasing, encoded as PNG, and packed into one ICO per icon (PNG entries, Windows
// Vista and later).
package icons

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"path"
	"strings"
)

// The kind of system a boot entry starts, as far as its loader path tells
type Kind int

const (
	Other Kind = iota
	Windows
	Linux
)

var kindNames = map[Kind]string{Other: "other", Windows: "windows", Linux: "linux"}

// Returns the kind's name as used in file names: other, windows or linux
func (k Kind) String() string {
	if name, ok := kindNames[k]; ok {
		return name
	}
	return kindNames[Other]
}

// Parses a kind's name; anything unknown is Other
func ParseKind(name string) Kind {
	for kind, n := range kindNames {
		if n == name {
			return kind
		}
	}
	return Other
}

// Returns the file name of the icon for a state and a kind, e.g. armed-linux.ico
func FileName(armed bool, kind Kind) string {
	state := "default"
	if armed {
		state = "armed"
	}
	return state + "-" + kind.String() + ".ico"
}

// Classifies an EFI loader path such as `\EFI\ubuntu\shimx64.efi`
//
// Only loaders that identify their system are classified: the removable-media fallback
// `\EFI\BOOT\BOOTX64.EFI` and anything unknown stay Other.
func KindOf(loader string) Kind {
	p := strings.ToLower(strings.ReplaceAll(loader, `\`, "/"))
	base := path.Base(p)
	switch {
	case p == "" || p == ".":
		return Other
	case base == "bootmgfw.efi":
		return Windows
	case strings.HasPrefix(p, "/efi/linux/"),
		strings.HasPrefix(base, "shim"),
		strings.HasPrefix(base, "grub"),
		strings.HasPrefix(base, "systemd-boot"),
		strings.HasPrefix(base, "vmlinuz"):
		return Linux
	}
	return Other
}

var sizes = []int{16, 24, 32, 48, 256}

const subsamples = 4

var (
	blue   = color.RGBA{0, 120, 212, 255}   // Windows
	orange = color.RGBA{233, 84, 32, 255}   // Linux
	grey   = color.RGBA{107, 114, 128, 255} // anything else, default
	green  = color.RGBA{22, 163, 74, 255}   // anything else, armed
	white  = color.RGBA{255, 255, 255, 255}
)

// A shape returns the colour at (x, y) in the unit square, or false for transparent
type shape func(x, y float64) (color.RGBA, bool)

// A mark reports whether (x, y) belongs to the white mark drawn on the background
type mark func(x, y float64) bool

// A rounded tile: the next boot follows the boot order
func tile(x, y float64) bool {
	m, r := 0.06, 0.16 // outer margin, corner radius
	if x < m || x > 1-m || y < m || y > 1-m {
		return false
	}
	cx := math.Min(math.Max(x, m+r), 1-m-r)
	cy := math.Min(math.Max(y, m+r), 1-m-r)
	return (x-cx)*(x-cx)+(y-cy)*(y-cy) <= r*r
}

// A disc: the next boot goes to the shortcut's entry, once
func disc(x, y float64) bool {
	return math.Hypot(x-0.5, y-0.5) <= 0.46
}

// Three lines, an ordered list
func lines(x, y float64) bool {
	for _, line := range []float64{0.31, 0.5, 0.69} {
		if x >= 0.26 && x <= 0.74 && math.Abs(y-line) <= 0.045 {
			return true
		}
	}
	return false
}

// A forward arrow
func arrow(x, y float64) bool {
	shaft := x >= 0.25 && x <= 0.55 && math.Abs(y-0.5) <= 0.07
	head := x >= 0.5 && x <= 0.77 && math.Abs(y-0.5) <= (0.77-x)*0.85
	return shaft || head
}

// Reports whether (x, y) lies within half-width w of the polyline through the points
func stroke(x, y, w float64, points ...[2]float64) bool {
	for i := 0; i+1 < len(points); i++ {
		ax, ay, bx, by := points[i][0], points[i][1], points[i+1][0], points[i+1][1]
		dx, dy := bx-ax, by-ay
		t := math.Max(0, math.Min(1, ((x-ax)*dx+(y-ay)*dy)/(dx*dx+dy*dy)))
		if math.Hypot(x-(ax+t*dx), y-(ay+t*dy)) <= w {
			return true
		}
	}
	return false
}

// A capital W
func letterW(x, y float64) bool {
	return stroke(x, y, 0.05, [2]float64{0.25, 0.3}, [2]float64{0.36, 0.7}, [2]float64{0.5, 0.42}, [2]float64{0.64, 0.7}, [2]float64{0.75, 0.3})
}

// A capital L
func letterL(x, y float64) bool {
	return stroke(x, y, 0.05, [2]float64{0.38, 0.27}, [2]float64{0.38, 0.72}, [2]float64{0.67, 0.72})
}

// Draws a white mark on a coloured background
func compose(background mark, colour color.RGBA, m mark) shape {
	return func(x, y float64) (color.RGBA, bool) {
		if !background(x, y) {
			return color.RGBA{}, false
		}
		if m(x, y) {
			return white, true
		}
		return colour, true
	}
}

// Returns the shape for a kind on a background, with the fallback mark and colour for Other
func shapeFor(kind Kind, background mark, fallback mark, fallbackColour color.RGBA) shape {
	switch kind {
	case Windows:
		return compose(background, blue, letterW)
	case Linux:
		return compose(background, orange, letterL)
	}
	return compose(background, fallbackColour, fallback)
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

// Returns every icon file, keyed by file name: both states for each kind
func Files() (map[string][]byte, error) {
	files := map[string][]byte{}
	for kind := range kindNames {
		for _, armed := range []bool{false, true} {
			s := shapeFor(kind, tile, lines, grey)
			if armed {
				s = shapeFor(kind, disc, arrow, green)
			}
			data, err := ico(s)
			if err != nil {
				return nil, err
			}
			files[FileName(armed, kind)] = data
		}
	}
	return files, nil
}
