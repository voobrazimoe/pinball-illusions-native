//go:build recomp

package engine

import (
	"os"
	"testing"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/hostabi"

	"pinballillusions/build/gen"
	"pinballillusions/internal/dos"
)

// TestHoldPlunger turns the option on and launches from every table: a short
// pull lets the ball fall back to the plunger, a full one is the original's
// launch.
func TestHoldPlunger(t *testing.T) {
	dir := os.Getenv("PI_GAME_DIR")
	if dir == "" {
		t.Skip("PI_GAME_DIR is not set")
	}
	state, ns := t.TempDir(), int64(0)
	prog := dos.Program{Bind: gen.BindProg, Modules: gen.Modules, Ported: true}
	var e *Engine
	run := func(frames int) {
		t.Helper()
		for range frames {
			ns = e.Next()
			if err := e.Advance(ns, nil); err != nil {
				t.Fatal(err)
			}
		}
	}
	load := func(from Start) {
		t.Helper()
		var err error
		if e, err = LoadCore(prog, dir, state, from, ns); err != nil {
			t.Fatal(err)
		}
	}
	load(Start{Options: true})
	run(20)
	if e.State().Mode != modeOptions || e.holdPlunger {
		t.Fatal("the options do not start with the original's plunger")
	}
	e.Key(keyP)
	run(20)
	e.Close()
	for table := 1; table <= TableCount; table++ {
		load(Start{Table: table})
		if !e.holdPlunger {
			t.Fatal("the option was not kept")
		}
		run(100)
		e.Key(keyF1)
		run(250)
		pull := func(frames int) {
			t.Helper()
			e.SetAction(hostabi.Spring, true)
			run(frames)
			if !e.m.Waiting() {
				t.Fatalf("table %d: the ball left before the release", table)
			}
			e.SetAction(hostabi.Spring, false)
			if run(20); e.m.Waiting() {
				t.Fatalf("table %d: no launch after %d frames", table, frames)
			}
		}
		pull(10)
		if run(400); !e.m.Waiting() {
			t.Fatalf("table %d: a short pull launched the ball for good", table)
		}
		pull(2 * fullPull)
		if e.m.Force != 0 {
			t.Fatalf("table %d: a full pull has its own force", table)
		}
		if run(200); e.m.State() != dos.StatePlay {
			t.Fatalf("table %d: state %d after a full pull", table, e.m.State())
		}
		e.Close()
	}
}
