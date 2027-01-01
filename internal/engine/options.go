package engine

import (
	"strings"

	"pinballillusions/internal/port"
)

// optionRows are the port's settings on the options screen. Each can change
// elsewhere with a key too, but for the place of the display.
func (e *Engine) optionRows() []port.Setting {
	pick := func(on *bool, yes, no string) func() string {
		return func() string {
			if *on {
				return yes
			}
			return no
		}
	}
	top, wholeBottom := e.matrixTop, e.wholeBottom
	rows := []port.Setting{
		{Name: "VIEW", Value: pick(&e.fullTable, "WHOLE TABLE", "SCROLLING TABLE"), Next: e.nextView},
		{Name: "MATRIX", Value: func() string { return strings.ToUpper(e.matrix()) }, Next: e.nextMatrix,
			Undo: func() { e.setMatrix(top, wholeBottom) }},
		{Name: "MUSIC", Value: func() string { return e.music.Notice() }, Next: e.nextMusic},
	}
	tracks := port.Setting{Name: "TRACKS", Value: pick(&e.useCD, "CD", "MODULES"), Next: e.nextTracks}
	if !e.audio.HasCD() {
		tracks.Value = func() string { return "MODULES (NO CD FILES)" }
		tracks.Next = func() {}
	}
	rows = append(rows, tracks,
		port.Setting{Name: "HEADPHONES", Value: pick(&e.headphones.On, "ON", "OFF"), Next: e.nextHeadphones})
	if e.crtSupported {
		rows = append(rows, port.Setting{Name: "CRT", Next: e.nextCRT,
			Value: func() string { return strings.ToUpper(crtNames[e.crt]) }})
	}
	if e.turnSupported {
		turn, whole := e.turn, e.fullTable
		rows = append(rows, port.Setting{Name: "ROTATE", Next: e.nextTurn,
			Value: func() string { return e.turn.Label() },
			Undo:  func() { e.setTurn(turn, whole) }})
	}
	return rows
}
