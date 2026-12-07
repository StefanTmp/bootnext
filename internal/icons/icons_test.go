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
