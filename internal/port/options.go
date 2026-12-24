package port

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
)

// The options screen, in text mode. Its texts are the original's, from its
// file; the host may add settings of its own.

// Setting is one of the host's. Next goes on to its next value; they go round.
type Setting struct {
	Name  string
	Value func() string
	Next  func()
}

// Texts of the options in the file: places in its index of pointers.
const (
	textConfigured = 0xDC // the title, then four lines
	textOptions    = 0xF0 // the title, then three lines
	textValues     = 0x100
)

// optionValues is how many values each option has.
var optionValues = [...]uint8{2, 5, 3, 4, 2, 4}

const resolution = 5 // the option, and a byte behind it is the BIOS's mode for it

// start reads the command line, and shows the options if it says so. It tells
// whether the program goes on (32F39h).
func (g *Game) start() bool {
	const (
		fileName    = 0x3290F
		fileTo      = 0x331C4
		commandLine = 0x11
	)
	g.load(fileName, fileTo)
	defer func() { g.free(g.d16(fileTo)) }()
	g.service(pmaxSystem, commandLine)
	line := g.c.Mem[g.c.Base(g.c.AX())+g.c.EDX:]
	line, _, _ = bytes.Cut(line, []byte{0})
	_, letters, _ := strings.Cut(strings.ToUpper(string(line)), "/")
	if strings.Contains(letters, "R") {
		clear(g.mem[options:][:0x200])
		g.saveOptions()
	}
	if !strings.Contains(letters, "O") {
		return true
	}
	s := &optionsScreen{g: g, texts: g.optionTexts(g.file(fileTo))}
	return s.run()
}

func (g *Game) saveOptions() {
	g.c.EDX = options
	g.service(pmaxFiles, saveRecord)
}

// optionTexts gives a function for the texts in the country's language, by
// their place in the index.
func (g *Game) optionTexts(file []byte) func(at int) []byte {
	const country = 0x15 // in two letters
	g.service(pmaxSystem, country)
	language := 0
	switch string([]byte{g.c.AH(), g.c.AL()}) {
	case "GR", "SG":
		language = 1
	case "SV":
		language = 2
	}
	pointer := func(at uint32) uint32 { return binary.LittleEndian.Uint32(file[at:]) }
	index := pointer(uint32(4 * language))
	return func(at int) []byte { return file[pointer(index+uint32(at)):] }
}

type optionsScreen struct {
	g       *Game
	texts   func(at int) []byte
	cursor  int
	changed bool
	first   int // row of the frame
}

const (
	optionsMargin = 22 // columns on the left of the frame,
	optionsEnd    = 59 // and its last one
	optionsWidth  = 32 // of a line

	frameColour = 0x17
	titleColour = 0x71
	helpColour  = 0x1F
	pickColour  = 0x5F
)

// line gives the i-th of the texts from at on.
func (s *optionsScreen) line(at, i int) string {
	t := s.texts(at)
	for ; i > 0; i-- {
		t = t[bytes.IndexByte(t, 0)+1:]
	}
	t, _, _ = bytes.Cut(t, []byte{0})
	return string(t)
}

func (s *optionsScreen) run() bool {
	const (
		textMode     = 3
		currentMode  = 0x0F
		escape       = 0x1B
		enter, space = '\r', ' '
		up, down     = 0x48, 0x50
	)
	g := s.g
	c := g.c
	c.SetAH(currentMode)
	c.Int(0x10)
	if c.AL() != textMode {
		c.SetAX(textMode)
		c.Int(0x10)
	}
	set := g.mem[options:]
	before := set[resolution]
	own := g.settings()
	kept := make([]string, len(own))
	for i, o := range own {
		kept[i] = o.Value()
	}
	undo := func() {
		for i, o := range own {
			const most = 16
			for n := 0; n < most && o.Value() != kept[i]; n++ {
				o.Next()
			}
		}
	}
	leave := len(optionValues) + len(own)
	save := leave + 1
	for {
		s.draw(own)
		c.SetAH(0)
		c.Int(0x16) // waits for a key
		switch key, code := c.AL(), c.AH(); {
		case key == escape:
			undo()
			s.clear()
			return false
		case key == 0 && code == up:
			s.cursor = max(s.cursor-1, 0)
		case key == 0 && code == down:
			s.cursor = min(s.cursor+1, save)
		case key != enter && key != space:
		case s.cursor < len(optionValues):
			i := s.cursor
			if set[i]++; set[i] >= optionValues[i] {
				set[i] = 0
			}
			s.changed = true
		case s.cursor < leave:
			own[s.cursor-len(optionValues)].Next()
		case s.cursor == leave:
			undo()
			s.clear()
			return true
		default:
			s.clear()
			if !s.changed {
				return true
			}
			if set[resolution] != before {
				set[resolution+1] = 0 // the mode is looked for again
			}
			g.saveOptions()
			if set[resolution] != before && set[resolution] != 0 && set[resolution] != mode320 {
				s.configured()
			}
			return true
		}
	}
}

func (g *Game) settings() []Setting {
	if g.Settings == nil {
		return nil
	}
	return g.Settings()
}

// draw draws all of it.
func (s *optionsScreen) draw(own []Setting) {
	s.clear()
	s.first = 5 - (len(own)+1)/2
	list := len(optionValues) + len(own) + 2
	separator := s.first + list + 3
	s.frame(optionsMargin, s.first, optionsEnd, separator+4, s.line(textOptions, 0))
	s.put(optionsMargin, separator, frameColour, "\xC7"+strings.Repeat("\xC4", optionsEnd-optionsMargin-1)+"\xB6")
	for i := range 3 {
		s.centre(separator+1+i, helpColour, s.line(textOptions+4+4*i, 0))
	}
	var lines []string
	at := 0
	for i, n := range optionValues {
		lines = append(lines, s.line(textValues, at+int(s.g.mem[options+uint32(i)])))
		at += int(n)
	}
	for _, o := range own {
		v := o.Value()
		lines = append(lines, fmt.Sprintf("%-*s%s", optionsWidth-len(v), o.Name, v))
	}
	lines = append(lines, s.line(textValues, at), s.line(textValues, at+1))
	for i, l := range lines {
		colour := uint8(frameColour)
		if i == s.cursor {
			colour = pickColour
		}
		s.put(optionsMargin+1, s.first+2+i, colour, "  "+l+"  ")
	}
}

// configured tells that the card's mode for the resolution will be looked for.
func (s *optionsScreen) configured() {
	const left, top, right, bottom = 8, 9, 71, 15
	s.frame(left, top, right, bottom, s.line(textConfigured, 0))
	for i := range 4 {
		s.centreIn(left, right, top+2+i, helpColour, s.line(textConfigured+4+4*i, 0))
	}
	s.g.c.SetAH(0)
	s.g.c.Int(0x16)
	s.clear()
}

// The text screen has a character and its colours for each place.
const (
	textScreenAt = 0xB8000
	textColumns  = 80
	textRows     = 25
)

func (s *optionsScreen) clear() { clear(s.g.c.Mem[textScreenAt:][:2*textColumns*textRows]) }

func (s *optionsScreen) put(x, y int, colour uint8, text string) {
	to := s.g.c.Mem[textScreenAt+2*(y*textColumns+x):]
	for i := range len(text) {
		to[2*i], to[2*i+1] = text[i], colour
	}
}

func (s *optionsScreen) centre(y int, colour uint8, text string) {
	s.centreIn(optionsMargin, optionsEnd, y, colour, text)
}

func (s *optionsScreen) centreIn(left, right, y int, colour uint8, text string) {
	s.put((left+right+2-len(text))/2, y, colour, text)
}

// frame draws an empty one with a title.
func (s *optionsScreen) frame(left, top, right, bottom int, title string) {
	row := func(y int, a, b, c string) {
		s.put(left, y, frameColour, a+strings.Repeat(b, right-left-1)+c)
	}
	row(top, "\xC9", "\xCD", "\xBB")
	for y := top + 1; y < bottom; y++ {
		row(y, "\xBA", " ", "\xBA")
	}
	row(bottom, "\xC8", "\xCD", "\xBC")
	s.put((left+right-len(title))/2, top, titleColour, title)
}
