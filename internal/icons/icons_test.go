package icons

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"testing"
)

func TestFiles(t *testing.T) {
	files, err := Files()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{Default, Armed} {
		data := files[name]
		var header [3]uint16
		binary.Read(bytes.NewReader(data), binary.LittleEndian, &header)
		if header != [3]uint16{0, 1, uint16(len(sizes))} {
			t.Fatalf("%s: bad header %v", name, header)
		}
		for index, size := range sizes {
			entry := data[6+16*index : 6+16*(index+1)]
			length := binary.LittleEndian.Uint32(entry[8:])
			offset := binary.LittleEndian.Uint32(entry[12:])
			img, err := png.Decode(bytes.NewReader(data[offset : offset+length]))
			if err != nil {
				t.Fatalf("%s %d: %v", name, size, err)
			}
			if img.Bounds().Dx() != size || int(entry[0]) != size%256 {
				t.Fatalf("%s: entry %d is %d px, want %d", name, index, img.Bounds().Dx(), size)
			}
			// Corners are transparent and the centre is opaque
			if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
				t.Errorf("%s %d: opaque corner", name, size)
			}
			if _, _, _, a := img.At(size/2, size/2).RGBA(); a == 0 {
				t.Errorf("%s %d: transparent centre", name, size)
			}
		}
	}
}

// Each state has its own colour and white mark, so the two icons cannot be mistaken for each other
func TestShapes(t *testing.T) {
	cases := []struct {
		name string
		s    shape
		x, y float64
		want string
	}{
		{"default edge", defaultShape, 0.15, 0.5, "grey"},
		{"default line", defaultShape, 0.5, 0.31, "white"},
		{"default gap", defaultShape, 0.5, 0.4, "grey"},
		{"default corner", defaultShape, 0.07, 0.07, "none"},
		{"armed edge", armedShape, 0.15, 0.5, "green"},
		{"armed shaft", armedShape, 0.3, 0.5, "white"},
		{"armed head", armedShape, 0.6, 0.4, "white"},
		{"armed above shaft", armedShape, 0.3, 0.4, "green"},
		{"armed outside", armedShape, 0.05, 0.05, "none"},
	}
	names := map[[4]uint8]string{
		{grey.R, grey.G, grey.B, 255}:    "grey",
		{green.R, green.G, green.B, 255}: "green",
		{255, 255, 255, 255}:             "white",
	}
	for _, c := range cases {
		got := "none"
		if colour, ok := c.s(c.x, c.y); ok {
			got = names[[4]uint8{colour.R, colour.G, colour.B, colour.A}]
		}
		if got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}
