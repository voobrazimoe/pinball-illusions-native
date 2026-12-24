//go:build recomp

package engine

import (
	"bytes"
	"image"
	"os"
	"testing"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/hostabi"
	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/music"
	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/settings"

	"pinballillusions/build/gen"
	"pinballillusions/internal/dos"
	"pinballillusions/internal/vga"
)

// TestSettings changes every setting of the port on a table and finds them
// again in the next run.
func TestSettings(t *testing.T) {
	dir := os.Getenv("PI_GAME_DIR")
	if dir == "" {
		t.Skip("PI_GAME_DIR is not set")
	}
	state, ns := t.TempDir(), int64(0)
	if err := settings.SetText(state, [2]string{musicKey, "mod"}); err != nil { // as the first builds had it
		t.Fatal(err)
	}
	var e *Engine
	load := func() {
		t.Helper()
		var err error
		e, err = LoadCore(dos.Program{Bind: gen.BindProg, Modules: gen.Modules, Ported: true}, dir, state, Start{Table: 1}, ns)
		if err != nil {
			t.Fatal(err)
		}
		e.SetCRTSupport(true)
	}
	run := func(frames int) (pcm []byte) {
		t.Helper()
		for range frames {
			ns = e.Next()
			err := e.Advance(ns, func(b []byte) error { pcm = append(pcm, b...); return nil })
			if err != nil {
				t.Fatal(err)
			}
		}
		return pcm
	}
	silent := func(pcm []byte) bool { return len(bytes.Trim(pcm, "\x00")) == 0 }
	load()
	if e.useCD || e.music != music.All {
		t.Fatalf("music=mod is read as CD %v, %v", e.useCD, e.music)
	}
	if run(200); silent(run(100)) {
		t.Fatal("no music")
	}
	small := e.Frame().Rect
	e.Key(keyM)
	run(2)
	if !silent(run(100)) {
		t.Fatal("music plays with jingles only")
	}
	e.Key(keyS)
	e.Key(keyV)
	e.Key(keyF9)
	run(2)
	full := image.Rect(0, 0, vga.TableWidth, vga.TableLines+vga.DisplayLines)
	if s := e.State(); s.CRT != 1 || e.Frame().Rect != full || !e.useCD {
		t.Fatalf("CRT %d, %v, CD %v", s.CRT, e.Frame().Rect, e.useCD)
	}
	if e.Close(); e.failed != nil {
		t.Fatal(e.failed)
	}
	load()
	run(100)
	if s := e.State(); s.CRT != 1 || e.Frame().Rect != full || !e.useCD || e.music != music.Jingles {
		t.Fatalf("kept: CRT %d, %v, CD %v, %v", s.CRT, e.Frame().Rect, e.useCD, e.music)
	}
	e.Key(keyV)
	if e.Frame().Rect != small {
		t.Fatalf("%v, not %v", e.Frame().Rect, small)
	}
	e.Close()
}

// TestMousePlunger pulls the plunger back with the mouse and lets go.
func TestMousePlunger(t *testing.T) {
	dir := os.Getenv("PI_GAME_DIR")
	if dir == "" {
		t.Skip("PI_GAME_DIR is not set")
	}
	for _, button := range []bool{false, true} {
		ns := int64(0)
		e, err := Load(dos.Program{Bind: gen.BindProg, Modules: gen.Modules, Ported: true}, dir, Start{Table: 1}, false, ns)
		if err != nil {
			t.Fatal(err)
		}
		run := func(frames int) {
			for range frames {
				ns = e.Next()
				if err := e.Advance(ns, nil); err != nil {
					t.Fatal(err)
				}
			}
		}
		run(100)
		e.Key(keyF1)
		run(250)
		if !e.State().MouseActive {
			t.Fatal("the mouse does not work the plunger")
		}
		hostabi.MouseDelta(e, 0, 40)
		if run(20); !e.m.Waiting() {
			t.Fatal("the ball left while the plunger was pulled")
		}
		if button {
			e.PlungerFire()
		} else {
			hostabi.MouseDelta(e, 0, -50)
		}
		if run(20); e.m.Waiting() || e.State().MouseActive {
			t.Fatal("the ball did not leave")
		}
		e.Close()
	}
}
