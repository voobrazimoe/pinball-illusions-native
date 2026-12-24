package engine

import (
	"testing"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/settings"
	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/storage"

	"pinballillusions/internal/dos"
)

func TestLauncherSettings(t *testing.T) {
	dir := t.TempDir()
	record := make([]byte, dos.RecordSize)
	record[0], record[1], record[5], record[6], record[7] = 1, 2, 1, 0x2E, 9
	if err := settings.SetText(dir, [2]string{"balls", "3"}, [2]string{"resolution", "800x600"}, [2]string{"tilt", "?"}); err != nil {
		t.Fatal(err)
	}
	e := &Engine{state: dir, record: record}
	e.fromLauncher()
	if e.record[0] != 1 {
		t.Error("settings.ini wins without the launcher")
	}
	t.Setenv(storage.LauncherVariable, dir)
	e.fromLauncher()
	if got := [8]byte(e.record); got != [8]byte{0, 2, 0, 0, 0, 2, 0, 9} {
		t.Errorf("the record is %v", got)
	}
	e.record[1] = 4
	if err := e.toLauncher(); err != nil {
		t.Fatal(err)
	}
	keys, err := settings.ReadText(dir)
	if err != nil || keys["angle"] != "low" || keys["resolution"] != "800x600" || keys["multiball"] != "6" {
		t.Errorf("settings.ini has %v, %v", keys, err)
	}
	e.record = nil // a first start
	e.fromLauncher()
	if len(e.record) != dos.RecordSize || e.record[5] != 2 {
		t.Error("a first start does not take the settings")
	}
}
