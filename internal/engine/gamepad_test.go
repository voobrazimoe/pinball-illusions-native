package engine

import (
	"os"
	"testing"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/gamepad"

	"pinballillusions/internal/dos"
)

// TestGamepad goes with a gamepad alone from the intro to a table, plays,
// pauses, leaves for the menu and opens the options.
func TestGamepad(t *testing.T) {
	dir := os.Getenv("PI_GAME_DIR")
	if dir == "" {
		t.Skip("PI_GAME_DIR is not set")
	}
	ns := int64(0)
	e, err := LoadCore(dos.Program{}, dir, t.TempDir(), Start{}, ns)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	run := func(frames int) {
		t.Helper()
		for range frames {
			ns = e.Next()
			if err := e.Advance(ns, nil); err != nil {
				t.Fatal(err)
			}
		}
	}
	event := func(kind, a, b int) {
		t.Helper()
		if err := e.Gamepad(kind, a, b); err != nil {
			t.Fatal(err)
		}
	}
	press := func(button int) {
		event(padButton, button, 1)
		run(5)
		event(padButton, button, 0)
		run(15)
	}
	until := func(what string, ok func() bool) {
		t.Helper()
		for range 300 {
			if ok() {
				return
			}
			run(5)
		}
		t.Fatalf("no %s: %+v", what, e.State())
	}
	mode := func(m uint32) func() bool { return func() bool { return e.State().Mode == m } }
	state := func(s uint16) func() bool {
		return func() bool { return e.m.Screen() == dos.Table && e.m.State() == s }
	}
	down := func(key uint8) bool { return e.m.Heap()[0xD984+int(key)] != 0 }

	event(padConnect, 0, 0)
	if !e.State().Gamepad {
		t.Fatal("the gamepad is not connected")
	}
	run(60)
	press(gamepad.A)
	until("credits", func() bool { return e.m.Screen() == dos.Menu })
	press(gamepad.A)
	until("menu", mode(modeSelector))
	run(500)
	press(gamepad.Down)
	press(gamepad.A)
	until("table", mode(modeAttract))
	if e.State().Table != 1 {
		t.Fatalf("table %d, not the second", e.State().Table)
	}
	run(60)
	press(gamepad.A)
	until("serve", func() bool { return state(dos.StateServe)() && e.m.Waiting() })
	event(padAxis, 4, 9000)
	event(padButton, gamepad.LeftShoulder, 1)
	event(padAxis, 4, 0)
	if !down(keyLeft) {
		t.Fatal("the trigger lets go what the shoulder holds")
	}
	event(padButton, gamepad.LeftShoulder, 0)
	if down(keyLeft) {
		t.Fatal("the flipper stays up")
	}
	event(padButton, gamepad.X, 1)
	run(4)
	event(padButton, gamepad.X, 0)
	until("launch", state(dos.StatePlay))
	press(gamepad.Start)
	until("pause", mode(modePaused))
	press(gamepad.B)
	until("question", mode(modeQuestion))
	press(gamepad.B)
	until("pause again", func() bool { return e.m.Paused() && !e.m.Asking() })
	press(gamepad.Start)
	until("game", func() bool { return !e.m.Paused() })
	event(padButton, gamepad.RightShoulder, 1)
	event(padDisconnect, 0, 0)
	if down(keyRight) || e.State().Gamepad {
		t.Fatal("a gamepad that is gone holds the flipper")
	}
	event(padConnect, 0, 0)
	for range 40 { // Esc is not heard in every state of a game
		if e.m.Asking() {
			break
		}
		press(gamepad.Start)
		press(gamepad.Back)
	}
	until("question", e.m.Asking)
	press(gamepad.A)
	until("menu", mode(modeSelector))
	run(60)
	press(gamepad.Start)
	until("options", mode(modeOptions))
	press(gamepad.B)
	until("menu", mode(modeSelector))
}
