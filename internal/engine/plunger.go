package engine

import "pinballillusions/internal/dos"

// The original launches every ball with the same speed as soon as the key goes
// down, and so does the mouse button. There is nothing to pull.

func (e *Engine) PlungerDelta(int32)  {}
func (e *Engine) PlungerTarget(int32) {}

// PlungerFire is the mouse button.
func (e *Engine) PlungerFire() {
	if e.mousePlunger() {
		e.press(keyEnter)
	}
}

// mousePlunger tells whether a ball waits for the player to launch it. That is
// not only before a ball's first launch: when a lock holds the one in play,
// the next comes to the plunger while the game goes on.
func (e *Engine) mousePlunger() bool {
	if e.ended || e.m.Screen() != dos.Table || e.m.Paused() || e.m.Asking() {
		return false
	}
	switch e.m.State() {
	case dos.StateServe, dos.StateAgain, dos.StatePlay, dos.StateLost:
		return e.m.Waiting()
	}
	return false
}
