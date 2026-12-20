package main

import (
	"errors"
	"fmt"
	"runtime"
	"strconv"
	"syscall"
	"time"
	"unsafe"
)

const (
	wmInputLangChangeRequest = 0x0050
	wmIMEControl             = 0x0283
	imcGetConversionMode     = 0x0001
	imcSetConversionMode     = 0x0002
	imcGetOpenStatus         = 0x0005
	imcSetOpenStatus         = 0x0006
	// IME_CMODE_NATIVE | IME_CMODE_FULLSHAPE | IME_CMODE_ROMAN
	imeConversionHiragana = 0x0019
	imeConversionKatakana = 0x0002

	verifyAttempts = 10
	verifyInterval = 20 * time.Millisecond

	smtoAbortIfHung   = 0x0002
	sendTimeoutMillis = 1000
	klNameLength      = 9

	japaneseLayout = 0x00000411
	usLayout       = 0x00000409
)

type imeState int

const (
	imeUnchanged imeState = iota
	imeOff
	imeHiragana
)

type inputSource struct {
	layout uint32
	ime    imeState
}

var inputSourceAliases = map[string]inputSource{
	"abc":      {layout: japaneseLayout, ime: imeOff},
	"hiragana": {layout: japaneseLayout, ime: imeHiragana},
	"us":       {layout: usLayout},
}

func selectSource(id string) error {
	source, err := resolveInputSource(id)
	if err != nil {
		return err
	}
	return loadInputSourceAPI().apply(source)
}

// resolveInputSource accepts an alias or an 8-digit keyboard layout ID (KLID).
func resolveInputSource(id string) (inputSource, error) {
	if source, ok := inputSourceAliases[id]; ok {
		return source, nil
	}
	if len(id) == 8 {
		if layout, err := strconv.ParseUint(id, 16, 32); err == nil {
			return inputSource{layout: uint32(layout)}, nil
		}
	}
	return inputSource{}, fmt.Errorf("no enabled input source with ID %q", id)
}

// keyboardLayout is an enabled layout handle (HKL) and its keyboard layout ID (KLID).
type keyboardLayout struct {
	hkl  uintptr
	klid uint32
}

type inputSourceAPI struct {
	enabledLayouts   func() []keyboardLayout
	foregroundWindow func() uintptr
	currentLayout    func(window uintptr) uintptr
	imeWindow        func(uintptr) uintptr
	// sendMessage reports false when the message was not delivered (blocked, hung or timed out).
	sendMessage func(hwnd, msg, wParam, lParam uintptr) (uintptr, bool)
	sleep       func(time.Duration)
}

func (api *inputSourceAPI) apply(source inputSource) error {
	id := fmt.Sprintf("%08X", source.layout)
	layouts := api.enabledLayouts()
	if len(layouts) == 0 {
		return errors.New("could not enumerate enabled input sources")
	}
	layout, ok := findLayout(layouts, source.layout)
	if !ok {
		return fmt.Errorf("no enabled input source with ID %q", id)
	}

	window := api.foregroundWindow()
	if window == 0 {
		return errors.New("no foreground window")
	}
	if err := api.switchTo(window, layout, source.ime); err != nil {
		return fmt.Errorf("select %q: %w", id, err)
	}
	return nil
}

func (api *inputSourceAPI) switchTo(window, layout uintptr, state imeState) error {
	if _, err := api.send(window, wmInputLangChangeRequest, 0, layout); err != nil {
		return fmt.Errorf("request keyboard layout: %w", err)
	}
	if err := api.waitFor("keyboard layout", func() (bool, error) {
		return api.currentLayout(window) == layout, nil
	}); err != nil {
		return err
	}
	if state == imeUnchanged {
		return nil
	}

	ime := api.imeWindow(window)
	if ime == 0 {
		return errors.New("could not find IME window")
	}
	var open uintptr
	if state == imeHiragana {
		open = 1
	}
	if err := api.setIME(ime, "IME open status", imcSetOpenStatus, imcGetOpenStatus, open, func(current uintptr) bool {
		return current == open
	}); err != nil {
		return err
	}
	if state != imeHiragana {
		return nil
	}
	return api.setIME(ime, "IME conversion mode", imcSetConversionMode, imcGetConversionMode, imeConversionHiragana, isHiragana)
}

func (api *inputSourceAPI) setIME(ime uintptr, name string, set, get, value uintptr, done func(uintptr) bool) error {
	if _, err := api.send(ime, wmIMEControl, set, value); err != nil {
		return fmt.Errorf("set %s: %w", name, err)
	}
	return api.waitFor(name, func() (bool, error) {
		current, err := api.send(ime, wmIMEControl, get, 0)
		if err != nil {
			return false, fmt.Errorf("get %s: %w", name, err)
		}
		return done(current), nil
	})
}

func (api *inputSourceAPI) send(hwnd, msg, wParam, lParam uintptr) (uintptr, error) {
	result, ok := api.sendMessage(hwnd, msg, wParam, lParam)
	if !ok {
		return 0, errors.New("window did not accept the message")
	}
	return result, nil
}

// waitFor polls done until it reports true, fails, or the attempts run out.
func (api *inputSourceAPI) waitFor(name string, done func() (bool, error)) error {
	for i := range verifyAttempts {
		ok, err := done()
		if err != nil {
			return err
		}
		if ok {
			return nil
		}
		if i < verifyAttempts-1 {
			api.sleep(verifyInterval)
		}
	}
	return fmt.Errorf("%s did not change", name)
}

func isHiragana(mode uintptr) bool {
	return mode&imeConversionHiragana == imeConversionHiragana && mode&imeConversionKatakana == 0
}

// findLayout picks the enabled layout with the KLID, preferring one whose
// language (the HKL's low word) matches the KLID's language.
func findLayout(layouts []keyboardLayout, klid uint32) (uintptr, bool) {
	var found uintptr
	ok := false
	for _, l := range layouts {
		if l.klid != klid {
			continue
		}
		if uint32(l.hkl)&0xFFFF == klid&0xFFFF {
			return l.hkl, true
		}
		if !ok {
			found, ok = l.hkl, true
		}
	}
	return found, ok
}

func loadInputSourceAPI() *inputSourceAPI {
	user32 := syscall.NewLazyDLL("user32.dll")
	imm32 := syscall.NewLazyDLL("imm32.dll")
	getKeyboardLayoutList := user32.NewProc("GetKeyboardLayoutList")
	getForegroundWindow := user32.NewProc("GetForegroundWindow")
	getWindowThreadProcessID := user32.NewProc("GetWindowThreadProcessId")
	getKeyboardLayout := user32.NewProc("GetKeyboardLayout")
	activateKeyboardLayout := user32.NewProc("ActivateKeyboardLayout")
	getKeyboardLayoutName := user32.NewProc("GetKeyboardLayoutNameW")
	sendMessageTimeout := user32.NewProc("SendMessageTimeoutW")
	immGetDefaultIMEWnd := imm32.NewProc("ImmGetDefaultIMEWnd")

	return &inputSourceAPI{
		enabledLayouts: func() []keyboardLayout {
			n, _, _ := getKeyboardLayoutList.Call(0, 0)
			if n == 0 {
				return nil
			}
			list := make([]uintptr, n)
			n, _, _ = getKeyboardLayoutList.Call(n, uintptr(unsafe.Pointer(&list[0])))

			// The KLID can only be read for the calling thread's active layout, so
			// activate each layout on this thread only and restore it afterwards.
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			original, _, _ := getKeyboardLayout.Call(0)
			defer activateKeyboardLayout.Call(original, 0) //nolint:errcheck // Best-effort restore of this thread's layout.

			layouts := make([]keyboardLayout, 0, n)
			for _, hkl := range list[:n] {
				if activated, _, _ := activateKeyboardLayout.Call(hkl, 0); activated == 0 {
					continue
				}
				name := make([]uint16, klNameLength)
				if ok, _, _ := getKeyboardLayoutName.Call(uintptr(unsafe.Pointer(&name[0]))); ok == 0 {
					continue
				}
				klid, err := strconv.ParseUint(syscall.UTF16ToString(name), 16, 32)
				if err != nil {
					continue
				}
				layouts = append(layouts, keyboardLayout{hkl: hkl, klid: uint32(klid)})
			}
			return layouts
		},
		foregroundWindow: func() uintptr {
			window, _, _ := getForegroundWindow.Call()
			return window
		},
		currentLayout: func(window uintptr) uintptr {
			thread, _, _ := getWindowThreadProcessID.Call(window, 0)
			layout, _, _ := getKeyboardLayout.Call(thread)
			return layout
		},
		imeWindow: func(window uintptr) uintptr {
			ime, _, _ := immGetDefaultIMEWnd.Call(window)
			return ime
		},
		sendMessage: func(hwnd, msg, wParam, lParam uintptr) (uintptr, bool) {
			var result uintptr
			ok, _, _ := sendMessageTimeout.Call(hwnd, msg, wParam, lParam, smtoAbortIfHung, sendTimeoutMillis, uintptr(unsafe.Pointer(&result)))
			return result, ok != 0
		},
		sleep: time.Sleep,
	}
}
