package engine

import (
	"errors"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/hostabi"

	"pinballillusions/internal/dos"
)

// SetAction holds or releases a control of a table, whatever key or button
// works it. Elsewhere the hosts' keys arrive through Key.
func (e *Engine) SetAction(action uint32, down bool) error {
	keys := map[uint32]uint8{hostabi.Left: keyLeft, hostabi.Right: keyRight,
		hostabi.Spring: keyEnter, hostabi.Tilt: keySpace}
	k, ok := keys[action]
	if !ok {
		return errors.New("unknown action")
	}
	if e.ended || e.m.Screen() != dos.Table {
		return nil
	}
	if action == hostabi.Spring {
		e.spring(down)
	} else {
		e.hold(k, down)
	}
	return nil
}

func (e *Engine) hold(k uint8, down bool) {
	delete(e.pulses, k)
	e.m.Key(k, down)
}

// Key presses a DOS make code for a few frames. On a table, Tab goes to the
// next one. F9 changes between the CD's music and the modules. F10 opens the
// options, but not during a game, which it would end; there, P changes how the
// plunger works.
func (e *Engine) Key(code uint8) {
	// The hosts send 127 for every key without a code of their own, the
	// flippers' Shift, Ctrl and Alt too. For the game that is a debugging
	// key: it puts the ball back at the start, then adds more balls, which
	// the game launches by itself.
	if e.ended || code > lastCode {
		return
	}
	table := e.m.Table()
	switch {
	case code == keyTab && table != 0:
		e.failed = e.launch(Start{Table: table%TableCount + 1}, e.now)
	case code == keyF9:
		e.toggleCD()
	case code == keyP && e.m.Screen() == dos.Options:
		e.togglePlunger()
	case code == keyF10:
		if m := e.State().Mode; m != modePlaying && m != modeOptions {
			e.failed = e.launch(Start{Options: true}, e.now)
		}
	default:
		e.m.Key(code, true)
		e.pulses[code] = pulse
	}
}

// Gamepad: on a table, shoulders and triggers are the flippers, A or Down the
// plunger, B or Y a nudge, Start the first player's game. In the menu and the
// options the cross moves, A and Start choose. Back is Esc.
func (e *Engine) Gamepad(kind, a, b int) error {
	const button, trigger = 0, 1
	if e.ended || kind != button && kind != trigger {
		return nil
	}
	if e.m.Screen() != dos.Table {
		keys := map[int]uint8{0: keyEnter, 6: keyEnter, 1: keyEsc, 4: keyEsc,
			11: cursorUp, 12: cursorDown, 13: cursorLeft, 14: cursorRight}
		if k, ok := keys[a]; ok && kind == button && b != 0 {
			if k == keyEnter && e.m.Screen() == dos.Intro {
				k = keySpace
			}
			e.Key(k)
		}
		return nil
	}
	if kind == trigger {
		action := hostabi.Left
		if a == 5 {
			action = hostabi.Right
		}
		return e.SetAction(action, b > 8000)
	}
	switch a {
	case 0, 12:
		return e.SetAction(hostabi.Spring, b != 0)
	case 1, 3:
		return e.SetAction(hostabi.Tilt, b != 0)
	case 9, 13, 15:
		return e.SetAction(hostabi.Left, b != 0)
	case 10, 14, 16:
		return e.SetAction(hostabi.Right, b != 0)
	case 6:
		if b != 0 {
			e.Key(keyF1)
		}
	case 4:
		if b != 0 {
			e.Key(keyEsc)
		}
	}
	return nil
}

// The mouse, the full-table view and the CRT are not there yet.
func (e *Engine) Release()             {}
func (e *Engine) PlungerDelta(int32)   {}
func (e *Engine) PlungerTarget(int32)  {}
func (e *Engine) PlungerFire()         {}
func (e *Engine) SetCRTSupport(bool)   {}
func (e *Engine) SetPresentation(bool) {}
