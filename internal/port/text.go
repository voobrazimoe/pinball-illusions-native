package port

import "strconv"

// The display is 160 by 16 dots, a byte each, with as many rows below that are
// not seen. It has two layers, one for texts and one for pictures, which are
// put together on the way to the screen.
const (
	displayWidth = 160
	displayRows  = 32

	textLayer    = 0x27D00 // selectors
	pictureLayer = 0x27D02
	noDot        = 0xFC // of a picture
)

// layer is where a layer of the display begins in the machine's memory.
func (g *Game) layer(selector uint32) uint32 { return g.c.Base(g.d16(selector)) }

func (g *Game) clearLayer(selector uint32, dot uint8) {
	a := g.layer(selector)
	dots := g.c.Mem[a : a+displayWidth*displayRows]
	for i := range dots {
		dots[i] = dot
	}
}

func (g *Game) clearTexts()    { g.clearLayer(textLayer, 0) }        // 27259h
func (g *Game) clearPictures() { g.clearLayer(pictureLayer, noDot) } // 27CECh

// clearDisplay empties both layers (2FBA8h).
func (g *Game) clearDisplay() {
	g.clearTexts()
	g.clearPictures()
}

// font is one of the letters' pictures, all on one sheet. The two largest
// come in two cuts of different height.
type font struct {
	glyphs, // address of the glyph for a character, above 7Fh for none
	places, // of the place of a character from 20h on, in eights of dots
	widths, // of the width of a glyph in half dots
	sheet uint32 // of the selector of the sheet
	pitch, height uint32
}

var fonts = [...]font{
	{0x26BA0, 0x26A70, 0x26AAB, 0x26EAD, 376, 15},
	{0x26BA0, 0x26A70, 0x26AAB, 0x26EAF, 376, 12},
	{0x26CA1, 0x26AD7, 0x26B12, 0x26EB1, 336, 15},
	{0x26CA1, 0x26AD7, 0x26B12, 0x26EB3, 336, 12},
	{0x26DA2, 0x26B3E, 0x26B79, 0x26EB5, 312, 5},
	{0x26DA2, 0x26B3E, 0x26B79, 0x26EB5, 312, 5},
}

// width is that of a character, if it has a picture (2726Dh).
func (g *Game) width(f *font, ch uint8) (uint32, bool) {
	n := g.d8(f.glyphs + uint32(ch))
	if n > 0x7F {
		return 0, false
	}
	return uint32(g.d8(f.widths+uint32(n))) / 2, true
}

// space is the width of a space.
func (g *Game) space(f *font) uint32 { return uint32(g.d16(f.places - 2)) }

// draw puts a character at a place in the text layer, or left of it, and
// returns where the next one goes (27289h).
func (g *Game) draw(f *font, ch uint8, at uint32, left bool) uint32 {
	if ch == ' ' {
		if left {
			return at - g.space(f)
		}
		return at + g.space(f)
	}
	w, _ := g.width(f, ch)
	place := g.d8(f.places + uint32(ch-' '))
	if place > 0x7F {
		return at
	}
	next := at + w + 1
	if left {
		at -= w
		next = at - 1
	}
	from := g.c.Base(g.d16(f.sheet)) + 8*uint32(place)
	to := g.layer(textLayer) + at
	for range f.height {
		copy(g.c.Mem[to:to+w], g.c.Mem[from:])
		from += f.pitch
		to += displayWidth
	}
	return next
}

// How a text lies to its place, whose x counts half dots.
const (
	alignLeft = iota
	alignRight
	alignCentre
)

// textStyle is what a text begins with.
type textStyle struct{ x, y, font, align uint16 }

// style reads one.
func (g *Game) style(a uint32) textStyle {
	return textStyle{g.d16(a), g.d16(a + 2), g.d16(a + 4), g.d16(a + 6)}
}

// write puts a text on the display.
func (g *Game) write(s textStyle, text []byte) {
	if len(text) == 0 {
		return
	}
	f := &fonts[s.font]
	switch s.align {
	case alignLeft, alignCentre:
		at := uint32(s.y*displayWidth + s.x/2)
		if s.align == alignCentre {
			total, last := uint32(0), uint8(0)
			for _, ch := range text {
				if ch == ' ' {
					last = uint8(g.space(f))
				} else if w, ok := g.width(f, ch); ok {
					last = uint8(w) + 1
				} else { // the original takes the one before
					last++
				}
				total += uint32(last)
			}
			at -= total / 2
		}
		for _, ch := range text {
			at = g.draw(f, ch, at, false)
		}
	case alignRight:
		at := uint32((s.y+1)*displayWidth - (2*displayWidth-s.x)/2)
		for i := len(text) - 1; i >= 0; i-- {
			at = g.draw(f, text[i], at, true)
		}
	}
}

// print writes the text at a, which ends with a zero (27783h).
func (g *Game) print(a uint32) {
	const header = 8
	end := a + header
	for g.d8(end) != 0 {
		end++
	}
	g.write(g.style(a), g.mem[a+header:end])
}

// writeNumber writes one with a comma before every three digits.
func (g *Game) writeNumber(s textStyle, digits []byte) {
	for len(digits) > 1 && digits[0] == '0' {
		digits = digits[1:]
	}
	var text []byte
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			text = append(text, ',')
		}
		text = append(text, d)
	}
	g.write(s, text)
}

// writeDecimal writes the decimal number that ends at end (275E4h).
func (g *Game) writeDecimal(s textStyle, end uint32) { g.writeBytes(s, end, decimalBytes[:]) }

// writeRecord writes that of a high score, which has only two bytes in its
// second half (275D7h).
func (g *Game) writeRecord(s textStyle, end uint32) {
	g.writeBytes(s, end, []uint32{4, 3, 2, 1, 6, 5})
}

// writeBytes writes the decimal number whose bytes are so far before end, the
// lowest first.
func (g *Game) writeBytes(s textStyle, end uint32, from []uint32) {
	digits := make([]byte, 0, 12)
	for i := len(from) - 1; i >= 0; i-- {
		b := g.d8(end - from[i])
		digits = append(digits, '0'+b>>4, '0'+b&15)
	}
	for _, d := range digits {
		if d > '9' {
			return
		}
	}
	g.writeNumber(s, digits)
}

// writeCount writes a small number.
func (g *Game) writeCount(s textStyle, n uint16) {
	g.writeNumber(s, strconv.AppendUint(nil, uint64(n&0xFFF), 10))
}

// writeScore writes the player's score in the corner, narrower when it is
// long (2758Bh).
func (g *Game) writeScore() {
	g.writeDecimal(g.scoreStyle(textStyle{320, 2, 1, alignRight}), g.record()+8)
}

// scoreStyle makes room for a long score.
func (g *Game) scoreStyle(s textStyle) textStyle {
	if s.font == 1 && g.d16(g.record()) != 0 {
		s.font = 3
	}
	return s
}

// number puts one into a text, whose digits end before end (30368h).
func (g *Game) number(end uint32, n uint16) {
	n &= 0xFFF
	for range 3 {
		end--
		g.p8(end, '0'+uint8(n%10))
		if n /= 10; n == 0 {
			break
		}
	}
}

// textRoutines are those of this file, as the original's code calls them.
func (g *Game) textRoutines() []Routine {
	const regD3, regD4, regD5 = 0x2C, 0x30, 0x34
	style := func() textStyle {
		return textStyle{g.d16(regD3), g.d16(regD4), g.d16(regD5), g.d16(regD6)}
	}
	return []Routine{
		{Addr: 0x1010A, Name: "writeCount", Run: func() { g.writeCount(style(), g.big16(g.d32(regA0)-2)) }},
		{Addr: 0x1015E, Name: "writeCount (PC)", Run: func() { g.writeCount(style(), g.d16(g.d32(regA0)-2)) }},
		{Addr: 0x27259, Name: "clearTexts", Run: g.clearTexts},
		{Addr: 0x2758B, Name: "writeScore", Run: g.writeScore},
		{Addr: 0x275D7, Name: "writeRecord", Run: func() { g.writeRecord(style(), g.d32(regA0)) }},
		{Addr: 0x275E4, Name: "writeDecimal", Run: func() { g.writeDecimal(style(), g.d32(regA0)) }},
		{Addr: 0x27783, Name: "print", Run: func() { g.print(g.d32(regA0)) }},
		{Addr: 0x27CEC, Name: "clearPictures", Run: g.clearPictures},
		{Addr: 0x2FBA8, Name: "clearDisplay", Run: g.clearDisplay},
		{Addr: 0x30368, Name: "number", Run: func() { g.number(g.d32(regA0), g.d16(regD0)) }},
	}
}
