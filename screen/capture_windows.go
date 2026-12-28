//go:build windows

package screen

import (
	"fmt"
	"sync"
	"unsafe"
)

func EnableDPI() {
	dpiOnce.Do(func() {
		// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = (HANDLE)-4
		r, _, _ := procSetProcessDpiAwarenessContext.Call(^uintptr(3))
		if r == 0 {
			procSetProcessDPIAware.Call()
		}
	})
}

var dpiOnce sync.Once

func CaptureSupported() bool { return true }

func screenDC() (uintptr, error) {
	hdc, _, _ := procGetDC.Call(0)
	if hdc == 0 {
		return 0, fmt.Errorf("GetDC failed")
	}
	return hdc, nil
}

func systemMetric(idx uintptr) int {
	r, _, _ := procGetSystemMetrics.Call(idx)
	return int(int32(r))
}

// CapturePNG grabs the virtual screen (all monitors) as a PNG.
func CapturePNG() ([]byte, error) {
	EnableDPI()
	x := systemMetric(smXVirtualScreen)
	y := systemMetric(smYVirtualScreen)
	w := systemMetric(smCXVirtualScreen)
	h := systemMetric(smCYVirtualScreen)
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("нет доступного экрана")
	}
	if w > 20000 || h > 20000 || w*h > 50_000_000 {
		return nil, fmt.Errorf("экран слишком большой для снимка")
	}

	hdc, err := screenDC()
	if err != nil {
		return nil, err
	}
	defer procReleaseDC.Call(0, hdc)

	mem, _, _ := procCreateCompatibleDC.Call(hdc)
	if mem == 0 {
		return nil, fmt.Errorf("CreateCompatibleDC failed")
	}
	defer procDeleteDC.Call(mem)

	bmp, _, _ := procCreateCompatibleBitmap.Call(hdc, uintptr(w), uintptr(h))
	if bmp == 0 {
		return nil, fmt.Errorf("CreateCompatibleBitmap failed")
	}
	defer procDeleteObject.Call(bmp)

	old, _, _ := procSelectObject.Call(mem, bmp)
	if old == 0 {
		return nil, fmt.Errorf("SelectObject failed")
	}
	blt, _, _ := procBitBlt.Call(
		mem,
		0,
		0,
		uintptr(w),
		uintptr(h),
		hdc,
		uintptr(int32(x)),
		uintptr(int32(y)),
		srcCopy|captureBlt,
	)
	procSelectObject.Call(mem, old)
	if blt == 0 {
		return nil, fmt.Errorf("BitBlt failed")
	}
	return bitmapHandleToPNG(hdc, bmp, w, h)
}

func bitmapHandleToPNG(hdc, hbmp uintptr, width, height int) ([]byte, error) {
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("пустой кадр")
	}
	if hdc == 0 {
		var err error
		hdc, err = screenDC()
		if err != nil {
			return nil, err
		}
		defer procReleaseDC.Call(0, hdc)
	}
	var bi bitmapInfoHeader
	bi.BiSize = uint32(unsafe.Sizeof(bi))
	bi.BiWidth = int32(width)
	bi.BiHeight = -int32(height)
	bi.BiPlanes = 1
	bi.BiBitCount = 32
	bi.BiSizeImage = uint32(width * height * 4)

	pix := make([]byte, width*height*4)
	r, _, _ := procGetDIBits.Call(
		hdc,
		hbmp,
		0,
		uintptr(height),
		uintptr(unsafe.Pointer(&pix[0])),
		uintptr(unsafe.Pointer(&bi)),
		0,
	)
	if r == 0 {
		return nil, fmt.Errorf("GetDIBits failed")
	}
	return bgraToPNG(width, height, pix)
}
