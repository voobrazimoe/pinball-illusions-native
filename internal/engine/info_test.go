package engine

import (
	"os"
	"testing"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/hostabi"

	"pinballillusions/internal/dos"
)

// TestInfo opens a table's information with the flippers' keys.
func TestInfo(t *testing.T) {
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
		for range frames {
			ns += int64(1e9) / 60
			if err := e.Advance(ns, nil); err != nil {
				t.Fatal(err)
			}
		}
	}
	const infoChosen = 0x18FB
	chosen := func() bool { return e.m.Heap()[infoChosen] == 1 }
	flip := func(action uint32) {
		e.SetAction(action, true)
		run(6)
		e.SetAction(action, false)
		run(6)
	}
	run(60)
	e.Key(keySpace)
	for n := 0; e.m.Screen() != dos.Menu && n < 1500; n++ {
		run(1)
	}
	e.Key(keySpace)
	run(400)
	if flip(hostabi.Right); !chosen() {
		t.Fatal("the right flipper does not choose the information")
	}
	if flip(hostabi.Left); chosen() {
		t.Fatal("the left flipper does not go back to the table")
	}
}
