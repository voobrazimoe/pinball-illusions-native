//go:build recomp

package port_test

import (
	"bytes"
	"testing"

	"pinballillusions/build/gen"
	"pinballillusions/internal/dos"
	"pinballillusions/internal/port"
)

// TestBoot runs what comes before the intro, both ways: the first high scores,
// the search for an SVGA mode and the picture that is shown while loading.
func TestBoot(t *testing.T) {
	for _, name := range []string{"firstScores", "findMode", "loading"} {
		for _, options := range [][]byte{{}, {0, 0, 0, 0, 0, 1}, {0, 0, 0, 0, 0, 2}, {0, 0, 0, 0, 0, 3},
			{0, 0, 0, 0, 0, 1, 0x2E, 7}, {0, 0, 0, 0, 0, 2, 0x20, 0xFF}} {
			var ms [2]*dos.Machine
			var saved [2][]byte
			for i := range ms {
				m := load(t, dos.Program{Bind: gen.BindProg, Modules: gen.Modules}, 0)
				ms[i] = m
				copy(m.Heap()[0x9D:], options)
				m.Save = func(b []byte) { saved[i] = b }
				for _, r := range port.Install(m.C, dos.Base).Routines() {
					switch {
					case r.Name != name:
					case i == 1:
						r.Run()
					default:
						m.C.Push(0xFFFFFFFF)
						m.C.Call(r.Addr)
						m.C.Resume(0xFFFFFFFF)
					}
				}
			}
			want, got := ms[0], ms[1]
			for _, m := range ms {
				clear(m.Heap()[:0x40]) // the 68000's registers, where the original's BIOS call goes too
			}
			if a, b := want.Heap(), got.Heap(); !bytes.Equal(a, b) {
				for i := range a {
					if a[i] != b[i] {
						t.Errorf("%s %v: %X is %02X, not %02X", name, options, i, b[i], a[i])
						break
					}
				}
			}
			if want.VGA.Planes != got.VGA.Planes || want.VGA.DAC != got.VGA.DAC || !bytes.Equal(saved[0], saved[1]) {
				t.Errorf("%s %v: another picture or other saved options", name, options)
			}
			if a, b := want.VGA.Picture(nil), got.VGA.Picture(nil); a.Rect != b.Rect || !bytes.Equal(a.Pix, b.Pix) {
				t.Errorf("%s %v: the screen shows %v, not %v", name, options, b.Rect, a.Rect)
			}
		}
	}
}
