// Package install imports the player's own game: ILLUSION.EXE, whose archive
// holds all of its files, and the CD's music as GOG ships it. The files are
// unpacked into the app's storage; the source is never changed.
package install

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/cdaudio"
	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/original"
)

const (
	program = "ILLUSION.EXE"
	image   = "ILLUSION.386" // the game's program, in the archive
	music   = "MUSIC"        // the folder of the CD's tracks
)

// needed are files without which the game does not start.
var needed = []string{"NOSOUND.SDR", "SETSOUND/SETSOUND.DAT", "INTRO/MOD.INT", "CHOOSER/MOD.MUS",
	"SOURCE/T001.BPC", "SOURCE/T002.BPC", "SOURCE/T003.BPC", "SOURCE/T004.BPC",
	"DATA/MISC/FONT3.M", "DATA/S001/MUSIC.MOD", "DATA/S002/MUSIC.MOD", "DATA/S003/MUSIC.MOD", "DATA/S004/MUSIC.MOD"}

// find is the path of name in dir, compared without case, or "".
func find(dir, name string) string {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.EqualFold(e.Name(), name) {
			return filepath.Join(dir, e.Name())
		}
	}
	return ""
}

// Check accepts an unpacked game, as Copy makes it.
func Check(dir string) error {
	b, err := os.ReadFile(filepath.Join(dir, image))
	if err != nil {
		return fmt.Errorf("%s is missing", image)
	}
	if err := checkImage(b); err != nil {
		return err
	}
	for _, name := range needed {
		if info, err := os.Stat(filepath.Join(dir, filepath.FromSlash(name))); err != nil || info.Size() == 0 {
			return fmt.Errorf("%s is missing", name)
		}
	}
	return nil
}

// Complete tells whether dir holds an unpacked game.
func Complete(dir string) bool { return Check(dir) == nil }

// checkImage looks for a few texts where the port expects them. It works on
// the variables and data of the program, so they must lie where they do in the
// CD version.
func checkImage(b []byte) error {
	const header, size = 0x24, 0x46480
	if len(b) >= header+size && binary.LittleEndian.Uint32(b[4:]) == size {
		b = b[header:]
		if bytes.HasPrefix(b[0x7B4:], []byte("Thank you for playing")) && bytes.HasPrefix(b[0x2A934:], []byte("GAME OVER\x00")) {
			return nil
		}
	}
	return errors.New("this version of Pinball Illusions is not supported: the port needs the files of the DOS CD version")
}

// Source finds the game in what the player chooses. The CD's program and its
// tracks lie in two places of a GOG installation, so that it notes the tracks
// that it passes on the way to the program.
type Source struct {
	tracks string
}

// Has tells whether dir has the game, packed or not.
func (s *Source) Has(dir string) bool {
	for _, at := range []string{dir, find(dir, music)} {
		if at != "" && len(tracks(at)) > 0 {
			s.tracks = at
		}
	}
	return s.Check(dir) == nil
}

// Check is Has, and says what is wrong.
func (s *Source) Check(dir string) error {
	if Complete(dir) {
		return nil
	}
	f, files, err := openProgram(dir)
	if err != nil {
		return err
	}
	defer f.Close()
	for _, a := range files {
		if a.name == image {
			b, err := a.read(f)
			if err != nil {
				return err
			}
			return checkImage(b)
		}
	}
	return errArchive
}

// Copy unpacks the game in dir into the empty folder stage, with the tracks.
func (s *Source) Copy(dir, stage string) error {
	if Complete(dir) {
		return os.CopyFS(stage, os.DirFS(dir))
	}
	f, files, err := openProgram(dir)
	if err != nil {
		return err
	}
	defer f.Close()
	for _, a := range files {
		if a.filler() {
			continue
		}
		name := strings.ReplaceAll(a.name, `\`, "/")
		if !filepath.IsLocal(filepath.FromSlash(name)) || strings.Contains(name, ":") {
			return errArchive
		}
		b, err := a.read(f)
		if err != nil {
			return err
		}
		to := filepath.Join(stage, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(to, b, 0o644); err != nil {
			return err
		}
	}
	if s.tracks == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Join(stage, music), 0o755); err != nil {
		return err
	}
	for _, name := range tracks(s.tracks) {
		if err := copyFile(name, filepath.Join(stage, music, filepath.Base(name))); err != nil {
			return err
		}
	}
	return nil
}

func tracks(dir string) (names []string) {
	disc, err := cdaudio.Open(dir, 0)
	if err != nil {
		return nil
	}
	for _, t := range disc.Tracks {
		names = append(names, t.Path)
	}
	return names
}

func copyFile(from, to string) error {
	r, err := os.Open(from)
	if err != nil {
		return err
	}
	defer r.Close()
	w, err := os.Create(to)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, r)
	return errors.Join(err, w.Close())
}

// sourceNote is the file beside an import that names what it was made from.
const sourceNote = ".source"

// Import takes the game from what the player chose, a folder, an image or an
// installer, and puts it at the folder to. The same choice is not unpacked
// again.
func Import(chosen, to string) error {
	if b, err := os.ReadFile(to + sourceNote); err == nil && string(b) == chosen && Complete(to) {
		return nil
	}
	parent := filepath.Dir(to)
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return err
	}
	s := &Source{}
	dir, cleanup, err := original.Find(chosen, parent, s.Has)
	if errors.Is(err, original.ErrNotFound) {
		if info, e := os.Stat(chosen); e == nil && info.IsDir() {
			err = s.Check(chosen) // says what is missing
		}
	}
	if err != nil {
		return err
	}
	defer cleanup()
	stage, err := os.MkdirTemp(parent, ".import-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err := s.Copy(dir, stage); err != nil {
		return err
	}
	if err := Check(stage); err != nil {
		return err
	}
	previous := to + ".previous"
	os.RemoveAll(previous)
	if err := os.Rename(to, previous); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(stage, to); err != nil {
		os.Rename(previous, to)
		return err
	}
	os.RemoveAll(previous)
	os.WriteFile(to+sourceNote, []byte(chosen), 0o600) // else it is only unpacked again
	return nil
}
