package port

import "pinballillusions/internal/archive"

// Archive is what of the game is not in the program's memory.
func (g *Game) Archive(a *archive.Archive) {
	a.Flag(&g.Paused, &g.Asking)
	if a.Reading() {
		g.ballDots = [4][]dot{}
	}
}
