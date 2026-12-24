//go:build recomp

// Command piengine is the engine library the native hosts link
// (-buildmode=c-archive). The ABI and the hosts are shared with Pinball
// Fantasies (the trilogy module); this package only plugs in Illusions. It
// holds the translated program, so it is not for release.
package main

import (
	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/hostabi"

	"pinballillusions/build/gen"
	"pinballillusions/internal/dos"
	"pinballillusions/internal/engine"
)

func init() {
	hostabi.Register(func(data, state string, ns int64) (hostabi.Core, error) {
		return engine.LoadCore(dos.Program{Bind: gen.BindProg, Modules: gen.Modules, Ported: true}, data, state, engine.Start{}, ns)
	})
}

func main() {}
