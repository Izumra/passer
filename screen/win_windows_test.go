//go:build windows

package screen

import (
	"image/png"
	"bytes"
	"testing"
	"unsafe"
)

func TestWindowsStructSizes(t *testing.T) {
	if unsafe.Sizeof(bitmapInfoHeader{}) != 40 {
		t.Fatalf("BITMAPINFOHEADER size %d", unsafe.Sizeof(bitmapInfoHeader{}))
	}
	if unsafe.Sizeof(winBitmap{}) != 32 {
		t.Fatalf("BITMAP size %d", unsafe.Sizeof(winBitmap{}))
	}
	if unsafe.Sizeof(msg{}) != 48 {
		t.Fatalf("MSG size %d", unsafe.Sizeof(msg{}))
	}
	if unsafe.Sizeof(kbdll{}) != 24 {
		t.Fatalf("KBDLLHOOKSTRUCT size %d", unsafe.Sizeof(kbdll{}))
	}
}

func TestCapturePNG(t *testing.T) {
	EnableDPI()
	b, err := CapturePNG()
	if err != nil {
		t.Fatal(err)
	}
	if len(b) < 1000 || string(b[:8]) != "\x89PNG\r\n\x1a\n" {
		t.Fatalf("unexpected png len=%d", len(b))
	}
	if _, err := png.Decode(bytes.NewReader(b)); err != nil {
		t.Fatal(err)
	}
}
