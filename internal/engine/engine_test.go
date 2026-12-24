//go:build recomp

package engine

import (
	"image"
	"os"
	"slices"
	"testing"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/hostabi"

	"pinballillusions/build/gen"
	"pinballillusions/internal/dos"
)

// TestPlay starts a game on every table through the host's interface and
// shoots the ball. PI_GAME_DIR is the unpacked game.
func TestPlay(t *testing.T) {
	dir := os.Getenv("PI_GAME_DIR")
	if dir == "" {
		t.Skip("PI_GAME_DIR is not set")
	}
	ns := int64(0)
	e, err := Load(dos.Program{Bind: gen.BindProg, Modules: gen.Modules, Ported: true}, dir, Start{Table: 1}, false, ns)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	bytes, loud := 0, false
	run := func(frames int) {
		for range frames {
			ns = e.Next()
			if err := e.Advance(ns, func(p []byte) error {
				bytes += len(p)
				loud = loud || slices.ContainsFunc(p, func(b byte) bool { return b != 0 })
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		}
	}
	for table := range uint32(TableCount) {
		loud = false
		run(100)
		if !loud {
			t.Fatalf("table %d: no music", table)
		}
		if s := e.State(); s.Table != table || s.Mode != modeAttract {
			t.Fatalf("table %d: not in the attract mode: %+v", table, s)
		}
		e.Key(keyF1)
		run(200)
		if s := e.State(); s.Mode != modePlaying {
			t.Fatalf("table %d: no game started: %+v", table, s)
		}
		e.SetAction(hostabi.Spring, true)
		run(40)
		e.SetAction(hostabi.Spring, false)
		run(300)
		if s := e.State(); s.Done || e.Err() != nil {
			t.Fatalf("table %d ended: %v", table, e.Err())
		}
		e.Suspend()
		tick := e.State().Tick
		run(50)
		if e.State().Tick != tick {
			t.Fatal("the game runs while suspended")
		}
		e.Resume(ns)
		if err := e.launch(Start{Table: int(table+1)%TableCount + 1}, ns); err != nil {
			t.Fatal(err)
		}
	}
	if want := 4 * 640 * SampleRate / 70.086 * 4; float64(bytes) < want*0.99 || float64(bytes) > want*1.01 {
		t.Fatalf("%d bytes of sound, want about %.0f", bytes, want)
	}
}

// TestShape: the intro's logos fill a 4:3 screen.
func TestShape(t *testing.T) {
	for from, to := range map[image.Point]image.Point{
		{320, 400}: {320, 240}, {640, 400}: {640, 480}, {320, 200}: {320, 240}, {336, 350}: {336, 350}} {
		if got := Shape(from); got != to {
			t.Errorf("%v is shown as %v, not %v", from, got, to)
		}
	}
}
