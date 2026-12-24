package port

import "encoding/binary"

// The pages of the credits and the menu. The original makes code of each, one
// instruction for each byte that has dots; here they stay pictures.

// menuPage has the two pictures that take turns.
type menuPage [2][256*menuRow + 4]byte

// pageTexts are what the pages say, by their numbers. A record of the
// original has 24h bytes for each.
var pageTexts = [...]uint32{0x1AE6, 0x1BD2, 0x1CBE, 0x1DAA, 0x1B5C, 0x1C48, 0x1D34, 0x1E20,
	0x1E96, 0x1EF6, 0x1F56, 0x1FB6, 0x2016, 0x226E, 0x202B, 0x220A, 0x2055, 0x2076,
	0x20DC, 0x2124, 0x2169, 0x21C5, 0x2236}

const (
	pageRecords = 0x1554
	pageRecord  = 0x24
	charShapes  = 0x55E7 // for each character: width, height, and first row less 1
)

func (g *Game) drawPages() {
	font := g.c.Mem[g.c.Base(g.d16(menuFont)):]
	var shapes [128][]byte
	at := uint32(figureHead)
	for i := range shapes {
		shapes[i] = font[at:]
		at += uint32(g.d8(charShapes+3*uint32(i)+1)) * uint32(font[4]>>3|font[5]<<5) * 4
	}
	g.pages = make([]menuPage, len(pageTexts))
	for i, text := range pageTexts {
		g.pages[i].draw(g.mem[text:], g.mem[charShapes:], &shapes)
	}
}

// draw does what the text says: 0 begins a line of text at a row, 1 a centred
// one, 2 draws a line across, 3 one down, and FFh ends the page (302Eh).
func (p *menuPage) draw(text, sizes []byte, shapes *[128][]byte) {
	next := func() int { b := text[0]; text = text[1:]; return int(b) }
	word := func() int { return next() | next()<<8 }
	or := func(at int, b byte) { p[0][at] |= b; p[1][at] |= b }
	for {
		switch next() {
		case 0:
			p.line(&text, 0, next(), sizes, shapes)
		case 1:
			y, width := next(), 0
			for _, char := range text {
				if char == 0 {
					break
				}
				width += int(sizes[3*int(char)])
			}
			p.line(&text, menuBytes*8/2-width/2, y, sizes, shapes)
		case 2:
			x := word()
			row := next() * menuRow
			end := word()
			or(row+x/8, 0xFF>>(x&7))
			or(row+end/8, 0xFF<<(^end&7))
			for i := x/8 + 1; i < end/8; i++ {
				or(row+i, 0xFF)
			}
		case 3:
			x, y := word(), next()
			for end := next(); y <= end; y++ {
				or(y*menuRow+x/8, 0x80>>(x&7))
			}
		case 0xFF:
			for y := range menuRows {
				or(y*menuRow, 0x80)
				or(y*menuRow+menuBytes-1, 1)
			}
			for x := range menuBytes {
				or(x, 0xFF)
			}
			return
		}
	}
}

// line draws the characters up to a 0. The font has two bits for a dot: what
// has one of them is in one picture only (2CE3h).
func (p *menuPage) line(text *[]byte, x, y int, sizes []byte, shapes *[128][]byte) {
	for {
		char := (*text)[0]
		*text = (*text)[1:]
		if char == 0 {
			return
		}
		size, shape := sizes[3*int(char):], shapes[char]
		to := (y+int(size[2]+1))*menuRow + x/8
		for range size[1] {
			a, b := binary.BigEndian.Uint16(shape), binary.BigEndian.Uint16(shape[2:])
			for i, dots := range [...]uint16{a &^ b, a ^ b} {
				dots := uint32(dots) << 16 >> (x & 7)
				row := p[i][to:]
				binary.BigEndian.PutUint32(row, binary.BigEndian.Uint32(row)|dots)
			}
			shape = shape[8:]
			to += menuRow
		}
		x += int(size[0])
	}
}

// pageTurn gives the picture whose turn it is, and the other one.
func (g *Game) pageTurn() (now, before []byte) {
	page := &g.pages[(g.d32(pageShown)-pageRecords)/pageRecord]
	turn := ^g.d8(textTurn)
	g.p8(textTurn, turn)
	i := turn >> 7
	return page[i][:], page[i^1][:]
}

// drawPage draws the text over the picture that was drawn last. In the video
// memory is still the text of the one before, 32 rows further down; there the
// pattern is put back (32A2h).
func (g *Game) drawPage() {
	now, before := g.pageTurn()
	before = before[bandRows*menuRow:]
	if g.d8(figureWait) == 2 { // the figures turned
		before = before[4:]
	}
	video := g.c.Video
	for y := range uint16(menuRows) {
		band := 2 * uint32(y/bandRows)
		pattern := g.d16(rowsSeen+band) + g.d16(copySeen+band) + y%bandRows*patternRow
		to := g.d16(menuDrawn) + y*menuRow
		for x := range uint16(menuBytes) {
			dots := now[y*menuRow+x]
			if dots != 0 || y < menuRows-bandRows && before[y*menuRow+x] != 0 {
				video.Read(pattern + x)
				video.Write(to+x, dots)
			}
		}
	}
}

// redrawPage draws the text on white, over the same picture as before (32EEh).
func (g *Game) redrawPage() {
	now, before := g.pageTurn()
	at := uint32(g.d16(menuDrawn))
	for y := range uint32(menuRows) {
		for i := y * menuRow; i < y*menuRow+menuBytes; i++ {
			if now[i]|before[i] != 0 {
				g.put(at+i, now[i])
			}
		}
	}
}
