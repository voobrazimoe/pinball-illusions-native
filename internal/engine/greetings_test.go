package engine

import (
	"os"
	"testing"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/hostabi"

	"pinballillusions/internal/dos"
)

// Tab, Caps Lock, Shift and Ctrl in the credits open the hidden greetings, sent
// as the hosts send them: Shift and Ctrl are also the left flipper.
func TestGreetings(t *testing.T) {
	dir := os.Getenv("PI_GAME_DIR")
	if dir == "" {
		t.Skip("PI_GAME_DIR is not set")
	}
	for name, overlap := range map[string]bool{"one by one": false, "Shift held": true} {
		t.Run(name, func(t *testing.T) {
			e, err := LoadCore(dos.Program{}, dir, t.TempDir(), Start{}, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer e.Close()
			run := func(frames int) {
				t.Helper()
				for range frames {
					if err := e.Advance(e.Next(), nil); err != nil {
						t.Fatal(err)
					}
				}
				if e.Err() != nil {
					t.Fatal(e.Err())
				}
			}
			until := func(what string, ok func() bool) {
				t.Helper()
				for range 200 {
					if run(5); ok() {
						return
					}
				}
				t.Fatal("not at ", what)
			}
			run(60)
			e.Key(keySpace)
			until("the credits", func() bool { return e.m.Screen() == dos.Menu })
			run(200)

			left := func(down bool) {
				if err := e.SetAction(hostabi.Left, down); err != nil {
					t.Fatal(err)
				}
				run(3)
			}
			e.Key(0x0F)
			run(3)
			e.Key(keyCapsLock)
			run(3)
			e.Key(keyLeft)
			left(true)
			if !overlap {
				left(false)
			}
			e.Key(keyCtrl)
			left(true)
			left(false)
			run(900)
			savePicture(t, e, "greetings")
			e.Key(keySpace) // leaves the credits, but not the greetings
			run(300)
			if e.m.Choosing() {
				t.Fatal("the menu without Esc")
			}
			e.Key(keyEsc)
			until("the menu", e.m.Choosing)
			savePicture(t, e, "after_greetings")
			left(true)
			left(false)
			e.Key(keyEnter)
			until("a table", func() bool { return e.m.Screen() == dos.Table })
			run(60)
			for _, k := range []uint8{keyCapsLock, keyLeft, keyRight, keyCtrl} {
				if e.Key(k); len(e.pulses) != 0 {
					t.Errorf("%#x is pressed on the table", k)
				}
			}
		})
	}
}
