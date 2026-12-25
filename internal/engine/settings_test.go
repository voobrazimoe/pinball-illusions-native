package engine

import (
	"bytes"
	"encoding/binary"
	"image"
	"os"
	"testing"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/hostabi"
	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/music"
	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/settings"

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
		e, err = LoadCore(dos.Program{}, dir, state, Start{Table: 1}, ns)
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

// TestMousePlunger launches a ball with the mouse button.
func TestMousePlunger(t *testing.T) {
	dir := os.Getenv("PI_GAME_DIR")
	if dir == "" {
		t.Skip("PI_GAME_DIR is not set")
	}
	ns := int64(0)
	e, err := Load(dos.Program{}, dir, Start{Table: 1}, false, ns)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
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
	hostabi.MouseDelta(e, 0, -50)
	if run(20); !e.m.Waiting() {
		t.Fatal("moving the mouse launched the ball")
	}
	e.PlungerFire()
	if run(20); e.m.Waiting() || e.State().MouseActive {
		t.Fatal("the ball did not leave")
	}
}

// TestSecondBall has a ball come to the plunger during play, as it does when
// a lock keeps the one before, and launches it with the mouse button.
func TestSecondBall(t *testing.T) {
	dir := os.Getenv("PI_GAME_DIR")
	if dir == "" {
		t.Skip("PI_GAME_DIR is not set")
	}
	const back = 0x7F // the game's key for debugging
	for table := 1; table <= TableCount; table++ {
		e, err := Load(dos.Program{}, dir, Start{Table: table}, false, 0)
		if err != nil {
			t.Fatal(err)
		}
		run := func(frames int) {
			for range frames {
				e.step()
			}
		}
		run(100)
		e.Key(keyF1)
		run(250)
		e.PlungerFire()
		for i := 0; e.m.State() != dos.StatePlay; i++ {
			if run(1); i == 1000 {
				t.Fatalf("table %d: state %d after the launch", table, e.m.State())
			}
		}
		e.setKey(back, true)
		run(2)
		e.setKey(back, false)
		mem := e.m.Heap()
		mem[binary.LittleEndian.Uint32(mem[0x14:])+0xFC5] = 0 // it also stops the balls
		for i := 0; i < 300 && !e.m.Waiting(); i++ {
			run(1)
		}
		if e.m.State() != dos.StatePlay || !e.m.Waiting() {
			t.Fatalf("table %d: state %d, no ball at the plunger", table, e.m.State())
		}
		if !e.State().MouseActive {
			t.Fatalf("table %d: the plunger does not work", table)
		}
		e.PlungerFire()
		if run(20); e.m.Waiting() || e.State().MouseActive {
			t.Fatalf("table %d: the ball did not leave", table)
		}
		e.Close()
	}
}

// TestBallOutside puts the ball beside the table. It has to come back.
func TestBallOutside(t *testing.T) {
	dir := os.Getenv("PI_GAME_DIR")
	if dir == "" {
		t.Skip("PI_GAME_DIR is not set")
	}
	const (
		fields, ballList = 0x14, 0x1046
		exactX           = 0x1E
	)
	for table := 1; table <= TableCount; table++ {
		e, err := Load(dos.Program{}, dir, Start{Table: table}, false, 0)
		if err != nil {
			t.Fatal(err)
		}
		run := func(frames int) {
			for range frames {
				e.step()
			}
		}
		run(100)
		e.Key(keyF1)
		run(250)
		e.PlungerFire()
		for i := 0; e.m.State() != dos.StatePlay; i++ {
			if run(1); i == 1000 {
				t.Fatalf("table %d: state %d after the launch", table, e.m.State())
			}
		}
		mem := e.m.Heap()
		get := func(a uint32) uint32 { return binary.LittleEndian.Uint32(mem[a:]) }
		ball := get(get(fields) + ballList)
		binary.LittleEndian.PutUint32(mem[ball+exactX:], 400<<10)
		run(2)
		for i := 0; e.m.State() != dos.StatePlay; i++ {
			if run(1); e.ended || i == 2000 {
				t.Fatalf("table %d: state %d, %v", table, e.m.State(), e.Err())
			}
		}
		if x := get(ball+exactX) >> 10; x >= 336 {
			t.Fatalf("table %d: the ball is at %d", table, x)
		}
		e.Close()
	}
}
