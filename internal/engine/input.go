package engine

import (
	"errors"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/hostabi"

	"pinballillusions/internal/dos"
)

// SetAction holds or releases a control of a table, whatever key or button
// works it. In the menu the flippers choose between the table and its
// information: the macOS host sends them for the side arrows. Before it, in
// the credits, Shift and Ctrl are keys of the hidden greetings instead.
func (e *Engine) SetAction(action uint32, down bool) error {
	if action >= uint32(len(actionKeys)) {
		return errors.New("unknown action")
	}
	e.held[action] = down
	if down && !e.ended && e.m.Screen() == dos.Menu && e.m.Choosing() {
		switch action {
		case hostabi.Left:
			e.press(cursorLeft)
		case hostabi.Right:
			e.press(cursorRight)
		}
	}
	e.holdAction(action)
	return nil
}

// actionKeys are the game's keys for the actions.
var actionKeys = [...]uint8{hostabi.Left: keyLeft, hostabi.Right: keyRight, hostabi.Spring: keyEnter, hostabi.Tilt: keySpace}

// holdAction holds the action's key while the keyboard or the gamepad does.
func (e *Engine) holdAction(action uint32) {
	if !e.ended && e.m.Screen() == dos.Table {
		e.hold(actionKeys[action], e.held[action] || e.padHolds(action))
	}
}

func (e *Engine) hold(k uint8, down bool) {
	delete(e.pulses, k)
	e.setKey(k, down)
}

// setKey is every key that the game gets.
func (e *Engine) setKey(k uint8, down bool) {
	e.keep.add(input{Key: k, Down: down})
	e.m.Key(k, down)
}

// Key presses a DOS make code for a few frames. F10 opens the options, but not
// during a game, which it would end. Enter starts a game, and adds a player
// until the first ball is launched, as in Pinball Fantasies; the original has
// the number pad's for that, and launches with this one, which is left for the
// later balls.
func (e *Engine) Key(code uint8) {
	// The hosts send 127 for every key without a code of their own, the
	// flippers' Shift, Ctrl and Alt too. For the game that is a debugging
	// key: it puts the ball back at the start, then adds more balls, which
	// the game launches by itself.
	if e.ended || code > lastCode {
		return
	}
	// Caps Lock, Shift and Ctrl are only for the greetings, which the credits
	// wait for. On a table Shift would work a flipper a second time.
	switch code {
	case keyCapsLock, keyCtrl, keyLeft, keyRight:
		if e.m.Screen() != dos.Menu || e.m.Choosing() {
			return
		}
	}
	if e.hostKey(code) {
		return
	}
	table := e.m.Table()
	switch {
	case code == keyF10:
		if m := e.State().Mode; m < modePlaying && m != modeOptions {
			e.failed = e.launch(Start{Options: true}, e.now)
		}
	default:
		if code == keyEnter && table != 0 && e.m.Joining() {
			code = keyJoin
		}
		e.press(code)
	}
}

func (e *Engine) press(code uint8) {
	e.setKey(code, true)
	e.pulses[code] = pulse
}

func (e *Engine) Release() {}
