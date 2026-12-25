// Package port is Pinball Illusions for a program that plays more than one
// game of the trilogy: finding and importing the original files, and the
// running game as a hostabi.Core. The single game's apps do not use it.
package port

import (
	"image"
	"os"
	"path/filepath"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/hostabi"

	"pinballillusions/internal/dos"
	"pinballillusions/internal/engine"
	"pinballillusions/internal/install"
	game "pinballillusions/internal/port"
)

// Edition is the only edition's name in Found and as a folder.
const Edition = "Data"

// Found names the edition whose files lie in the last folder of trail, or "".
func Found(trail []string) string {
	if new(install.Source).Has(trail[len(trail)-1]) {
		return Edition
	}
	return ""
}

// Copy imports the edition that Found named into the empty folder stage. The
// CD's music lies beside the program or above it on the trail, as in a GOG
// installation; the nearest folder that has any counts.
func Copy(trail []string, stage string) error {
	s := &install.Source{}
	for _, dir := range trail {
		s.Has(dir)
	}
	return s.Copy(trail[len(trail)-1], stage)
}

// Check says what keeps an imported folder from being played.
func Check(dir string) error { return install.Check(dir) }

// Ready is a quick Check, for each start.
func Ready(dir string) bool { return install.Complete(dir) }

// Explain says what a folder without the game lacks.
func Explain(dir string) error { return new(install.Source).Check(dir) }

// Load starts the game in data on host clock ns and keeps what it writes in
// state.
func Load(data, state string, ns int64) (hostabi.Core, error) {
	return engine.LoadCore(dos.Program{}, data, state, engine.Start{}, ns)
}

// Shape is the size, in square pixels, that a frame is shown in.
func Shape(frame image.Point) image.Point { return engine.Shape(frame) }

// Logo is the title picture of the game in data, with the places of the
// game's name and of plain ground in it. The picture fills a 4:3 screen.
func Logo(data string) (picture *image.RGBA, logo, ground image.Rectangle, err error) {
	picture, err = game.TitlePicture(data)
	return picture, image.Rect(16, 46, 310, 208), image.Rect(0, 0, 300, 44), err
}

// Suspended tells whether the last program with state was ended by the system
// during a game, which the next Load then restores.
func Suspended(state, _ string) bool {
	_, err := os.Stat(filepath.Join(state, engine.SuspendedGame))
	return err == nil
}
