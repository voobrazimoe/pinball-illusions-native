package engine

import (
	"errors"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/hostabi"
)

// SetAction holds or releases a control, whatever key or button works it.
func (e *Engine) SetAction(action uint32, down bool) error {
	keys := map[uint32]uint8{hostabi.Left: keyLeft, hostabi.Right: keyRight,
		hostabi.Spring: keyEnter, hostabi.Tilt: keySpace}
	k, ok := keys[action]
	if !ok {
		return errors.New("unknown action")
	}
	if !e.ended {
		delete(e.pulses, k)
		e.m.Key(k, down)
	}
	return nil
}

// Key presses a DOS make code for a few frames; Tab goes to the next table,
// F9 changes between the CD's music and the modules.
func (e *Engine) Key(code uint8) {
	switch {
	case code == keyTab:
		if err := e.setTable(e.table%TableCount+1, e.now); err != nil {
			e.failed = err
		}
	case code == keyF9:
		e.useCD = !e.useCD
		e.audio.SetCD(e.useCD)
	case !e.ended:
		e.m.Key(code, true)
		e.pulses[code] = pulse
	}
}

// Gamepad: shoulders and triggers are the flippers, A or Down the plunger,
// B or Y a nudge, Start the first player's game, Back Esc.
func (e *Engine) Gamepad(kind, a, b int) error {
	const button, trigger = 0, 1
	switch kind {
	case trigger:
		action := hostabi.Left
		if a == 5 {
			action = hostabi.Right
		}
		return e.SetAction(action, b > 8000)
	case button:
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
