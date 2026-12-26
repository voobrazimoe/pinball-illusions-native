package engine

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/music"

	"pinballillusions/internal/dos"
	"pinballillusions/internal/vga"
)

// TestMatrix moves the display above the table: the scrolling picture is the
// original's with its two parts swapped, in every resolution, and the whole
// table has a place of its own for it. PI_SHOTS is a folder for the pictures.
func TestMatrix(t *testing.T) {
	dir := os.Getenv("PI_GAME_DIR")
	if dir == "" {
		t.Skip("PI_GAME_DIR is not set")
	}
	state := t.TempDir()
	e, err := LoadCore(dos.Program{}, dir, state, Start{Options: true}, 0)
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
		savePicture(t, e, name)
		return bytes.Clone(e.Frame().Pix)
	}
	run(20)
	shot("options_bottom")
	press := func(keys ...uint8) {
		for _, k := range keys {
			e.Key(k)
			run(12)
		}
	}
	press(cursorDown, cursorDown, cursorDown, cursorDown, cursorDown, cursorDown, cursorDown, keyEnter)
	if !e.matrixTop {
		t.Fatal("the options do not move the display")
	}
	press(cursorUp, keyEnter, cursorDown)
	if !e.fullTable || e.matrix() != "top" {
		t.Fatal("the options do not show the whole table with the display on top")
	}
	press(keyEnter, cursorDown, keyEnter)
	shot("options_changed")
	if !e.wholeBottom || !e.matrixTop || e.music == music.All {
		t.Fatal("the options do not change the whole table's display and the music")
	}
	press(keyEsc) // takes them back
	if e.matrixTop || e.wholeBottom || e.fullTable || e.music != music.All {
		t.Fatal("Esc does not take the settings back")
	}
	e.SetPresentation(true) // an upright phone, whatever VIEW is
	if e.nextMatrix(); !e.wholeBottom || e.matrixTop || e.matrix() != "bottom" {
		t.Fatal("an upright screen does not change the place that it shows")
	}
	e.nextMatrix()
	e.SetPresentation(false)
	if err := e.launch(Start{Options: true}, e.now); err != nil {
		t.Fatal(err)
	}
	run(20)
	press(cursorDown, cursorDown, cursorDown, cursorDown, cursorDown, cursorDown, cursorDown, keyEnter)
	shot("options_top")
	for resolution := range byte(4) {
		record := make([]byte, dos.RecordSize)
		copy(record, e.record)
		record[5] = resolution
		if err := os.WriteFile(filepath.Join(state, recordFile), record, 0o644); err != nil {
			t.Fatal(err)
		}
		e.Close()
		e, err = LoadCore(dos.Program{}, dir, state, Start{Table: 1}, 0)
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
		above := bytes.Clone(full.Pix)
		e.wholeBottom = true
		e.render()
		shot("fullbottom" + name)
		lines := vga.DisplayLines * full.Stride
		if !bytes.Equal(e.Frame().Pix, append(bytes.Clone(above[lines:]), above[:lines]...)) {
			t.Errorf("resolution %d: the display is not below the whole table", resolution)
		}
		e.wholeBottom = false
	}
}

// savePicture puts the frame into the folder PI_SHOTS, if there is one.
func savePicture(t *testing.T, e *Engine, name string) {
	t.Helper()
	d := os.Getenv("PI_SHOTS")
	if d == "" {
		return
	}
	f, err := os.Create(filepath.Join(d, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, e.Frame()); err != nil {
		t.Fatal(err)
	}
}
