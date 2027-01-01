//go:build linux || windows

// Command pinballillusions is the Windows and Linux app: the shared trilogy
// desktop host around the Illusions engine.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/desktop"
	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/launch"
	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/settings"
	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/storage"

	"pinballillusions/internal/dos"
	"pinballillusions/internal/engine"
	"pinballillusions/internal/install"
)

// app names the game's folder in the user's configuration folder.
var app = storage.App{Folder: "pinballillusions", WindowsFolder: "PinballIllusions"}

// importDialog is the first start without the game, as in the other two ports.
func importDialog() launch.Game {
	source := &install.Source{}
	return launch.Game{
		Title: "Pinball Illusions",
		Text: "Pinball Illusions needs the original files.\n\n" +
			"Choose the game's DOS or CD folder, a CD image,\n" +
			"a GOG installation, the GOG installer or\n" +
			"the images of the Amiga version's disks\n" +
			"(the file or the folder it is in).\n" +
			"The originals stay unchanged.",
		PickTitle: "Choose the Pinball Illusions folder, a GOG installation or the GOG installer",
		Has:       source.Has,
		Copy:      source.Copy,
		Validate:  source.Check,
	}
}

// gameDir finds the game: in what the player or RecompLauncher named, beside
// the program (also in a folder "game" there), as an earlier import in state,
// or through the import dialog.
func gameDir(named, state string) (string, error) {
	imported := filepath.Join(state, "Data")
	if named != "" {
		dir, err := filepath.Abs(named)
		if err != nil {
			return "", err
		}
		if install.Complete(dir) {
			return dir, nil
		}
		if err := install.Import(dir, imported); err != nil {
			return "", fmt.Errorf("%s: %w", named, err)
		}
		return imported, nil
	}
	places := []string{imported}
	if root, err := storage.PortableRoot(); err == nil {
		places = []string{root, filepath.Join(root, "game"), imported}
	}
	for _, dir := range places {
		if install.Complete(dir) {
			return dir, nil
		}
	}
	dir, _, err := launch.Choose(importDialog(), imported)
	return dir, err
}

func run() error {
	named := flag.String("data-dir", "", "folder with the game (DOS, CD, GOG or imported), a CD image or the GOG installer")
	game := flag.String("game", "", "same as -data-dir")
	configDir := flag.String("config-dir", "", "folder for settings, high scores and the imported game (default: userdata beside the program)")
	table := flag.Int("table", 0, "table to start with, 1 to 4; 0 is the intro and the menu")
	duration := flag.Duration("duration", 0, "close after this long (smoke tests)")
	flag.Parse()
	if *named == "" {
		*named = *game
	}
	state, err := app.StateDirectory(*configDir)
	if err != nil {
		return err
	}
	data, err := gameDir(*named, state)
	if errors.Is(err, launch.ErrQuit) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := storage.CheckSeparate(data, state); err != nil {
		return err
	}
	start := time.Now()
	clock := func() int64 { return int64(time.Since(start)) }
	core, err := engine.LoadCore(dos.Program{}, data, state, engine.Start{Table: *table}, clock())
	if err != nil {
		return err
	}
	desktop.Title = "Pinball Illusions"
	desktop.TabKey = 0x0F       // for the menu's hidden greetings
	desktop.ModifierKeys = true // for the greetings too
	desktop.SideArrows = true   // for the menu
	desktop.LogicalSize = engine.Shape
	o := desktop.Options{Clock: clock, Duration: *duration}
	load, save := settings.LoadFullscreen, settings.SaveFullscreen
	if storage.Launched() {
		load, save = settings.LoadLauncherFullscreen, settings.SaveLauncherFullscreen
	}
	o.LoadFullscreen = func() (bool, error) { return load(state) }
	o.SaveFullscreen = func(on bool) error { return save(state, on) }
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
		report(err)
		os.Exit(1)
	}
}
