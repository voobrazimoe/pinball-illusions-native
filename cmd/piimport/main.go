// Command piimport takes ILLUSION.EXE and the CD's OGG tracks out of a GOG
// installer, a GOG installation, a CD image or a folder. tools/pmax.py then
// unpacks the program.
package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/cdaudio"
	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/original"
)

const program = "ILLUSION.EXE"

func main() {
	log.SetFlags(0)
	if len(os.Args) != 3 {
		log.Fatal("usage: piimport SOURCE OUTDIR")
	}
	if err := run(os.Args[1], os.Args[2]); err != nil {
		log.Fatal(err)
	}
}

func run(source, out string) error {
	if err := os.MkdirAll(filepath.Join(out, "MUSIC"), 0o755); err != nil {
		return err
	}
	err := fetch(source, out, func(dir string) []string {
		if name := find(dir, program); name != "" {
			return []string{name}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("%s: %w", program, err)
	}
	err = fetch(source, filepath.Join(out, "MUSIC"), func(dir string) (names []string) {
		disc, err := cdaudio.Open(dir, 0)
		if err != nil {
			return nil
		}
		for _, t := range disc.Tracks {
			names = append(names, t.Path)
		}
		return names
	})
	if errors.Is(err, original.ErrNotFound) {
		fmt.Println("no CD tracks: the music will play from the modules")
		return nil
	}
	return err
}

// fetch copies what pick names in the first folder where it names anything.
func fetch(source, out string, pick func(dir string) []string) error {
	dir, cleanup, err := original.Find(source, out, func(dir string) bool { return len(pick(dir)) > 0 })
	if err != nil {
		return err
	}
	defer cleanup()
	names := pick(dir)
	for _, name := range names {
		if err := copyFile(name, filepath.Join(out, filepath.Base(name))); err != nil {
			return err
		}
	}
	fmt.Println(len(names), "files to", out)
	return nil
}

func find(dir, name string) string {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.EqualFold(e.Name(), name) && !e.IsDir() {
			return filepath.Join(dir, e.Name())
		}
	}
	return ""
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
	if _, err := io.Copy(w, r); err != nil {
		w.Close()
		return err
	}
	return w.Close()
}
