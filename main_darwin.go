package main

import "runtime"

func init() {
	// Text Input Source Services needs the process's main thread.
	runtime.LockOSThread()
}
