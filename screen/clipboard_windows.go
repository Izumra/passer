//go:build windows

package screen

import (
	"fmt"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	pngFormatOnce sync.Once
	pngFormat     uintptr
)

func clipboardPNGFormat() uintptr {
	pngFormatOnce.Do(func() {
		p, err := windows.UTF16PtrFromString("PNG")
		if err != nil {
			return
		}
		r, _, _ := procRegisterClipboardFormat.Call(uintptr(unsafe.Pointer(p)))
		pngFormat = r
	})
	return pngFormat
}

func formatAvailable(format uintptr) bool {
	r, _, _ := procIsClipboardFormatAvailable.Call(format)
	return r != 0
}

func openClipboard() bool {
	for i := 0; i < 15; i++ {
		r, _, _ := procOpenClipboard.Call(0)
		if r != 0 {
			return true
		}
		time.Sleep(15 * time.Millisecond)
	}
	return false
}

func copyClipboard(format uintptr) []byte {
	h, _, _ := procGetClipboardData.Call(format)
	if h == 0 {
		return nil
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		return nil
	}
	defer procGlobalUnlock.Call(h)
	n, _, _ := procGlobalSize.Call(h)
	if n == 0 || n > 64<<20 {
		return nil
	}
	buf := make([]byte, n)
	copy(buf, unsafe.Slice((*byte)(unsafe.Pointer(p)), n))
	return buf
}

// readClipboardImage returns a PNG from the clipboard.
// kind is "png" when the PNG clipboard format was present (Win+Shift+S)
// and "dib" when only a bitmap was present (Print Screen).
func readClipboardImage() (png []byte, kind string, err error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if !openClipboard() {
		return nil, "", fmt.Errorf("clipboard busy")
	}
	defer procCloseClipboard.Call()

	if f := clipboardPNGFormat(); f != 0 && formatAvailable(f) {
		raw := trimPNG(copyClipboard(f))
		if len(raw) >= 8 && string(raw[:8]) == "\x89PNG\r\n\x1a\n" {
			return raw, "png", nil
		}
	}
	if formatAvailable(cfDIB) {
		if img, convErr := dibToPNG(copyClipboard(cfDIB)); convErr == nil {
			return img, "dib", nil
		}
	}
	if formatAvailable(cfDIBV5) {
		if img, convErr := dibToPNG(copyClipboard(cfDIBV5)); convErr == nil {
			return img, "dib", nil
		}
	}
	if formatAvailable(cfBitmap) {
		h, _, _ := procGetClipboardData.Call(cfBitmap)
		if h != 0 {
			var bm winBitmap
			procGetObject.Call(h, unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm)))
			img, convErr := bitmapHandleToPNG(0, h, int(bm.Width), int(bm.Height))
			if convErr == nil {
				return img, "dib", nil
			}
		}
	}
	return nil, "", nil
}
