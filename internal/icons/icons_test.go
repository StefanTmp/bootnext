package icons

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"image/png"
	"testing"
)

func TestFiles(t *testing.T) {
	for _, kinds := range [][2]Kind{{Windows, Linux}, {Other, Other}, {Linux, Windows}} {
		files, err := Files(kinds[0], kinds[1])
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
				// Corners are transparent and the middle of the left edge is opaque
				if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
					t.Errorf("%s %d: opaque corner", name, size)
				}
				if _, _, _, a := img.At(size/8, size/2).RGBA(); a == 0 {
					t.Errorf("%s %d: transparent edge", name, size)
				}
			}
		}
	}
}

func TestKindOf(t *testing.T) {
	cases := map[string]Kind{
		`\EFI\Microsoft\Boot\bootmgfw.efi`: Windows,
		`\efi\microsoft\boot\BOOTMGFW.EFI`: Windows,
		`\EFI\ubuntu\shimx64.efi`:          Linux,
		`\EFI\fedora\shimaa64.efi`:         Linux,
		`\EFI\debian\grubx64.efi`:          Linux,
		`\EFI\systemd\systemd-bootx64.efi`: Linux,
		`\EFI\Linux\arch-linux.efi`:        Linux,
		`\vmlinuz-6.8.0`:                   Linux,
		`\EFI\BOOT\BOOTX64.EFI`:            Other,
		`\EFI\refind\refind_x64.efi`:       Other,
		``:                                 Other,
	}
	for loader, want := range cases {
		if got := KindOf(loader); got != want {
			t.Errorf("KindOf(%q) = %v, want %v", loader, got, want)
		}
	}
}

func name(c color.RGBA, ok bool) string {
	if !ok {
		return "none"
	}
	return map[color.RGBA]string{blue: "blue", orange: "orange", grey: "grey", green: "green", white: "white"}[c]
}

// Each state has its own shape, and each kind its own colour and mark
func TestShapes(t *testing.T) {
	windowsTile := shapeFor(Windows, tile, lines, grey)
	linuxDisc := shapeFor(Linux, disc, arrow, green)
	otherTile := shapeFor(Other, tile, lines, grey)
	otherDisc := shapeFor(Other, disc, arrow, green)
	cases := []struct {
		name string
		s    shape
		x, y float64
		want string
	}{
		{"W background", windowsTile, 0.12, 0.5, "blue"},
		{"W left stroke", windowsTile, 0.3, 0.45, "white"},
		{"W middle peak", windowsTile, 0.5, 0.44, "white"},
		{"W between strokes", windowsTile, 0.5, 0.65, "blue"},
		{"tile corner", windowsTile, 0.07, 0.07, "none"},
		{"L background", linuxDisc, 0.12, 0.5, "orange"},
		{"L stem", linuxDisc, 0.38, 0.4, "white"},
		{"L foot", linuxDisc, 0.6, 0.72, "white"},
		{"L inside the corner", linuxDisc, 0.55, 0.5, "orange"},
		{"disc outside", linuxDisc, 0.1, 0.1, "none"},
		{"other tile", otherTile, 0.12, 0.5, "grey"},
		{"other tile line", otherTile, 0.5, 0.31, "white"},
		{"other disc", otherDisc, 0.12, 0.5, "green"},
		{"other disc arrow", otherDisc, 0.6, 0.4, "white"},
	}
	for _, c := range cases {
		if got := name(c.s(c.x, c.y)); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}
