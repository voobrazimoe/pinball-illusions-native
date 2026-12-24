package install

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// TestImport imports PI_SOURCE, a GOG installer or anything else that has the
// game, and compares the files with PI_GAME_DIR, which tools/pmax.py unpacked.
func TestImport(t *testing.T) {
	source, dir := os.Getenv("PI_SOURCE"), os.Getenv("PI_GAME_DIR")
	if source == "" || dir == "" {
		t.Skip("PI_SOURCE or PI_GAME_DIR is not set")
	}
	to := filepath.Join(t.TempDir(), "Data")
	if err := Import(source, to); err != nil {
		t.Fatal(err)
	}
	n := 0
	err := filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		n++
		rel, _ := filepath.Rel(dir, path)
		want, _ := os.ReadFile(path)
		if got, err := os.ReadFile(filepath.Join(to, rel)); err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s differs: %v", rel, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Log(n, "files,", len(tracks(filepath.Join(to, music))), "tracks")
	if entries, _ := os.ReadDir(filepath.Dir(to)); len(entries) != 2 {
		t.Errorf("the import leaves something behind: %v", entries)
	}
}

func TestDamaged(t *testing.T) {
	dir := t.TempDir()
	to := filepath.Join(dir, "Data")
	if err := Import(dir, to); err == nil {
		t.Error("an empty folder is imported")
	}
	for _, size := range []int{10, archiveAt + 4, archiveAt + 5000} {
		if err := os.WriteFile(filepath.Join(dir, "illusion.exe"), bytes.Repeat([]byte{0x47}, size), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := Import(dir, to); err == nil {
			t.Errorf("a damaged program of %d bytes is imported", size)
		}
	}
	a := archived{name: "x", size: 1000, packed: 500}
	for _, b := range []byte{0, 0x55, 0xFF} {
		if _, err := a.read(bytes.NewReader(bytes.Repeat([]byte{b}, 600))); err != nil {
			t.Log(err) // but no panic
		}
	}
}
