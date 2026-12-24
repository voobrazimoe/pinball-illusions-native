//go:build recomp

package engine

import (
	"bytes"
	"os"
	"testing"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/hostabi"

	"pinballillusions/build/gen"
	"pinballillusions/internal/dos"
)

// TestLatency checks that the flippers move in the very next picture after
// their keys: the same game with and without them. On most tables the left one
// starts a frame later, as in the original.
func TestLatency(t *testing.T) {
	dir := os.Getenv("PI_GAME_DIR")
	if dir == "" {
		t.Skip("PI_GAME_DIR is not set")
	}
	next := func(table int, flip bool) []byte {
		e, err := Load(dos.Program{Bind: gen.BindProg, Modules: gen.Modules, Ported: true}, dir, Start{Table: table}, false, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer e.Close()
		run := func(frames int) {
			for range frames {
				if err := e.Advance(e.Next(), nil); err != nil {
					t.Fatal(err)
				}
			}
		}
		run(100)
		e.Key(keyF1)
		run(260)
		for _, a := range []uint32{hostabi.Left, hostabi.Right} {
			if err := e.SetAction(a, flip); err != nil {
				t.Fatal(err)
			}
		}
		run(1)
		return bytes.Clone(e.Frame().Pix)
	}
	for table := 1; table <= TableCount; table++ {
		if bytes.Equal(next(table, false), next(table, true)) {
			t.Errorf("table %d: no flipper moves in the next picture", table)
		}
	}
}
