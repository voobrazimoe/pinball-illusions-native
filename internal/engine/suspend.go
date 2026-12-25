package engine

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/gob"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/settings"

	"pinballillusions/internal/archive"
	"pinballillusions/internal/dos"
)

// A game in progress outlives the app when the system ends it in the
// background, as Android does. That is not a way to save games: the file is
// written when the app is suspended during a game, and removed when the app
// comes back or the next launch reads it. So it is used once and never takes a
// game back in time.
//
// The state of the game can only be taken where a table begins the routine of
// its state (dos.Machine.AtRest). The file has the last one that was taken
// there, and the input since then. The next launch puts the state in a table
// that has just started, plays the input, and checks that this led to the game
// that was suspended.

// SuspendedGame is the name of the file in the state folder.
const SuspendedGame = "suspended-game.pis"

const (
	suspendVersion = 1

	// keepEvery is how many frames of play the input is kept for before the
	// state is taken again.
	keepEvery = 700
	// maxSteps limits what the next launch has to play. It takes a ball that
	// waits at the plunger for half an hour to get there.
	maxSteps = 30 * 60 * 70
	// maxStart is more frames than a table takes to appear.
	maxStart = 2000
)

// input is a key that goes up or down, or the switch between CD and modules.
type input struct {
	Step int // how many frames after the state
	Key  uint8
	Down bool
	CD   bool
}

// keep is a state of the running game and the input since.
type keep struct {
	State   []byte // empty while no game is in progress
	Table   int
	Samples float64
	Ticks   uint64
	Inputs  []input

	steps int // frames since
	last  uint16
}

func (k *keep) add(i input) {
	if len(k.State) == 0 {
		return
	}
	i.Step = k.steps
	k.Inputs = append(k.Inputs, i)
}

// suspended is the file.
type suspended struct {
	Version int
	Keep    keep
	Steps   int
	Last    uint16
	Pulses  map[uint8]int
	Hash    [sha256.Size]byte
}

// atRest runs in the middle of a frame of a table, before the game goes on
// with its state.
func (e *Engine) atRest() {
	if e.state == "" {
		return
	}
	k := &e.keep
	state := e.m.State()
	switch {
	case state == dos.StateAttract:
		k.State = k.State[:0]
		return
	case len(k.State) != 0 && state == k.last && k.steps < keepEvery:
		return
	}
	a := archive.Writer(k.State)
	e.m.Archive(a)
	*k = keep{State: a.Data(), Table: e.m.Table(), Samples: e.samples, Ticks: e.ticks, Inputs: k.Inputs[:0],
		steps: -1, last: state} // the frame's end makes it 0
}

func (e *Engine) hash() [sha256.Size]byte {
	a := archive.Writer(nil)
	e.m.Archive(a)
	return sha256.Sum256(a.Data())
}

// keepGame writes the game in progress, if there is one.
func (e *Engine) keepGame() {
	if e.state == "" {
		return
	}
	k := &e.keep
	if e.ended || e.m.Screen() != dos.Table || len(k.State) == 0 || k.steps > maxSteps {
		e.forget()
		return
	}
	var b bytes.Buffer
	z, _ := gzip.NewWriterLevel(&b, gzip.BestSpeed)
	err := gob.NewEncoder(z).Encode(suspended{Version: suspendVersion, Keep: *k, Steps: k.steps, Last: k.last,
		Pulses: e.pulses, Hash: e.hash()})
	if err == nil {
		err = z.Close()
	}
	if err == nil {
		err = settings.SaveFile(e.state, SuspendedGame, b.Bytes())
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Could not keep the suspended game:", err)
		e.forget()
	}
}

// forget removes the file.
func (e *Engine) forget() {
	if e.state == "" {
		return
	}
	if err := os.Remove(filepath.Join(e.state, SuspendedGame)); err != nil && !errors.Is(err, os.ErrNotExist) {
		fmt.Fprintln(os.Stderr, "Could not remove the suspended game:", err)
	}
}

// restore goes on with the game that the last run was suspended in, and tells
// whether there is one. When it does not work out, the game starts as usual.
func (e *Engine) restore(ns int64) bool {
	data, err := os.ReadFile(filepath.Join(e.state, SuspendedGame))
	if errors.Is(err, os.ErrNotExist) {
		return false
	}
	e.forget()
	if err == nil {
		err = e.replay(data, ns)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Could not go on with the suspended game:", err)
		if e.m != nil {
			e.stop()
		}
		e.m, e.failed, e.ticks, e.samples, e.pcm = nil, nil, 0, 0, nil
		return false
	}
	return true
}

func (e *Engine) replay(data []byte, ns int64) error {
	z, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return err
	}
	if data, err = io.ReadAll(z); err != nil { // to its end, for the checksum
		return err
	}
	var s suspended
	if err := gob.NewDecoder(bytes.NewReader(data)).Decode(&s); err != nil {
		return err
	}
	if s.Version != suspendVersion {
		return fmt.Errorf("it is of version %d", s.Version)
	}
	if s.Keep.Table < 1 || s.Keep.Table > TableCount || s.Steps < 0 || s.Steps > maxSteps {
		return archive.ErrDamaged
	}
	from := Start{Table: s.Keep.Table}
	if err := e.launch(from, ns); err != nil {
		return err
	}
	m := e.m
	m.Save = nil // what was to be saved has been
	if err := e.audio.Mute(true); err != nil {
		return err
	}
	step := func() error {
		e.step()
		e.pcm = e.pcm[:0]
		if e.failed != nil {
			return e.failed
		}
		if e.m != m || e.ended {
			return errors.New("the table was left")
		}
		return nil
	}

	put := false
	m.AtRest(func() {
		a := archive.Reader(s.Keep.State)
		m.Archive(a)
		if err = a.Done(); err != nil {
			err = fmt.Errorf("its state: %w", err)
		}
		e.keep = s.Keep
		e.keep.Inputs, e.keep.steps, e.keep.last = nil, -1, s.Last
		e.samples, e.ticks = s.Keep.Samples, s.Keep.Ticks
		put = true
		m.AtRest(e.atRest)
	})
	for i := 0; !put; i++ {
		if i == maxStart {
			return errors.New("the table does not start")
		}
		if err := step(); err != nil {
			return err
		}
	}
	if err != nil {
		return err
	}
	inputs := s.Keep.Inputs
	for i := 0; ; i++ {
		for ; len(inputs) != 0 && inputs[0].Step == i; inputs = inputs[1:] {
			if in := inputs[0]; in.CD {
				e.setCD(in.Down)
			} else {
				e.setKey(in.Key, in.Down)
			}
		}
		if i == s.Steps {
			break
		}
		if err := step(); err != nil {
			return err
		}
	}
	if len(inputs) != 0 || e.hash() != s.Hash {
		return errors.New("its input leads to another game")
	}

	m.Save = e.save
	for k, n := range s.Pulses {
		e.pulses[k] = n
	}
	if err := e.audio.Mute(false); err != nil {
		fmt.Fprintln(os.Stderr, "CD music:", err)
	}
	if e.audio.UseCD() != (e.useCD && e.audio.HasCD()) {
		e.setCD(e.useCD)
	}
	e.due, e.now = float64(ns)+e.frame(), ns
	e.render()
	return nil
}
