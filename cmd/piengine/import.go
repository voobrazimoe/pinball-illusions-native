package main

import (
	"path/filepath"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/hostabi"

	"pinballillusions/internal/install"
)

func init() {
	hostabi.RegisterImport(func(chosen, root string) (string, error) {
		dir := filepath.Join(root, "Data")
		if chosen != "" {
			return dir, install.Import(chosen, dir)
		}
		if !install.Complete(dir) {
			return "", nil
		}
		return dir, nil
	})
}
