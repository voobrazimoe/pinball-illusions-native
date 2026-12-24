package main

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

// report also shows the error: the release build has no console.
func report(err error) {
	fmt.Fprintln(os.Stderr, err)
	text, e := syscall.UTF16PtrFromString(err.Error())
	if e != nil {
		return
	}
	title, _ := syscall.UTF16PtrFromString("Pinball Illusions")
	const iconError = 0x10
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0,
		uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), iconError)
}
