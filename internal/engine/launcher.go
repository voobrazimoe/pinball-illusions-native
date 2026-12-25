package engine

import (
	"bytes"
	"fmt"
	"os"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/settings"
	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/storage"

	"pinballillusions/internal/dos"
)

// RecompLauncher shows the original's options too, and edits settings.ini. Its
// keys win when it starts the game, and follow what the options screen saves.

// recordKeys are the options in the order of the record, a byte for each; a
// value's place is its byte.
var recordKeys = []struct {
	key    string
	values []string
}{
	{"balls", []string{"3", "5"}},
	{"angle", []string{"normal", "high", "very-high", "very-low", "low"}},
	{"scrolling", []string{"medium", "smooth", "fast"}},
	{"multiball", []string{"6", "3", "4", "5"}},
	{"tilt", []string{"normal", "earthquake"}},
	{resolutionKey, []string{"360x350", "640x480", "800x600", "320x240"}},
}

const (
	resolutionKey = "resolution"
	foundMode     = 6 // the byte with the mode that the game found for it, or 0
)

// checkRecord gives a saved record with options that the game knows, or none
// and an error when it is not a record at all.
func checkRecord(record []byte) ([]byte, error) {
	if len(record) == 0 {
		return nil, nil
	}
	if len(record) != dos.RecordSize {
		return nil, fmt.Errorf("it has %d bytes, not %d", len(record), dos.RecordSize)
	}
	record = bytes.Clone(record)
	for at, k := range recordKeys {
		if int(record[at]) >= len(k.values) {
			record[at] = 0
		}
	}
	return record, nil
}

// fromLauncher puts the keys of settings.ini into the record.
func (e *Engine) fromLauncher() {
	if !storage.Launched() {
		return
	}
	keys, err := settings.ReadText(e.state)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Could not take the settings of the launcher:", err)
		return
	}
	record := make([]byte, dos.RecordSize)
	copy(record, e.record)
	for at, k := range recordKeys {
		for value, name := range k.values {
			if keys[k.key] != name || record[at] == byte(value) {
				continue
			}
			record[at] = byte(value)
			if k.key == resolutionKey {
				record[foundMode] = 0 // the game looks for it again
			}
		}
	}
	e.record = record
}

// toLauncher does the opposite.
func (e *Engine) toLauncher() error {
	if !storage.Launched() {
		return nil
	}
	var keys [][2]string
	for at, k := range recordKeys {
		if value := int(e.record[at]); value < len(k.values) {
			keys = append(keys, [2]string{k.key, k.values[value]})
		}
	}
	return settings.SetText(e.state, keys...)
}
