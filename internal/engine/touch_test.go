package engine

import (
	"os"
	"testing"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/hostabi"

	"pinballillusions/internal/dos"
)

// TestTouch goes from the intro through a game with what the Android host
// sends for its buttons and fingers, on an upright screen.
func TestTouch(t *testing.T) {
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
	e.SetPresentation(true)
	run := func(frames int) {
		for range frames {
			ns += int64(1e9) / 60
			if err := e.Advance(ns, func([]byte) error { return nil }); err != nil {
				t.Fatal(err)
			}
		}
	}
	until := func(mode uint32) {
		t.Helper()
		for range 400 {
			if run(5); e.State().Mode == mode {
				return
			}
		}
		t.Fatalf("mode %d, not %d", e.State().Mode, mode)
	}
	tap := func(code uint8) { e.Key(code); run(pulse + 4) }

	run(60)
	tap(keySpace) // Tap to continue: the intro, then the credits
	for range 300 {
		if run(5); e.m.Screen() == dos.Menu {
			break
		}
	}
	tap(keySpace)
	until(modeSelector)
	run(60)
	tap(keyF1 + 2)
	until(modeAttract)
	if s := e.State(); s.Table != 2 {
		t.Fatalf("table %d, not the third", s.Table)
	}
	if f := e.Frame().Rect; f.Dy() < 550 {
		t.Fatalf("the upright screen shows %v, not the whole table", f)
	}
	run(60)
	tap(keyF1 + 1) // two players
	for range 400 {
		if run(1); e.State().MouseActive {
			break
		}
	}
	if !e.State().MouseActive {
		t.Fatal("no ball to launch")
	}
	e.PlungerTarget(20)
	run(5)
	if !e.State().MouseActive {
		t.Fatal("pulling launches the ball")
	}
	e.PlungerFire()
	for range 400 {
		if run(1); e.m.State() == dos.StatePlay {
			break
		}
	}
	if e.m.State() != dos.StatePlay {
		t.Fatal("letting go does not launch the ball")
	}
	e.SetAction(hostabi.Left, true)
	run(3)
	e.SetAction(hostabi.Left, false)
	tap(0x19) // Pause
	until(modePaused)
	tap(keyEnter) // Resume
	until(modePlaying)
	tap(0x19)
	until(modePaused)
	tap(keyEsc) // Exit table
	until(modeQuestion)
	tap(keyY)
	for range 300 {
		if run(5); e.m.Screen() == dos.Menu {
			return
		}
	}
	t.Fatal("Yes does not leave the table")
}
