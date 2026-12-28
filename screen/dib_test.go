package screen

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"testing"
)

func TestDIBToPNGBottomUp(t *testing.T) {
	dib := make([]byte, 40+4)
	binary.LittleEndian.PutUint32(dib[0:4], 40)
	binary.LittleEndian.PutUint32(dib[4:8], 1)
	binary.LittleEndian.PutUint32(dib[8:12], 1)
	binary.LittleEndian.PutUint16(dib[12:14], 1)
	binary.LittleEndian.PutUint16(dib[14:16], 32)
	// BGRA red
	dib[40] = 0
	dib[41] = 0
	dib[42] = 255
	dib[43] = 0

	out, err := dibToPNG(dib)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, a := img.At(0, 0).RGBA()
	if r>>8 != 255 || g>>8 != 0 || b>>8 != 0 || a>>8 != 255 {
		t.Fatalf("pixel = %d %d %d %d", r>>8, g>>8, b>>8, a>>8)
	}
	if img.Bounds() != image.Rect(0, 0, 1, 1) {
		t.Fatal(img.Bounds())
	}
}
