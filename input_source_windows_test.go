package main

import (
	"fmt"
	"reflect"
	"testing"
)

func TestApply(t *testing.T) {
	const (
		window     uintptr = 10
		imeWindow  uintptr = 20
		japanese   uintptr = 0x04110411
		us         uintptr = 0x04090409
		failResult uintptr = 1
	)
	type message struct{ hwnd, msg, wParam, lParam uintptr }
	langChange := func(layout uintptr) message {
		return message{window, wmInputLangChangeRequest, 0, layout}
	}
	imeControl := func(command, value uintptr) message {
		return message{imeWindow, wmIMEControl, command, value}
	}
	type input struct {
		source     inputSource
		layouts    []uintptr
		foreground uintptr
		ime        uintptr
		failOn     uintptr
	}
	type want struct {
		err      string
		messages []message
	}
	tests := []struct {
		name  string
		input input
		want  want
	}{
		{
			name:  "layout only",
			input: input{source: inputSource{layout: usLayout}, layouts: []uintptr{japanese, us}, foreground: window},
			want:  want{messages: []message{langChange(us)}},
		},
		{
			name:  "IME off",
			input: input{source: inputSourceAliases["abc"], layouts: []uintptr{japanese}, foreground: window, ime: imeWindow},
			want:  want{messages: []message{langChange(japanese), imeControl(imcSetOpenStatus, 0)}},
		},
		{
			name:  "hiragana",
			input: input{source: inputSourceAliases["hiragana"], layouts: []uintptr{japanese}, foreground: window, ime: imeWindow},
			want: want{messages: []message{
				langChange(japanese),
				imeControl(imcSetOpenStatus, 1),
				imeControl(imcSetConversionMode, imeConversionHiragana),
			}},
		},
		{
			name:  "enumeration failed",
			input: input{source: inputSource{layout: usLayout}},
			want:  want{err: "could not enumerate enabled input sources"},
		},
		{
			name:  "missing layout",
			input: input{source: inputSource{layout: usLayout}, layouts: []uintptr{japanese}, foreground: window},
			want:  want{err: fmt.Sprintf("no enabled input source with ID %q", "00000409")},
		},
		{
			name:  "no foreground window",
			input: input{source: inputSource{layout: usLayout}, layouts: []uintptr{us}},
			want:  want{err: "no foreground window"},
		},
		{
			name:  "no IME window",
			input: input{source: inputSourceAliases["abc"], layouts: []uintptr{japanese}, foreground: window},
			want:  want{err: "could not find IME window", messages: []message{langChange(japanese)}},
		},
		{
			name:  "open status failed",
			input: input{source: inputSourceAliases["hiragana"], layouts: []uintptr{japanese}, foreground: window, ime: imeWindow, failOn: imcSetOpenStatus},
			want: want{
				err:      fmt.Sprintf("set IME open status for %q", "00000411"),
				messages: []message{langChange(japanese), imeControl(imcSetOpenStatus, 1)},
			},
		},
		{
			name:  "conversion mode failed",
			input: input{source: inputSourceAliases["hiragana"], layouts: []uintptr{japanese}, foreground: window, ime: imeWindow, failOn: imcSetConversionMode},
			want: want{
				err: fmt.Sprintf("set IME conversion mode for %q", "00000411"),
				messages: []message{
					langChange(japanese),
					imeControl(imcSetOpenStatus, 1),
					imeControl(imcSetConversionMode, imeConversionHiragana),
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var messages []message
			api := inputSourceAPI{
				layoutList:       func() []uintptr { return tt.input.layouts },
				foregroundWindow: func() uintptr { return tt.input.foreground },
				imeWindow: func(hwnd uintptr) uintptr {
					if hwnd != window {
						t.Fatalf("IME window requested for %d, want %d", hwnd, window)
					}
					return tt.input.ime
				},
				sendMessage: func(hwnd, msg, wParam, lParam uintptr) uintptr {
					messages = append(messages, message{hwnd, msg, wParam, lParam})
					if msg == wmIMEControl && wParam == tt.input.failOn {
						return failResult
					}
					return 0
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
		})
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
