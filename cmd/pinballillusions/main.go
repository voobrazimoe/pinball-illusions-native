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

	"pinballillusions/build/gen"
	"pinballillusions/internal/dos"
	"pinballillusions/internal/engine"
)

func run() error {
	game := flag.String("game", "", "folder of the unpacked game (default: game beside the program)")
	table := flag.Int("table", 1, "table to start with, 1 to 4")
	music := flag.String("music", "cd", "cd: CD tracks where the CD version plays them; mod: only the modules (F9 changes it)")
	duration := flag.Duration("duration", 0, "close after this long (smoke tests)")
	flag.Parse()
	if *music != "cd" && *music != "mod" {
		return fmt.Errorf("-music is cd or mod, not %q", *music)
	}
	if *game == "" {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		*game = filepath.Join(filepath.Dir(exe), "game")
	}
	start := time.Now()
	clock := func() int64 { return int64(time.Since(start)) }
	core, err := engine.Load(dos.Program{Bind: gen.BindProg, Modules: gen.Modules}, *game, *table, *music == "cd", clock())
	if err != nil {
		return err
	}
	desktop.Title = "Pinball Illusions"
	desktop.TabKey = 0x0F // Tab: next table
	if err := desktop.Run(core, core.Frame(), desktop.Options{Clock: clock, Duration: *duration}); err != nil {
		return err
	}
	return core.Err()
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "Pinball Illusions:", err)
		os.Exit(1)
	}
}
