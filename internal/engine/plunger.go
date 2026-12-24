package engine

import (
	"fmt"
	"os"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/settings"

	"pinballillusions/internal/dos"
)

// The original launches every ball with the same speed. With plunger=hold in
// settings.ini the speed grows while the control is held, as in Pinball
// Fantasies, and the ball leaves on release.
const plungerKey = "plunger"

const (
	fullPull = 50 // frames to the full speed
	minForce = 0x200
	// maxForce is the least launching speed that acts like the original's:
	// the game limits the ball's speed.
	maxForce = 0x1100
)

// The options screen gets a line for it where the original's is blank.
const (
	optionsRow, optionsLeft, optionsRight = 15, 25, 57

	keyP = 0x19
)

// spring is SetAction for the plunger.
func (e *Engine) spring(down bool) {
	if !e.holdPlunger {
		e.hold(keyEnter, down)
		return
	}
	if down {
		switch e.m.State() {
		case dos.StatePlay, dos.StateServe, dos.StateLost:
			e.pulled, e.pull = true, 0
		default:
			e.hold(keyEnter, true)
		}
		return
	}
	if !e.pulled {
		e.hold(keyEnter, false)
		return
	}
	e.pulled = false
	if e.pull == 0 || !e.m.Waiting() {
		return
	}
	if e.pull < fullPull {
		e.m.Force = uint16(minForce + (maxForce-minForce)*e.pull/fullPull)
	}
	e.Key(keyEnter)
}

// pullPlunger counts the frames that a ball waits at the pulled plunger.
func (e *Engine) pullPlunger() {
	switch {
	case !e.pulled:
	case e.m.Screen() != dos.Table:
		e.pulled = false
	case e.m.Waiting():
		e.pull = min(e.pull+1, fullPull)
	default:
		e.pull = 0
	}
}

func (e *Engine) togglePlunger() {
	e.holdPlunger = !e.holdPlunger
	if e.state == "" {
		return
	}
	value := "fixed"
	if e.holdPlunger {
		value = "hold"
	}
	if err := settings.SetText(e.state, [2]string{plungerKey, value}); err != nil {
		fmt.Fprintln(os.Stderr, "Could not save settings.ini:", err)
	}
}

// plungerOption writes the plunger's line on the options screen.
func (e *Engine) plungerOption() {
	value := "FIXED"
	if e.holdPlunger {
		value = "HOLD"
	}
	const width = optionsRight - optionsLeft
	line := fmt.Sprintf("%-*s%s", width-len(value), "PLUNGER (PRESS P)", value)
	e.m.VGA.Print(optionsRow, optionsLeft, line)
}
