package engine

import (
	"math/rand"
	"os"
	"path/filepath"
	"testing"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/hostabi"

	"pinballillusions/internal/dos"
)

// TestDamagedRecord starts with records of random bytes, and with one that is
// cut off, which is kept beside the new one.
func TestDamagedRecord(t *testing.T) {
	dir := os.Getenv("PI_GAME_DIR")
	if dir == "" {
		t.Skip("PI_GAME_DIR is not set")
	}
	r := rand.New(rand.NewSource(1))
	for i := range 12 {
		state := t.TempDir()
		record := make([]byte, dos.RecordSize)
		r.Read(record)
		if i == 0 {
			record = record[:100]
		}
		file := filepath.Join(state, recordFile)
		if err := os.WriteFile(file, record, 0o600); err != nil {
			t.Fatal(err)
		}
		e, err := LoadCore(dos.Program{}, dir, state, Start{Table: i%TableCount + 1}, 0)
		if err != nil {
			t.Fatal(err)
		}
		for range 700 { // the attract mode shows the high scores
			if err := e.Advance(e.Next(), nil); err != nil {
				t.Fatal(err)
			}
		}
		if e.ended {
			t.Fatalf("record %d: the game ended: %v", i, e.Err())
		}
		e.Close()
		if _, err := os.Stat(file + ".damaged"); (err == nil) != (i == 0) {
			t.Fatalf("record %d: kept aside: %v", i, err)
		}
	}
}

// TestRandomPlay plays every table for some minutes of its time with random
// keys, each in another resolution.
func TestRandomPlay(t *testing.T) {
	dir := os.Getenv("PI_GAME_DIR")
	if dir == "" {
		t.Skip("PI_GAME_DIR is not set")
	}
	for table := 1; table <= TableCount; table++ {
		r := rand.New(rand.NewSource(int64(table)))
		record := make([]byte, dos.RecordSize)
		record[5] = byte(table - 1)
		e := &Engine{data: dir, record: record, pulses: map[uint8]int{}}
		if err := e.launch(Start{Table: table}, 0); err != nil {
			t.Fatal(err)
		}
		for frame := range 12000 {
			if err := e.Advance(e.Next(), nil); err != nil {
				t.Fatal(err)
			}
			if e.ended {
				t.Fatalf("table %d ended in frame %d: %v", table, frame, e.Err())
			}
			switch e.State().Mode {
			case modeAttract:
				if frame%150 == 0 {
					e.Key(keyF1)
				}
			case modeName:
				if frame%20 == 0 {
					e.Key(keyEnter)
				}
			case modePlaying:
				if frame%6 == 0 {
					e.SetAction(hostabi.Left, r.Intn(3) == 0)
					e.SetAction(hostabi.Right, r.Intn(3) == 0)
				}
				e.SetAction(hostabi.Spring, frame%70 < 20)
				e.SetAction(hostabi.Tilt, r.Intn(900) == 0)
			}
		}
		e.Close()
	}
}
