package main

import (
	"fmt"
	"reflect"
	"testing"
	"time"
)

func TestApply(t *testing.T) {
	const (
		window    uintptr = 10
		imeWindow uintptr = 20
		japanese  uintptr = 0x04110411
		us        uintptr = 0x04090409
		never             = -1
	)
	jp := keyboardLayout{hkl: japanese, klid: japaneseLayout}
	en := keyboardLayout{hkl: us, klid: usLayout}
	type message struct{ hwnd, msg, wParam, lParam uintptr }
	langChange := func(layout uintptr) message {
		return message{window, wmInputLangChangeRequest, 0, layout}
	}
	imeControl := func(command, value uintptr) message {
		return message{imeWindow, wmIMEControl, command, value}
	}
	type input struct {
		source      inputSource
		layouts     []keyboardLayout
		foreground  uintptr
		ime         uintptr
		layoutDelay int     // currentLayout calls that still report the old layout; never keeps it
		ignore      uintptr // IME set command the fake IME ignores
		drop        message // message the window does not accept
		open, mode  uintptr // initial IME state
	}
	type want struct {
		err      string
		messages []message
		sleeps   int
	}
	hiraganaMessages := []message{
		langChange(japanese),
		imeControl(imcSetOpenStatus, 1),
		imeControl(imcSetConversionMode, imeConversionHiragana),
	}
	tests := []struct {
		name  string
		input input
		want  want
	}{
		{
			name:  "layout only",
			input: input{source: inputSource{layout: usLayout}, layouts: []keyboardLayout{jp, en}, foreground: window},
			want:  want{messages: []message{langChange(us)}},
		},
		{
			name:  "layout changes after retries",
			input: input{source: inputSource{layout: usLayout}, layouts: []keyboardLayout{jp, en}, foreground: window, layoutDelay: 3},
			want:  want{messages: []message{langChange(us)}, sleeps: 3},
		},
		{
			name:  "layout does not change",
			input: input{source: inputSourceAliases["hiragana"], layouts: []keyboardLayout{jp}, foreground: window, ime: imeWindow, layoutDelay: never},
			want: want{
				err:      fmt.Sprintf("select %q: keyboard layout did not change", "00000411"),
				messages: []message{langChange(japanese)},
				sleeps:   verifyAttempts - 1,
			},
		},
		{
			name:  "IME off",
			input: input{source: inputSourceAliases["abc"], layouts: []keyboardLayout{jp}, foreground: window, ime: imeWindow, open: 1, mode: imeConversionHiragana},
			want:  want{messages: []message{langChange(japanese), imeControl(imcSetOpenStatus, 0)}},
		},
		{
			name:  "hiragana",
			input: input{source: inputSourceAliases["hiragana"], layouts: []keyboardLayout{jp}, foreground: window, ime: imeWindow, mode: 0x09},
			want:  want{messages: hiraganaMessages},
		},
		{
			name:  "open status does not change",
			input: input{source: inputSourceAliases["hiragana"], layouts: []keyboardLayout{jp}, foreground: window, ime: imeWindow, ignore: imcSetOpenStatus},
			want: want{
				err:      fmt.Sprintf("select %q: IME open status did not change", "00000411"),
				messages: hiraganaMessages[:2],
				sleeps:   verifyAttempts - 1,
			},
		},
		{
			name:  "conversion mode does not change",
			input: input{source: inputSourceAliases["hiragana"], layouts: []keyboardLayout{jp}, foreground: window, ime: imeWindow, mode: 0x09, ignore: imcSetConversionMode},
			want: want{
				err:      fmt.Sprintf("select %q: IME conversion mode did not change", "00000411"),
				messages: hiraganaMessages,
				sleeps:   verifyAttempts - 1,
			},
		},
		{
			name:  "enumeration failed",
			input: input{source: inputSource{layout: usLayout}},
			want:  want{err: "could not enumerate enabled input sources"},
		},
		{
			name:  "missing layout",
			input: input{source: inputSource{layout: usLayout}, layouts: []keyboardLayout{jp}, foreground: window},
			want:  want{err: fmt.Sprintf("no enabled input source with ID %q", "00000409")},
		},
		{
			name:  "no foreground window",
			input: input{source: inputSource{layout: usLayout}, layouts: []keyboardLayout{en}},
			want:  want{err: "no foreground window"},
		},
		{
			name:  "no IME window",
			input: input{source: inputSourceAliases["abc"], layouts: []keyboardLayout{jp}, foreground: window},
			want: want{
				err:      fmt.Sprintf("select %q: could not find IME window", "00000411"),
				messages: []message{langChange(japanese)},
			},
		},
		{
			name:  "layout request not delivered",
			input: input{source: inputSource{layout: usLayout}, layouts: []keyboardLayout{en}, foreground: window, drop: langChange(us)},
			want: want{
				err:      fmt.Sprintf("select %q: request keyboard layout: window did not accept the message", "00000409"),
				messages: []message{langChange(us)},
			},
		},
		{
			name:  "IME set not delivered",
			input: input{source: inputSourceAliases["abc"], layouts: []keyboardLayout{jp}, foreground: window, ime: imeWindow, drop: imeControl(imcSetOpenStatus, 0)},
			want: want{
				err:      fmt.Sprintf("select %q: set IME open status: window did not accept the message", "00000411"),
				messages: []message{langChange(japanese), imeControl(imcSetOpenStatus, 0)},
			},
		},
		{
			name:  "IME query not delivered",
			input: input{source: inputSourceAliases["abc"], layouts: []keyboardLayout{jp}, foreground: window, ime: imeWindow, drop: imeControl(imcGetOpenStatus, 0)},
			want: want{
				err:      fmt.Sprintf("select %q: get IME open status: window did not accept the message", "00000411"),
				messages: []message{langChange(japanese), imeControl(imcSetOpenStatus, 0)},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var (
				messages    []message
				sleeps      int
				layout      uintptr
				pending     uintptr
				layoutCalls int
				open, mode  = tt.input.open, tt.input.mode
			)
			api := inputSourceAPI{
				enabledLayouts:   func() []keyboardLayout { return tt.input.layouts },
				foregroundWindow: func() uintptr { return tt.input.foreground },
				currentLayout: func(hwnd uintptr) uintptr {
					if hwnd != window {
						t.Fatalf("layout requested for %d, want %d", hwnd, window)
					}
					layoutCalls++
					if tt.input.layoutDelay != never && layoutCalls > tt.input.layoutDelay {
						layout = pending
					}
					return layout
				},
				imeWindow: func(hwnd uintptr) uintptr {
					if hwnd != window {
						t.Fatalf("IME window requested for %d, want %d", hwnd, window)
					}
					return tt.input.ime
				},
				sendMessage: func(hwnd, msg, wParam, lParam uintptr) (uintptr, bool) {
					m := message{hwnd, msg, wParam, lParam}
					isQuery := msg == wmIMEControl && (wParam == imcGetOpenStatus || wParam == imcGetConversionMode)
					if !isQuery {
						messages = append(messages, m)
					}
					if m == tt.input.drop {
						return 0, false
					}
					switch {
					case msg == wmIMEControl && wParam == imcGetOpenStatus:
						return open, true
					case msg == wmIMEControl && wParam == imcGetConversionMode:
						return mode, true
					}
					switch {
					case msg == wmInputLangChangeRequest:
						pending = lParam
					case wParam == tt.input.ignore:
					case wParam == imcSetOpenStatus:
						open = lParam
					case wParam == imcSetConversionMode:
						mode = lParam
					}
					return 0, true
				},
				sleep: func(d time.Duration) {
					if d != verifyInterval {
						t.Fatalf("sleep(%v), want %v", d, verifyInterval)
					}
					sleeps++
				},
			}
			err := api.apply(tt.input.source)
			if tt.want.err == "" {
				if err != nil {
					t.Fatalf("apply: %v", err)
				}
			} else if err == nil || err.Error() != tt.want.err {
				t.Fatalf("apply error = %v, want %q", err, tt.want.err)
			}
			if !reflect.DeepEqual(messages, tt.want.messages) {
				t.Errorf("messages = %v, want %v", messages, tt.want.messages)
			}
			if sleeps != tt.want.sleeps {
				t.Errorf("sleeps = %d, want %d", sleeps, tt.want.sleeps)
			}
		})
	}
}

func TestFindLayout(t *testing.T) {
	var (
		japanese      = keyboardLayout{hkl: 0x04110411, klid: 0x00000411}
		englishUS     = keyboardLayout{hkl: 0x04090409, klid: 0x00000409}
		japaneseUS    = keyboardLayout{hkl: 0x04090411, klid: 0x00000409}
		dvorak        = keyboardLayout{hkl: 0xF0020409, klid: 0x00010409}
		international = keyboardLayout{hkl: 0xF0010409, klid: 0x00020409}
	)
	tests := []struct {
		name    string
		layouts []keyboardLayout
		klid    uint32
		want    uintptr
		found   bool
	}{
		{name: "exact KLID", layouts: []keyboardLayout{japanese, englishUS}, klid: 0x00000411, want: 0x04110411, found: true},
		{name: "Dvorak", layouts: []keyboardLayout{englishUS, dvorak, international}, klid: 0x00010409, want: 0xF0020409, found: true},
		{name: "US International", layouts: []keyboardLayout{englishUS, dvorak, international}, klid: 0x00020409, want: 0xF0010409, found: true},
		{name: "matching language preferred", layouts: []keyboardLayout{japaneseUS, englishUS}, klid: 0x00000409, want: 0x04090409, found: true},
		{name: "matching language preferred in any order", layouts: []keyboardLayout{englishUS, japaneseUS}, klid: 0x00000409, want: 0x04090409, found: true},
		{name: "other language as fallback", layouts: []keyboardLayout{japanese, japaneseUS}, klid: 0x00000409, want: 0x04090411, found: true},
		{name: "not enabled", layouts: []keyboardLayout{japanese, englishUS}, klid: 0x00010409},
		{name: "no layouts", klid: 0x00000409},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, found := findLayout(tt.layouts, tt.klid)
			if got != tt.want || found != tt.found {
				t.Errorf("findLayout = (%#x, %t), want (%#x, %t)", got, found, tt.want, tt.found)
			}
		})
	}
}

func TestIsHiragana(t *testing.T) {
	tests := map[uintptr]bool{
		0x19: true,
		0x09: false,
		0x1B: false,
		0x00: false,
	}
	for mode, want := range tests {
		if got := isHiragana(mode); got != want {
			t.Errorf("isHiragana(%#x) = %t, want %t", mode, got, want)
		}
	}
}

func TestResolveInputSource(t *testing.T) {
	tests := []struct {
		id   string
		want inputSource
		err  bool
	}{
		{id: "abc", want: inputSource{layout: japaneseLayout, ime: imeOff}},
		{id: "hiragana", want: inputSource{layout: japaneseLayout, ime: imeHiragana}},
		{id: "us", want: inputSource{layout: usLayout}},
		{id: "00000411", want: inputSource{layout: japaneseLayout}},
		{id: "0000040c", want: inputSource{layout: 0x0000040C}},
		{id: "ABC", err: true},
		{id: "411", err: true},
		{id: "0000041z", err: true},
		{id: "", err: true},
	}
	for _, tt := range tests {
		got, err := resolveInputSource(tt.id)
		if tt.err {
			want := fmt.Sprintf("no enabled input source with ID %q", tt.id)
			if err == nil || err.Error() != want {
				t.Errorf("resolveInputSource(%q) error = %v, want %q", tt.id, err, want)
			}
			continue
		}
		if err != nil || got != tt.want {
			t.Errorf("resolveInputSource(%q) = (%v, %v), want %v", tt.id, got, err, tt.want)
		}
	}
}
