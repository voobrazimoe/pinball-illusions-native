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

func (e *Engine) mousePlunger() bool {
	return !e.ended && e.m.Screen() == dos.Table && e.m.State() == dos.StateServe && e.m.Waiting()
}
