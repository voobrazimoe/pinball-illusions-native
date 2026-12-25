package engine

import (
	"os"
	"path/filepath"
	"testing"

	"pinballillusions/internal/dos"
)

const keyY = 0x15 // yes, quit the table

// TestMenu goes from the intro through the menu to a table and back, changes
// an option and finds it again in the next run.
func TestMenu(t *testing.T) {
	dir := os.Getenv("PI_GAME_DIR")
	if dir == "" {
		t.Skip("PI_GAME_DIR is not set")
	}
	state, ns := t.TempDir(), int64(0)
	prog := dos.Program{}
	e, err := LoadCore(prog, dir, state, Start{}, ns)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { e.Close() }()
	run := func(frames int) {
		t.Helper()
		for range frames {
			ns = e.Next()
			if err := e.Advance(ns, nil); err != nil {
				t.Fatal(err)
			}
		}
		if e.Err() != nil {
			t.Fatal(e.Err())
		}
	}
	press := func(keys ...uint8) {
		t.Helper()
		for _, k := range keys {
			e.Key(k)
			run(pulse + 4)
		}
	}
	// until waits for a mode of the host
	until := func(mode uint32) {
		t.Helper()
		for range 200 {
			if run(5); e.State().Mode == mode {
				return
			}
		}
		t.Fatalf("mode %d, not %d", e.State().Mode, mode)
	}
	menu := func() { // or its title and credits
		t.Helper()
		for range 200 {
			if run(5); e.m.Screen() == dos.Menu {
				return
			}
		}
		t.Fatalf("mode %d, not the menu", e.State().Mode)
	}
	run(60)
	if m := e.State().Mode; m != modeStartup {
		t.Fatalf("mode %d in the intro", m)
	}
	press(keySpace)
	menu()
	if m := e.State().Mode; m != modeStartup {
		t.Fatalf("mode %d for the credits", m)
	}
	press(keySpace)
	until(modeSelector)
	run(300)
	for range 200 { // the picture between its white edges must not jump
		run(1)
		f := e.Frame()
		for _, x := range []int{0, f.Rect.Dx() - 1} {
			if c := f.RGBAAt(x, f.Rect.Dy()/2); c.R < 200 || c.G < 200 || c.B < 200 {
				t.Fatalf("the menu's edge is %v", c)
			}
		}
	}
	press(cursorDown, keyEnter)
	until(modeAttract)
	if s := e.State(); s.Table != 1 {
		t.Fatalf("table %d, not the second", s.Table)
	}
	press(keyEsc, keyY)
	menu()
	press(keyF10)
	until(modeOptions)
	press(keyEnter)                                       // five balls
	press(cursorDown, cursorDown, cursorDown, cursorDown) // the resolution
	press(cursorDown, keyEnter, keyEnter, keyEnter)       // 320x240
	for range 8 {
		press(cursorDown) // to the last line
	}
	press(keyEnter) // save
	menu()
	press(keyF10)
	until(modeOptions)
	press(keyEsc) // without saving
	menu()
	run(400)
	press(keyEsc)
	for range 200 {
		if run(1); e.State().Done {
			break
		}
	}
	if !e.State().Done {
		t.Fatal("Esc in the menu does not quit")
	}
	record, err := os.ReadFile(filepath.Join(state, recordFile))
	if err != nil || len(record) != dos.RecordSize || record[0] != 1 || record[5] != 3 {
		t.Fatalf("saved options: %v, % X", err, record[:min(8, len(record))])
	}
	if e, err = LoadCore(prog, dir, state, Start{Table: 3}, ns); err != nil {
		t.Fatal(err)
	}
	run(100)
	if size := e.Frame().Rect.Size(); size.X != 320 || size.Y != 240 {
		t.Fatalf("the table is shown in %v", size)
	}
	press(keyEsc, keyY) // a table without the menu goes there
	menu()
}
