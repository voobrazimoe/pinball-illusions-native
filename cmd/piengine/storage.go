package main

import "C"

import (
	"errors"
	"path/filepath"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/settings"

	"pinballillusions/internal/install"
)

// What the macOS app's storage.m needs. An error is a message that the caller
// frees, or NULL.

// pi_import imports the game in chosen as the folder to.
//
//export pi_import
func pi_import(chosen, to *C.char) *C.char {
	return message(install.Import(C.GoString(chosen), C.GoString(to)))
}

//export pi_game_ready
func pi_game_ready(dir *C.char) C.int {
	if install.Complete(C.GoString(dir)) {
		return 1
	}
	return 0
}

// pi_launcher_prepare readies a start from RecompLauncher: the game in source
// is imported below state once. The caller frees data, the game's folder.
//
//export pi_launcher_prepare
func pi_launcher_prepare(source, state *C.char, data **C.char) *C.char {
	from, dir := C.GoString(source), filepath.Join(C.GoString(state), "Data")
	switch {
	case install.Complete(from):
		dir = from
	case from != "":
		if err := install.Import(from, dir); err != nil {
			return message(err)
		}
	case !install.Complete(dir):
		return message(errors.New("choose your Pinball Illusions in RecompLauncher"))
	}
	*data = C.CString(dir)
	return nil
}

func message(err error) *C.char {
	if err == nil {
		return nil
	}
	return C.CString(err.Error())
}

// pi_launcher_fullscreen is 1 or 0 from settings.ini, or -1 on an error.
//
//export pi_launcher_fullscreen
func pi_launcher_fullscreen(state *C.char) C.int {
	on, err := settings.LoadLauncherFullscreen(C.GoString(state))
	switch {
	case err != nil:
		return -1
	case on:
		return 1
	}
	return 0
}

//export pi_launcher_save_fullscreen
func pi_launcher_save_fullscreen(state *C.char, on C.int) C.int {
	if settings.SaveLauncherFullscreen(C.GoString(state), on != 0) != nil {
		return 0
	}
	return 1
}
