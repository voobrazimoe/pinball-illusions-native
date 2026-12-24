//go:build recomp

package engine

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"pinballillusions/build/gen"
	"pinballillusions/internal/dos"
	"pinballillusions/internal/vga"
)

// TestMatrix moves the display above the table: the scrolling picture is the
// original's with its two parts swapped, in every resolution, and the whole
// table always has the display on top. PI_SHOTS is a folder for the pictures.
func TestMatrix(t *testing.T) {
	dir := os.Getenv("PI_GAME_DIR")
	if dir == "" {
		t.Skip("PI_GAME_DIR is not set")
	}
	state := t.TempDir()
	e, err := LoadCore(dos.Program{Bind: gen.BindProg, Modules: gen.Modules, Ported: true}, dir, state, Start{Options: true}, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { e.Close() }()
	run := func(frames int) {
		for range frames {
			if err := e.Advance(e.Next(), nil); err != nil {
				t.Fatal(err)
			}
		}
	}
	shot := func(name string) []byte {
		if d := os.Getenv("PI_SHOTS"); d != "" {
			f, err := os.Create(filepath.Join(d, name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, e.Frame()); err != nil {
				t.Fatal(err)
			}
		}
		return bytes.Clone(e.Frame().Pix)
	}
	run(20)
	shot("options_bottom")
	e.Key(keyM)
	if run(5); !e.matrixTop {
		t.Fatal("M does not move the display")
	}
	shot("options_top")
	for resolution := range byte(4) {
		record := make([]byte, dos.RecordSize)
		copy(record, e.record)
		record[5] = resolution
		if err := os.WriteFile(filepath.Join(state, recordFile), record, 0o644); err != nil {
			t.Fatal(err)
		}
		e.Close()
		e, err = LoadCore(dos.Program{Bind: gen.BindProg, Modules: gen.Modules, Ported: true}, dir, state, Start{Table: 1}, 0)
		if err != nil {
			t.Fatal(err)
		}
		if !e.matrixTop {
			t.Fatal("the place of the display is not kept")
		}
		run(150)
		e.Key(keyF1)
		run(250)
		name := string('0' + resolution)
		top := shot("top" + name)
		e.matrixTop = false
		e.render()
		bottom := shot("bottom" + name)
		display := 0
		for line := e.Frame().Stride; display < len(top); display += line {
			if bytes.Equal(append(bytes.Clone(bottom[len(bottom)-display-line:]), bottom[:len(bottom)-display-line]...), top) {
				display += line
				break
			}
		}
		if lines := display / e.Frame().Stride; lines < vga.DisplayLines || lines > 2*vga.DisplayLines+8 {
			t.Errorf("resolution %d: no swapped picture, %d lines", resolution, lines)
		}
		e.fullTable = true
		e.render()
		shot("full" + name)
		full := e.Frame()
		if lit := bytes.Trim(full.Pix[:vga.DisplayLines*full.Stride], "\x00\xff"); len(lit) == 0 {
			t.Errorf("resolution %d: no display above the whole table", resolution)
		}
	}
}
