//go:build recomp

package engine

import (
	"os"
	"path/filepath"
	"testing"

	"pinballillusions/build/gen"
	"pinballillusions/internal/dos"
)

// TestCD changes between the CD and the modules. PI_CD_GAME_DIR is the
// unpacked game with TrackNN.ogg files in its folder MUSIC.
func TestCD(t *testing.T) {
	dir := os.Getenv("PI_CD_GAME_DIR")
	if dir == "" {
		t.Skip("PI_CD_GAME_DIR is not set")
	}
	if _, err := os.Stat(filepath.Join(dir, "MUSIC")); err != nil {
		t.Fatal(err)
	}
	for table := 1; table <= TableCount; table++ {
		ns := int64(0)
		e, err := Load(dos.Program{Bind: gen.BindProg, Modules: gen.Modules, Ported: true}, dir, Start{Table: table}, true, ns)
		if err != nil {
			t.Fatal(err)
		}
		run := func(seconds int) {
			for range seconds * 70 {
				ns = e.Next()
				if err := e.Advance(ns, nil); err != nil {
					t.Fatal(err)
				}
			}
		}
		check := func(when string, cd bool) {
			t.Helper()
			volume := e.audio.Driver.Volume()
			if e.audio.Track() > 1 != cd || (volume == 0) != cd {
				t.Fatalf("table %d, %s: %v", table, when, e.audio)
			}
		}
		run(1)
		check("at the start", true)
		track := e.audio.Track()
		e.Key(keyF9)
		run(1)
		check("without the CD", false)
		e.Key(keyF9)
		run(1)
		check("with the CD again", true)
		if e.audio.Track() != track {
			t.Fatalf("table %d: track %d after %d", table, e.audio.Track(), track)
		}
		for range 2 { // past the end of a short track: it repeats
			run(29)
			check("later", true)
		}
		e.Close()
	}
}
