package engine

import (
	"errors"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/gamepad"
	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/hostabi"

	"pinballillusions/internal/dos"
)

// pad is the gamepad. Its layout is that of Pinball Fantasies; the cross also
// plays, and Start begins a game.
type pad struct {
	connected bool
	buttons   [17]bool
	holds     [17]uint32 // the action that each button holds, plus 1
}

// Triggers count as buttons after the others.
const (
	leftTrigger  = gamepad.Right + 1
	rightTrigger = gamepad.Right + 2

	triggerOn  = 8000
	triggerOff = 5000
)

// Kinds of the hosts' gamepad events.
const (
	padButton = iota
	padAxis
	padConnect // with the buttons that are down
	padDisconnect
	padFamily // of the controller, and
	padGlyph  // what is written on it: for hints, which there are none of
)

// Gamepad takes an event of the hosts' standard gamepad.
func (e *Engine) Gamepad(kind, a, b int) error {
	p := &e.pad
	switch kind {
	case padButton:
		if a < 0 || a >= len(p.buttons) {
			return errors.New("unknown gamepad button")
		}
		p.connected = true
		e.padButton(a, b != 0)
	case padAxis:
		if a != 4 && a != 5 {
			return errors.New("unknown gamepad axis")
		}
		p.connected = true
		button := leftTrigger + a - 4
		switch {
		case b >= triggerOn:
			e.padButton(button, true)
		case b <= triggerOff:
			e.padButton(button, false)
		}
	case padConnect, padDisconnect:
		e.releasePad()
		*p = pad{connected: kind == padConnect}
		for i := range p.buttons {
			p.buttons[i] = kind == padConnect && a&(1<<i) != 0
		}
	case padFamily, padGlyph:
	default:
		return errors.New("unknown gamepad event")
	}
	return nil
}

func (e *Engine) padButton(button int, down bool) {
	p := &e.pad
	if p.buttons[button] == down {
		return
	}
	p.buttons[button] = down
	if !down {
		if hold := p.holds[button]; hold != 0 {
			p.holds[button] = 0
			e.holdAction(hold - 1)
		}
		return
	}
	if e.ended || e.suspended {
		return
	}
	action, key := e.padMeans(button)
	switch {
	case key != 0:
		e.Key(key)
	case action != 0:
		p.holds[button] = action
		e.holdAction(action - 1)
	}
}

// padMeans gives what a button does on the screen that shows: an action to
// hold, plus 1, or a key to press.
func (e *Engine) padMeans(button int) (action uint32, key uint8) {
	const keyP, keyY, keyN = 0x19, 0x15, 0x31
	var keys map[int]uint8
	switch screen := e.m.Screen(); {
	case screen == dos.Intro:
		keys = map[int]uint8{gamepad.A: keySpace, gamepad.Start: keySpace}
	case screen == dos.Options:
		keys = map[int]uint8{gamepad.Up: cursorUp, gamepad.Down: cursorDown, gamepad.A: keyEnter, gamepad.Start: keyEnter,
			gamepad.B: keyEsc, gamepad.Back: keyEsc}
	case screen == dos.Menu:
		keys = map[int]uint8{gamepad.Up: cursorUp, gamepad.Down: cursorDown, gamepad.Left: cursorLeft, gamepad.Right: cursorRight,
			gamepad.A: keyEnter, gamepad.Start: keyF10, gamepad.Back: keyEsc}
	case e.m.Asking():
		keys = map[int]uint8{gamepad.A: keyY, gamepad.B: keyN, gamepad.Back: keyN}
	case e.m.Paused():
		keys = map[int]uint8{gamepad.A: keySpace, gamepad.Start: keySpace, gamepad.B: keyEsc, gamepad.Back: keyEsc}
	case e.m.State() == dos.StateAttract:
		keys = map[int]uint8{gamepad.A: keyF1, gamepad.Start: keyF1, gamepad.X: keyEnter, gamepad.B: keyEsc, gamepad.Back: keyEsc}
	case e.m.State() == dos.StateName:
		keys = map[int]uint8{gamepad.A: keyEnter, gamepad.Start: keyEnter}
	default:
		switch button {
		case gamepad.LeftShoulder, leftTrigger, gamepad.Left:
			return hostabi.Left + 1, 0
		case gamepad.RightShoulder, rightTrigger, gamepad.Right:
			return hostabi.Right + 1, 0
		case gamepad.X, gamepad.Down:
			return hostabi.Spring + 1, 0
		case gamepad.Y, gamepad.B:
			return hostabi.Tilt + 1, 0
		}
		keys = map[int]uint8{gamepad.A: keyEnter, gamepad.Start: keyP, gamepad.Back: keyEsc}
	}
	return 0, keys[button]
}

// releasePad lets go of all that the gamepad holds.
func (e *Engine) releasePad() {
	holds := e.pad.holds
	e.pad.holds = [17]uint32{}
	for _, action := range holds {
		if action != 0 {
			e.holdAction(action - 1)
		}
	}
}

// padHolds tells whether a button of the gamepad holds the action.
func (e *Engine) padHolds(action uint32) bool {
	for _, a := range e.pad.holds {
		if a == action+1 {
			return true
		}
	}
	return false
}
