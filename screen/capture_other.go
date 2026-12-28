//go:build !windows

package screen

import "fmt"

func EnableDPI() {}

func CaptureSupported() bool { return false }

func CapturePNG() ([]byte, error) {
	return nil, fmt.Errorf("скриншот экрана доступен только в Windows")
}
