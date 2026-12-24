//go:build recomp && (linux || windows)

// Command pinballillusions is the Windows and Linux app: the shared trilogy
// desktop host around the Illusions engine. This is a development build: it
// holds the translated program and is not for release.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/desktop"
	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/settings"
	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/storage"

	"pinballillusions/build/gen"
	"pinballillusions/internal/dos"
	"pinballillusions/internal/engine"
)

// app names the game's folder in the user's configuration folder.
var app = storage.App{Folder: "pinballillusions", WindowsFolder: "PinballIllusions"}

func run() error {
	game := flag.String("game", "", "folder of the unpacked game (default: game beside the program)")
	configDir := flag.String("config-dir", "", "folder for settings and high scores (default: userdata beside the program)")
	table := flag.Int("table", 0, "table to start with, 1 to 4; 0 is the intro and the menu")
	duration := flag.Duration("duration", 0, "close after this long (smoke tests)")
	flag.Parse()
	if *game == "" {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		*game = filepath.Join(filepath.Dir(exe), "game")
	}
	dir, err := app.StateDirectory(*configDir)
	if err != nil {
		return err
	}
	if err := storage.CheckSeparate(*game, dir); err != nil {
		return err
	}
	start := time.Now()
	clock := func() int64 { return int64(time.Since(start)) }
	prog := dos.Program{Bind: gen.BindProg, Modules: gen.Modules, Ported: os.Getenv("PI_PORT") != "translated"}
	core, err := engine.LoadCore(prog, *game, dir,
		engine.Start{Table: *table}, clock())
	if err != nil {
		return err
	}
	desktop.Title = "Pinball Illusions"
	desktop.TabKey = 0x0F // for the menu's hidden greetings
	desktop.LogicalSize = engine.Shape
	o := desktop.Options{Clock: clock, Duration: *duration}
	o.LoadFullscreen = func() (bool, error) { return settings.LoadFullscreen(dir) }
	o.SaveFullscreen = func(on bool) error { return settings.SaveFullscreen(dir, on) }
	if a, err := desktop.OpenAudio(); err != nil {
		fmt.Fprintln(os.Stderr, "Audio output unavailable:", err)
	} else {
		defer a.Close()
		o.Audio = a
	}
	if err := desktop.Run(core, core.Frame(), o); err != nil {
		return err
	}
	return core.Err()
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "Pinball Illusions:", err)
		if exe, e := os.Executable(); e == nil { // Windows shows no console
			os.WriteFile(filepath.Join(filepath.Dir(exe), "error.txt"), []byte(err.Error()+"\r\n"), 0o644)
		}
		os.Exit(1)
	}
}
