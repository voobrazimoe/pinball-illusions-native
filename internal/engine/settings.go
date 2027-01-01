package engine

import (
	"fmt"
	"os"

	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/hostabi"
	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/music"
	"github.com/voobrazimoe/pinball-fantasies-native/trilogy/settings"

	"pinballillusions/internal/dos"
)

// The port's own settings in settings.ini. The original's options are in the
// record.
const (
	musicKey  = "music"        // on, jingles or off
	tracksKey = "tracks"       // cd or mod
	softKey   = "headphones"   // off or on
	crtKey    = "crt"          // one of crtNames
	viewKey   = "view"         // scroll or table
	matrixKey = "matrix"       // bottom or top, of the scrolling view
	wholeKey  = "matrix-table" // top or bottom, of the whole table
	turnKey   = "rotate"       // off, right or left
)

// crtNames are the hosts' CRT profiles by number, as in the other two ports.
var crtNames = []string{"off", "lottes", "hyllian", "pi"}

// readSettings takes the settings from the state folder.
func (e *Engine) readSettings() error {
	keys, err := settings.ReadText(e.state)
	if err != nil {
		return err
	}
	e.music, _ = music.Parse(keys[musicKey])
	// before there was tracks, music had its values
	e.useCD = keys[tracksKey] != "mod" && keys[musicKey] != "mod"
	e.headphones.On = keys[softKey] == "on"
	e.fullTable = keys[viewKey] == "table"
	e.matrixTop = keys[matrixKey] == "top"
	e.wholeBottom = keys[wholeKey] == "bottom"
	for i, name := range crtNames {
		if keys[crtKey] == name {
			e.crt = uint32(i)
		}
	}
	e.turn = hostabi.ParseTurn(keys[turnKey])
	e.uprightView = e.fullTable
	return nil
}

func (e *Engine) set(key, value string) { e.setAll([2]string{key, value}) }

func (e *Engine) setAll(keys ...[2]string) {
	if e.state == "" {
		return
	}
	if err := settings.SetText(e.state, keys...); err != nil {
		fmt.Fprintln(os.Stderr, "Could not save settings.ini:", err)
		e.notice.Show("COULD NOT SAVE", e.now)
	}
}

// The port's keys, as in the other two ports where they have them.
const (
	keyS = 0x1F
	keyM = 0x32
	keyP = 0x19
	keyV = 0x2F
	keyH = 0x23
)

// hostKey does what a key of the port does and tells whether code is one. In
// the options, and where a name is typed, letters are the game's.
func (e *Engine) hostKey(code uint8) bool {
	screen := e.m.Screen()
	if screen == dos.Options || screen == dos.Table && e.m.State() == dos.StateName {
		return false
	}
	switch {
	case code == keyM:
		e.nextMusic()
		e.notice.Show(e.music.Notice(), e.now)
	case code == keyH:
		e.nextHeadphones()
		text := "HEADPHONES OFF"
		if e.headphones.On {
			text = "HEADPHONES ON"
		}
		e.notice.Show(text, e.now)
	case code == keyF9:
		e.nextTracks()
		switch {
		case !e.useCD:
			e.notice.Show("MOD MUSIC", e.now)
		case e.audio.HasCD():
			e.notice.Show("CD MUSIC", e.now)
		default:
			e.notice.Show("NO CD TRACKS", e.now)
		}
	case code == keyS && e.crtSupported:
		e.nextCRT()
		e.notice.Show("CRT "+crtNames[e.crt], e.now)
	case code == keyV && screen == dos.Table:
		e.nextView()
		text := "SCROLLING"
		if e.fullTable {
			text = "FULL TABLE"
		}
		e.notice.Show(text, e.now)
		e.render()
	default:
		return false
	}
	return true
}

func (e *Engine) nextMusic() {
	e.music = e.music.Next()
	e.audio.Mode = e.music
	e.saveMusic()
}

func (e *Engine) nextTracks() {
	e.useCD = !e.useCD
	e.setCD(e.useCD)
	e.saveMusic()
}

func (e *Engine) nextHeadphones() {
	e.headphones.On = !e.headphones.On
	value := "off"
	if e.headphones.On {
		value = "on"
	}
	e.set(softKey, value)
}

func (e *Engine) setCD(on bool) {
	e.keep.add(input{CD: true, Down: on})
	e.audio.SetCD(on)
}

func (e *Engine) saveMusic() {
	e.setAll([2]string{musicKey, e.music.String()}, [2]string{tracksKey, tracksName(e.useCD)})
}

func (e *Engine) nextCRT() {
	e.crt = (e.crt + 1) % uint32(len(crtNames))
	e.set(crtKey, crtNames[e.crt])
}

// nextTurn turns the picture for a monitor on its side. A tall picture is
// made for the whole table, so that comes with it; without it the earlier
// view is back.
func (e *Engine) nextTurn() { e.SetTurn(e.turn.Next()) }

// SetTurn is nextTurn for a program around the game.
func (e *Engine) SetTurn(turn hostabi.Turn) {
	view := e.fullTable
	switch {
	case turn == e.turn:
		return
	case e.turn == hostabi.TurnNone:
		e.uprightView, view = view, true
	case turn == hostabi.TurnNone:
		view = e.uprightView
	}
	e.setTurn(turn, view)
}

func (e *Engine) setTurn(turn hostabi.Turn, whole bool) {
	if e.turn != turn {
		e.turn = turn
		e.set(turnKey, turn.String())
	}
	if e.fullTable != whole {
		e.nextView()
	}
}

// Turn is what the host does with the picture, and SetTurnSupport tells
// whether it can.
func (e *Engine) Turn() hostabi.Turn {
	if !e.turnSupported {
		return hostabi.TurnNone
	}
	return e.turn
}

func (e *Engine) SetTurnSupport(ok bool) { e.turnSupported = ok }

func (e *Engine) nextView() {
	e.fullTable = !e.fullTable
	name := "scroll"
	if e.fullTable {
		name = "table"
	}
	e.set(viewKey, name)
}

// wholeTable tells whether tables are shown whole: by choice, or because the
// host's screen is upright.
func (e *Engine) wholeTable() bool { return e.fullTable || e.tallHost }

func matrixName(top bool) string {
	if top {
		return "top"
	}
	return "bottom"
}

// matrix is where the display is in the view that is shown. Each view keeps
// its own place.
func (e *Engine) matrix() string {
	if e.wholeTable() {
		return matrixName(!e.wholeBottom)
	}
	return matrixName(e.matrixTop)
}

func (e *Engine) nextMatrix() {
	if e.wholeTable() {
		e.setMatrix(e.matrixTop, !e.wholeBottom)
	} else {
		e.setMatrix(!e.matrixTop, e.wholeBottom)
	}
}

// setMatrix sets the place in both views.
func (e *Engine) setMatrix(top, wholeBottom bool) {
	if e.matrixTop != top {
		e.matrixTop = top
		e.set(matrixKey, matrixName(top))
	}
	if e.wholeBottom != wholeBottom {
		e.wholeBottom = wholeBottom
		e.set(wholeKey, matrixName(!wholeBottom))
	}
}

func tracksName(cd bool) string {
	if cd {
		return "cd"
	}
	return "mod"
}

// SetCRTSupport tells whether the host can draw the CRT profiles.
func (e *Engine) SetCRTSupport(ok bool) { e.crtSupported = ok }

// SetPresentation is for hosts with a tall screen: they always show the whole
// table.
func (e *Engine) SetPresentation(full bool) { e.tallHost = full }
