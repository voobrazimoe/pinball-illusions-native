package engine

import (
	"os"
	"testing"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/hostabi"

	"pinballillusions/internal/dos"
)

// TestTurn: the setting brings the whole table with it, gives the earlier
// view back, is kept, and can be taken back.
func TestTurn(t *testing.T) {
	e := &Engine{state: t.TempDir()}
	restart := func() {
		e = &Engine{state: e.state}
		if err := e.readSettings(); err != nil {
			t.Fatal(err)
		}
		e.SetTurnSupport(true)
	}
	check := func(turn hostabi.Turn, whole bool) {
		t.Helper()
		if hostabi.TurnOf(e) != turn || e.fullTable != whole {
			t.Fatalf("turn %d, whole table %t; not %d, %t", e.Turn(), e.fullTable, turn, whole)
		}
	}
	restart()
	check(hostabi.TurnNone, false)
	e.nextTurn()
	check(hostabi.TurnRight, true)
	e.nextTurn()
	check(hostabi.TurnLeft, true)
	restart()
	check(hostabi.TurnLeft, true)
	e.SetTurnSupport(false)
	check(hostabi.TurnNone, true)
	restart()
	e.nextTurn()
	check(hostabi.TurnNone, true)
	e.nextView()
	e.nextTurn()
	e.nextTurn()
	e.nextTurn()
	check(hostabi.TurnNone, false)
}

func TestTurnOption(t *testing.T) {
	dir := os.Getenv("PI_GAME_DIR")
	if dir == "" {
		t.Skip("PI_GAME_DIR is not set")
	}
	e, err := LoadCore(dos.Program{}, dir, t.TempDir(), Start{Options: true}, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	hostabi.SetTurnSupport(e, true)
	e.SetCRTSupport(true)
	if err := e.launch(Start{Options: true}, e.now); err != nil {
		t.Fatal(err)
	}
	run := func(frames int) {
		for range frames {
			if err := e.Advance(e.Next(), nil); err != nil {
				t.Fatal(err)
			}
		}
	}
	press := func(key uint8) {
		e.Key(key)
		run(12)
	}
	run(20)
	for range 20 { // past the settings to the last line
		press(cursorDown)
	}
	press(cursorUp)
	press(cursorUp)
	press(keyEnter)
	if e.Turn() != hostabi.TurnRight || !e.fullTable {
		t.Fatal("the options do not turn the picture")
	}
	savePicture(t, e, "options_turn")
	press(keyEsc)
	if e.Turn() != hostabi.TurnNone || e.fullTable {
		t.Fatal("Esc does not take the turn back")
	}
}
