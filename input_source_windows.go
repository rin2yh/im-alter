package main

import (
	"errors"
	"fmt"
	"strconv"
	"syscall"
	"unsafe"
)

const (
	wmInputLangChangeRequest = 0x0050
	wmIMEControl             = 0x0283
	imcSetConversionMode     = 0x0002
	imcSetOpenStatus         = 0x0006
	// IME_CMODE_NATIVE | IME_CMODE_FULLSHAPE | IME_CMODE_ROMAN
	imeConversionHiragana = 0x0019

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

type inputSourceAPI struct {
	layoutList       func() []uintptr
	foregroundWindow func() uintptr
	imeWindow        func(uintptr) uintptr
	sendMessage      func(hwnd, msg, wParam, lParam uintptr) uintptr
}

func (api *inputSourceAPI) apply(source inputSource) error {
	id := fmt.Sprintf("%08X", source.layout)
	layouts := api.layoutList()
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
	api.sendMessage(window, wmInputLangChangeRequest, 0, layout)
	if source.ime == imeUnchanged {
		return nil
	}

	ime := api.imeWindow(window)
	if ime == 0 {
		return errors.New("could not find IME window")
	}
	var open uintptr
	if source.ime == imeHiragana {
		open = 1
	}
	if api.sendMessage(ime, wmIMEControl, imcSetOpenStatus, open) != 0 {
		return fmt.Errorf("set IME open status for %q", id)
	}
	if source.ime == imeHiragana && api.sendMessage(ime, wmIMEControl, imcSetConversionMode, imeConversionHiragana) != 0 {
		return fmt.Errorf("set IME conversion mode for %q", id)
	}
	return nil
}

// findLayout matches a KLID against the layout part (high word) of each enabled HKL.
func findLayout(layouts []uintptr, layout uint32) (uintptr, bool) {
	for _, hkl := range layouts {
		if uint32(hkl)>>16 == layout {
			return hkl, true
		}
	}
	return 0, false
}

func loadInputSourceAPI() *inputSourceAPI {
	user32 := syscall.NewLazyDLL("user32.dll")
	imm32 := syscall.NewLazyDLL("imm32.dll")
	getKeyboardLayoutList := user32.NewProc("GetKeyboardLayoutList")
	getForegroundWindow := user32.NewProc("GetForegroundWindow")
	sendMessage := user32.NewProc("SendMessageW")
	immGetDefaultIMEWnd := imm32.NewProc("ImmGetDefaultIMEWnd")

	return &inputSourceAPI{
		layoutList: func() []uintptr {
			n, _, _ := getKeyboardLayoutList.Call(0, 0)
			if n == 0 {
				return nil
			}
			list := make([]uintptr, n)
			n, _, _ = getKeyboardLayoutList.Call(n, uintptr(unsafe.Pointer(&list[0])))
			return list[:n]
		},
		foregroundWindow: func() uintptr {
			window, _, _ := getForegroundWindow.Call()
			return window
		},
		imeWindow: func(window uintptr) uintptr {
			ime, _, _ := immGetDefaultIMEWnd.Call(window)
			return ime
		},
		sendMessage: func(hwnd, msg, wParam, lParam uintptr) uintptr {
			result, _, _ := sendMessage.Call(hwnd, msg, wParam, lParam)
			return result
		},
	}
}
