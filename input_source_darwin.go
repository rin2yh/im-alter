package main

import (
	"fmt"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	nullRef    uintptr = 0
	osStatusOK int32   = 0
)

var inputSourceAliases = map[string]string{
	"abc":      "com.apple.keylayout.ABC",
	"hiragana": "com.apple.inputmethod.Kotoeri.RomajiTyping.Japanese",
	"us":       "com.apple.keylayout.US",
}

func selectSource(id string) error {
	id = resolveInputSourceID(id)
	api, err := loadInputSourceAPI()
	if err != nil {
		return err
	}

	return api.selectByID(id)
}

func resolveInputSourceID(id string) string {
	if sourceID, ok := inputSourceAliases[id]; ok {
		return sourceID
	}
	return id
}

func (api *inputSourceAPI) selectByID(id string) error {
	sources := api.createSourceList(nullRef, false)
	if sources == nullRef {
		return fmt.Errorf("could not enumerate enabled input sources")
	}
	defer api.release(sources)

	source, err := api.findByID(sources, id)
	if err != nil {
		return err
	}
	// Sources such as an input method that only hosts input modes are listed as
	// enabled but rejected by TISSelectInputSource with a bare paramErr.
	if capable := api.sourceProperty(source, api.selectCapableKey); capable != nullRef && !api.booleanValue(capable) {
		return fmt.Errorf("input source %q is not selectable", id)
	}
	if status := api.selectInputSource(source); status != osStatusOK {
		return fmt.Errorf("select %q: OSStatus %d", id, status)
	}
	return nil
}

type inputSourceAPI struct {
	idKey             uintptr
	selectCapableKey  uintptr
	createSourceList  func(uintptr, bool) uintptr
	sourceProperty    func(uintptr, uintptr) uintptr
	selectInputSource func(uintptr) int32
	stringFromUTF8    func(uintptr, string, uint32) uintptr
	arrayCount        func(uintptr) int
	arrayValue        func(uintptr, int) uintptr
	equal             func(uintptr, uintptr) bool
	booleanValue      func(uintptr) bool
	release           func(uintptr)
}

func (api *inputSourceAPI) findByID(sources uintptr, id string) (uintptr, error) {
	const utf8Encoding = 0x08000100
	want := api.stringFromUTF8(nullRef, id, utf8Encoding)
	if want == nullRef {
		return nullRef, fmt.Errorf("invalid UTF-8 input source ID")
	}
	defer api.release(want)

	for i := range api.arrayCount(sources) {
		source := api.arrayValue(sources, i)
		if sourceID := api.sourceProperty(source, api.idKey); sourceID != nullRef && api.equal(sourceID, want) {
			return source, nil
		}
	}
	return nullRef, fmt.Errorf("no enabled input source with ID %q", id)
}

func loadInputSourceAPI() (*inputSourceAPI, error) {
	const frameworks = "/System/Library/Frameworks/"
	carbon, err := purego.Dlopen(frameworks+"Carbon.framework/Carbon", purego.RTLD_NOW)
	if err != nil {
		return nil, err
	}
	cf, err := purego.Dlopen(frameworks+"CoreFoundation.framework/CoreFoundation", purego.RTLD_NOW)
	if err != nil {
		return nil, err
	}
	// Each exported variable contains the CFStringRef used as a property key.
	propertyKey := func(name string) (uintptr, error) {
		addr, err := purego.Dlsym(carbon, name)
		if err != nil {
			return nullRef, err
		}
		return *(*uintptr)(unsafe.Pointer(addr)), nil //nolint:govet // Dlsym returns the address of the framework global.
	}
	api := &inputSourceAPI{}
	if api.idKey, err = propertyKey("kTISPropertyInputSourceID"); err != nil {
		return nil, err
	}
	if api.selectCapableKey, err = propertyKey("kTISPropertyInputSourceIsSelectCapable"); err != nil {
		return nil, err
	}
	purego.RegisterLibFunc(&api.createSourceList, carbon, "TISCreateInputSourceList")
	purego.RegisterLibFunc(&api.sourceProperty, carbon, "TISGetInputSourceProperty")
	purego.RegisterLibFunc(&api.selectInputSource, carbon, "TISSelectInputSource")
	purego.RegisterLibFunc(&api.stringFromUTF8, cf, "CFStringCreateWithCString")
	purego.RegisterLibFunc(&api.arrayCount, cf, "CFArrayGetCount")
	purego.RegisterLibFunc(&api.arrayValue, cf, "CFArrayGetValueAtIndex")
	purego.RegisterLibFunc(&api.equal, cf, "CFEqual")
	purego.RegisterLibFunc(&api.booleanValue, cf, "CFBooleanGetValue")
	purego.RegisterLibFunc(&api.release, cf, "CFRelease")
	return api, nil
}
