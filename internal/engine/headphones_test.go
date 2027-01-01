package engine

import (
	"bytes"
	"os"
	"testing"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/settings"

	"pinballillusions/internal/dos"
)

// The setting is kept, changes the sound at once, and Esc takes it back.
func TestHeadphones(t *testing.T) {
	dir := os.Getenv("PI_GAME_DIR")
	if dir == "" {
		t.Skip("PI_GAME_DIR is not set")
	}
	state := t.TempDir()
	load := func(from Start) *Engine {
		e, err := LoadCore(dos.Program{}, dir, state, from, 0)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { e.Close() })
		return e
	}
	run := func(e *Engine, frames int) (pcm []byte) {
		for range frames {
			if err := e.Advance(e.Next(), func(b []byte) error { pcm = append(pcm, b...); return nil }); err != nil {
				t.Fatal(err)
			}
		}
		return pcm
	}
	e := load(Start{Options: true})
	press := func(key uint8) {
		e.Key(key)
		run(e, 12)
	}
	check := func(on bool, saved, when string) {
		t.Helper()
		keys, _ := settings.ReadText(state)
		if e.headphones.On != on || keys["headphones"] != saved {
			t.Fatalf("%s: %v, saved %q", when, e.headphones.On, keys["headphones"])
		}
	}
	e.SetCRTSupport(true)
	e.SetTurnSupport(true)
	if err := e.launch(Start{Options: true}, e.now); err != nil {
		t.Fatal(err)
	}
	run(e, 20)
	const row = 6 + 4 // after the original's, VIEW, MATRIX, MUSIC and TRACKS
	for range row {
		press(cursorDown)
	}
	press(keyEnter)
	check(true, "on", "Enter")
	press(keyH)
	check(true, "on", "H in the options, where letters are the game's")
	savePicture(t, e, "options_headphones")
	press(keyEsc)
	check(false, "off", "Esc")

	e = load(Start{Table: 1})
	run(e, 20)
	e.Key(keyH)
	check(true, "on", "H")
	e.Key(keyH)
	check(false, "off", "H again")

	plain := run(load(Start{Table: 1}), 400)
	settings.SetText(state, [2]string{softKey, "on"})
	soft := run(load(Start{Table: 1}), 400)
	if len(plain) != len(soft) || bytes.Equal(plain, soft) {
		t.Fatalf("the sound stays the same, %d and %d bytes", len(plain), len(soft))
	}
}
