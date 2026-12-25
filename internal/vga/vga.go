// Package vga is the part of a VGA card the game uses: four planes, the
// write and read modes, the palette, the display start and the split screen.
// tools/vga.py is the same card for the oracle.
package vga

import (
	"image"
	"image/color"
)

type VGA struct {
	Planes [4][0x10000]byte
	Text   []byte    // the memory at B8000 for text mode
	DAC    [768]byte // 6 bits each

	latch              [4]byte
	seq                [8]byte
	gfx                [16]byte
	crtc, attr         [32]byte
	seqAt, gfxAt, crAt byte
	attrAt             byte
	attrData           bool
	dacWrite, dacRead  int
	misc, status       byte
	mode               byte
}

func New() *VGA {
	v := &VGA{}
	v.BIOSMode(0x13)
	return v
}

// BIOSMode is int 10h AH=0; bit 7 of the mode keeps the memory.
func (v *VGA) BIOSMode(ax uint16) {
	if ax>>8 != 0 {
		return
	}
	v.mode, v.misc = uint8(ax&0x7F), 0x63
	v.seq[2], v.seq[4] = 15, 6
	if ax&0x7F == 0x13 {
		v.seq[4] = 0x0E
	}
	v.gfx[1], v.gfx[3], v.gfx[4], v.gfx[5], v.gfx[8] = 0, 0, 0, 0x40, 0xFF
	copy(v.crtc[:], []byte{0x5F, 0x4F, 0x50, 0x82, 0x54, 0x80, 0xBF, 0x1F, 0, 0x41, 0, 0, 0, 0, 0, 0,
		0x9C, 0x8E, 0x8F, 0x28, 0x40, 0x96, 0xB9, 0xA3, 0xFF})
	v.attr[0x13] = 0
	if ax&0x7F == 0x0D { // 320x200 in 16 colors
		v.gfx[5] = 0
		copy(v.crtc[:], []byte{0x2D, 0x27, 0x28, 0x90, 0x2B, 0x80, 0xBF, 0x1F, 0, 0xC0, 0, 0, 0, 0, 0, 0,
			0x9C, 0x8E, 0x8F, 0x14, 0, 0x96, 0xB9, 0xE3, 0xFF})
		copy(v.attr[:], []byte{0, 1, 2, 3, 4, 5, 6, 7, 16, 17, 18, 19, 20, 21, 22, 23, 1, 0, 15})
	}
	if v.Height() != 0 {
		v.misc, v.seq[4] = 0xE3, 0x0E
		copy(v.crtc[:], []byte{0xC3, 0x9F, 0xA0, 0x86, 0xA4, 0, 0x0B, 0x3E, 0, 0x40, 0, 0, 0, 0, 0, 0,
			0xEA, 0x8C, 0xDF, 0x50, 0x60, 0xE7, 4, 0xE3, 0xFF})
		if v.mode == mode800 {
			copy(v.crtc[:], []byte{3, 0xC7, 0xC8, 0x86, 0xD2, 0x1A, 0x72, 0xF0, 0, 0x60, 0, 0, 0, 0, 0, 0,
				0x58, 0x8C, 0x57, 0x64, 0x60, 0x58, 0x72, 0xE3, 0xFF})
		}
	}
	if ax&0x80 == 0 {
		v.Planes = [4][0x10000]byte{}
	}
}

func (v *VGA) Out(port uint16, b byte) {
	switch port {
	case 0x3C0:
		if v.attrData {
			v.attr[v.attrAt&31] = b
		} else {
			v.attrAt = b
		}
		v.attrData = !v.attrData
	case 0x3C2:
		v.misc = b
	case 0x3C4:
		v.seqAt = b
	case 0x3CE:
		v.gfxAt = b
	case 0x3D4:
		v.crAt = b
	case 0x3C5:
		if int(v.seqAt) < len(v.seq) {
			v.seq[v.seqAt] = b
		}
	case 0x3CF:
		if int(v.gfxAt) < len(v.gfx) {
			v.gfx[v.gfxAt] = b
		}
	case 0x3D5:
		locked := v.crAt < 7 && v.crtc[0x11]&0x80 != 0
		if int(v.crAt) < len(v.crtc) && !locked {
			v.crtc[v.crAt] = b
		}
	case 0x3C7:
		v.dacRead = int(b) * 3
	case 0x3C8:
		v.dacWrite = int(b) * 3
	case 0x3C9:
		v.DAC[v.dacWrite%768] = b & 63
		v.dacWrite++
	}
}

func (v *VGA) In(port uint16) byte {
	switch port {
	case 0x3C1:
		return v.attr[v.attrAt&31]
	case 0x3C4:
		return v.seqAt
	case 0x3CE:
		return v.gfxAt
	case 0x3D4:
		return v.crAt
	case 0x3C5:
		return v.seq[int(v.seqAt)%len(v.seq)]
	case 0x3CF:
		return v.gfx[int(v.gfxAt)%len(v.gfx)]
	case 0x3D5:
		return v.crtc[int(v.crAt)%len(v.crtc)]
	case 0x3C9:
		b := v.DAC[v.dacRead%768]
		v.dacRead++
		return b
	case 0x3CC:
		return v.misc
	case 0x3DA: // both retraces go on and off with every read
		v.attrData = false
		v.status ^= 9
		return v.status
	}
	return 0
}

// Refresh is the number of frames per second: the sync polarity tells 480
// lines from the rest.
func (v *VGA) Refresh() int {
	if v.misc&0xC0 == 0xC0 {
		return 60
	}
	return 70
}

func (v *VGA) Write(a uint16, b byte) {
	if v.seq[4]&8 != 0 {
		v.Planes[a&3][a&0xFFFC] = b
		return
	}
	mode := v.gfx[5] & 3
	for p := range v.Planes {
		if v.seq[2]>>p&1 == 0 {
			continue
		}
		l, x, m := v.latch[p], b, v.gfx[8]
		switch mode {
		case 1:
			v.Planes[p][a] = l
			continue
		case 0:
			if v.gfx[1]>>p&1 != 0 {
				x = -(v.gfx[0] >> p & 1)
			}
		case 2:
			x = -(b >> p & 1)
		case 3:
			x, m = -(v.gfx[0] >> p & 1), m&b
		}
		switch v.gfx[3] >> 3 & 3 {
		case 1:
			x &= l
		case 2:
			x |= l
		case 3:
			x ^= l
		}
		v.Planes[p][a] = x&m | l&^m
	}
}

func (v *VGA) Read(a uint16) byte {
	if v.seq[4]&8 != 0 {
		return v.Planes[a&3][a&0xFFFC]
	}
	for p := range v.latch {
		v.latch[p] = v.Planes[p][a]
	}
	return v.latch[v.gfx[4]&3]
}

// The card's own modes for 640x480 and 800x600 in 256 colors. The game looks
// for them by trying each mode number.
const (
	mode640 = 0x2E
	mode800 = 0x30
)

// Height is the code int 10h AH=1Bh has for the lines of such a mode, or 0.
func (v *VGA) Height() uint8 {
	switch v.mode {
	case mode640:
		return 3
	case mode800:
		return 5
	}
	return 0
}

// Mode is the BIOS mode that was set last.
func (v *VGA) Mode() uint8 { return v.mode }

// The tables' part of the video memory is the same in every mode.
const (
	TableWidth   = 336
	TableLines   = 600
	DisplayLines = 32

	tablePitch, tableAt = TableWidth / 4, 64 // in lines, below the display
)

// FullTable draws the whole table, with the display above or below it, into img
// like Picture.
func (v *VGA) FullTable(img *image.Paletted, below bool) *image.Paletted {
	size := image.Rect(0, 0, TableWidth, TableLines+DisplayLines)
	if img == nil || img.Rect != size {
		img = image.NewPaletted(size, make(color.Palette, 256))
	}
	v.palette(img.Palette)
	display, table := 0, DisplayLines
	if below {
		display, table = TableLines, 0
	}
	for y := range size.Dy() {
		row := (y - table + tableAt) * tablePitch
		if y >= display && y < display+DisplayLines {
			row = (y - display) * tablePitch
		}
		line := img.Pix[y*img.Stride:][:TableWidth]
		v.unchained(line, row, 0)
	}
	return img
}

// unchained reads a line of 256 colors, four pixels to an address, from
// address row on, shift pixels in.
func (v *VGA) unchained(line []byte, row, shift int) {
	var planes [4]*[0x10000]byte
	var at [4]uint16
	for i := range planes {
		k := i + shift
		planes[i], at[i] = &v.Planes[k&3], uint16(row+k>>2)
	}
	for n := uint16(0); len(line) >= 4; n++ {
		line[0], line[1] = planes[0][at[0]+n], planes[1][at[1]+n]
		line[2], line[3] = planes[2][at[2]+n], planes[3][at[3]+n]
		line = line[4:]
	}
}

// planar reads a line of 16 colors, eight pixels to an address.
func (v *VGA) planar(line []byte, row, shift int) {
	var colors [16]byte
	for i := range colors {
		colors[i] = v.attr[byte(i)&v.attr[0x12]] & 63
	}
	at, bit := uint16(row+shift>>3), 7-shift&7
	for x := 0; x < len(line); at++ {
		a, b, c, d := v.Planes[0][at], v.Planes[1][at], v.Planes[2][at], v.Planes[3][at]
		for ; bit >= 0 && x < len(line); bit-- {
			line[x] = colors[a>>bit&1|b>>bit&1<<1|c>>bit&1<<2|d>>bit&1<<3]
			x++
		}
		bit = 7
	}
}

func (v *VGA) palette(p color.Palette) {
	for i := range p {
		d := v.DAC[i*3 : i*3+3]
		c := color.RGBA{d[0]<<2 | d[0]>>4, d[1]<<2 | d[1]>>4, d[2]<<2 | d[2]>>4, 255}
		if p[i] != c { // putting it there allocates
			p[i] = c
		}
	}
}

// Picture draws the screen into img, which it allocates or
// resizes as needed, and returns it.
func (v *VGA) Picture(img *image.Paletted) *image.Paletted { return v.picture(img, false) }

// PictureSwapped is Picture with the lower part of a split screen, the tables'
// display, above the upper part.
func (v *VGA) PictureSwapped(img *image.Paletted) *image.Paletted { return v.picture(img, true) }

func (v *VGA) picture(img *image.Paletted, swapped bool) *image.Paletted {
	if v.mode == TextMode {
		return v.text(img)
	}
	c := &v.crtc
	over, rep := int(c[7]), (int(c[9]&31)+1)<<(c[9]>>7)
	planar := v.gfx[5]&0x40 == 0 // 16 colors, 8 pixels to a byte
	width := (int(c[1]) + 1) * 4
	if planar {
		width *= 2
	}
	height := (int(c[0x12]) | over&2<<7 | over&0x40<<3) + 1
	height /= rep
	split := int(c[0x18]) | over&0x10<<4 | int(c[9]&0x40)<<3
	pitch, start := int(c[0x13])*2, int(c[0x0C])<<8|int(c[0x0D])
	chained := v.seq[4]&8 != 0
	if chained {
		pitch, start = pitch*4, start*4
	}
	if img == nil || img.Rect.Dx() != width || img.Rect.Dy() != height {
		img = image.NewPaletted(image.Rect(0, 0, width, height), make(color.Palette, 256))
	}
	v.palette(img.Palette)
	pan := int(v.attr[0x13] >> 1 & 3)
	if planar {
		pan = int(v.attr[0x13] & 7)
	}
	lower := 0
	if swapped {
		lower = max(height-split/rep-1, 0)
	}
	for at := range height {
		y := at - lower
		if y < 0 {
			y += height
		}
		row, shift := start+y*pitch, pan
		if y*rep > split {
			row = (y - split/rep - 1) * pitch
			if v.attr[0x10]&0x20 != 0 {
				shift = 0
			}
		}
		line := img.Pix[at*img.Stride:][:width]
		switch {
		case planar:
			v.planar(line, row, shift)
		case chained:
			for x := range line {
				k := x + shift
				line[x] = v.Planes[k&3][(row+k)&0xFFFC]
			}
		default:
			v.unchained(line, row, shift)
		}
	}
	return img
}
