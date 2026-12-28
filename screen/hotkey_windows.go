//go:build windows

package screen

import (
	"context"
	"fmt"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// keyboardCallback must stay referenced so the hook thunk is not garbage-collected.
var keyboardCallback uintptr

type hotkeyState struct {
	mu     sync.Mutex
	hookOK bool
	kind   string
	at     time.Time
}

var keys hotkeyState

func (h *hotkeyState) setHook(ok bool) {
	h.mu.Lock()
	h.hookOK = ok
	h.mu.Unlock()
}

func (h *hotkeyState) arm(kind string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.kind == kind && time.Since(h.at) < 400*time.Millisecond {
		return
	}
	h.kind = kind
	h.at = time.Now()
}

// classify labels a clipboard image. Empty means the image was not caused by
// Print Screen or Win+Shift+S and should be ignored while the hook is active.
func (h *hotkeyState) classify(formatKind string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.hookOK {
		if h.kind == "printscreen" && time.Since(h.at) < 3*time.Second {
			h.kind = ""
			return "printscreen"
		}
		if h.kind == "snip" && time.Since(h.at) < 90*time.Second {
			h.kind = ""
			return "snip"
		}
		return ""
	}
	if formatKind == "png" {
		return "snip"
	}
	if formatKind == "dib" {
		return "printscreen"
	}
	return ""
}

func keyDown(vk uintptr) bool {
	r, _, _ := procGetAsyncKeyState.Call(vk)
	return r&0x8000 != 0
}

func keyboardProc(nCode, wParam, lParam uintptr) uintptr {
	if int32(nCode) >= 0 && lParam != 0 {
		kb := (*kbdll)(unsafe.Pointer(lParam))
		switch wParam {
		case wmKeyDown, wmKeyUp, wmSysKeyDown, wmSysKeyUp:
			if kb.VkCode == vkSnapshot {
				keys.arm("printscreen")
			}
		}
		if kb.VkCode == vkS && (wParam == wmKeyDown || wParam == wmSysKeyDown) {
			win := keyDown(vkLWin) || keyDown(vkRWin)
			if win && keyDown(vkShift) && !keyDown(vkControl) {
				keys.arm("snip")
			}
		}
	}
	r, _, _ := procCallNextHookEx.Call(0, nCode, wParam, lParam)
	return r
}

func runHotkeyHook(ctx context.Context) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if keyboardCallback == 0 {
		keyboardCallback = windows.NewCallback(keyboardProc)
	}
	hook, _, err := procSetWindowsHookEx.Call(whKeyboardLL, keyboardCallback, 0, 0)
	if hook == 0 {
		if err == nil {
			err = fmt.Errorf("SetWindowsHookEx failed")
		}
		return err
	}
	defer procUnhookWindowsHookEx.Call(hook)
	keys.setHook(true)

	var warm msg
	procPeekMessage.Call(uintptr(unsafe.Pointer(&warm)), 0, 0, 0, 0)
	tid := windows.GetCurrentThreadId()
	go func() {
		<-ctx.Done()
		procPostThreadMessage.Call(uintptr(tid), wmQuit, 0, 0)
	}()

	for {
		var m msg
		ret, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			return nil
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}
