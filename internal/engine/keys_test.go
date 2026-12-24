//go:build recomp

package engine

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/hostabi"

	"pinballillusions/build/gen"
	"pinballillusions/internal/dos"
)

// TestHostKeys plays the same game twice, once with the key events that
// the hosts send beside the actions. They must change nothing.
func TestHostKeys(t *testing.T) {
	dir := os.Getenv("PI_GAME_DIR")
	if dir == "" {
		t.Skip("PI_GAME_DIR is not set")
	}
	const noCode = 127
	codes := map[uint32]uint8{hostabi.Left: noCode, hostabi.Right: noCode,
		hostabi.Spring: cursorDown, hostabi.Tilt: keySpace}
	play := func(table int, events bool) (frames [][]byte) {
		ns := int64(0)
		e, err := Load(dos.Program{Bind: gen.BindProg, Modules: gen.Modules, Ported: true}, dir, Start{Table: table}, false, ns)
		if err != nil {
			t.Fatal(err)
		}
		defer e.Close()
		run := func(n int) {
			for range n {
				ns = e.Next()
				if err := e.Advance(ns, nil); err != nil {
					t.Fatal(err)
				}
			}
			frames = append(frames, bytes.Clone(e.Frame().Pix))
		}
		run(100)
		e.Key(keyF1)
		run(200)
		press := func(action uint32) {
			if events {
				e.Key(codes[action])
			}
			e.SetAction(action, true)
			run(12)
			e.SetAction(action, false)
			run(12)
		}
		press(hostabi.Spring)
		for i := range 25 {
			press([]uint32{hostabi.Left, hostabi.Right}[i%2])
			if i%8 == 7 {
				press(hostabi.Tilt)
			}
		}
		return frames
	}
	for table := 1; table <= TableCount; table++ {
		plain, host := play(table, false), play(table, true)
		for i := range plain {
			if !bytes.Equal(plain[i], host[i]) {
				t.Fatalf("table %d: picture %d differs", table, i)
			}
		}
	}
}

// TestEnter starts a game with Enter, adds a player, and launches.
func TestEnter(t *testing.T) {
	dir := os.Getenv("PI_GAME_DIR")
	if dir == "" {
		t.Skip("PI_GAME_DIR is not set")
	}
	const players = 0xD70
	for table := 1; table <= TableCount; table++ {
		ns := int64(0)
		e, err := Load(dos.Program{Bind: gen.BindProg, Modules: gen.Modules, Ported: true}, dir, Start{Table: table}, false, ns)
		if err != nil {
			t.Fatal(err)
		}
		run := func(n int) {
			for range n {
				ns = e.Next()
				if err := e.Advance(ns, nil); err != nil {
					t.Fatal(err)
				}
			}
		}
		check := func(state uint16, want int) {
			t.Helper()
			mem := e.m.Heap()
			v := binary.LittleEndian.Uint32(mem[0x14:])
			if got := int(mem[v+players]); e.m.State() != state || got != want {
				t.Errorf("table %d: state %d with %d players, not %d with %d", table, e.m.State(), got, state, want)
			}
		}
		run(150)
		check(dos.StateAttract, 0)
		e.Key(keyEnter)
		run(250)
		check(dos.StateServe, 1)
		e.Key(keyEnter)
		run(20)
		check(dos.StateServe, 2)
		e.SetAction(hostabi.Spring, true)
		run(150)
		e.SetAction(hostabi.Spring, false)
		check(dos.StatePlay, 2)
		e.Close()
	}
}
