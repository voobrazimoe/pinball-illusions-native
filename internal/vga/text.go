package vga

import (
	"image"
	"image/color"

	"golang.org/x/image/font/basicfont"
)

const (
	TextMode = 3
	TextSize = textColumns * textRows * 2

	textColumns, textRows = 80, 25
	charWidth, charHeight = 8, 16
)

// textColors are the 16 colors of text mode as the BIOS sets them.
var textColors = func() (p color.Palette) {
	for i := range uint8(16) {
		light := i >> 3 * 0x55
		c := color.RGBA{i>>2&1*0xAA + light, i>>1&1*0xAA + light, i&1*0xAA + light, 255}
		if i == 6 {
			c.G = 0x55 // brown
		}
		p = append(p, c)
	}
	return p
}()

// text draws the text screen into img like Picture. It has its own letters,
// not the card's.
func (v *VGA) text(img *image.Paletted) *image.Paletted {
	size := image.Rect(0, 0, textColumns*charWidth, textRows*charHeight)
	if img == nil || img.Rect != size {
		img = image.NewPaletted(size, nil)
	}
	img.Palette = append(img.Palette[:0], textColors...)
	for i := range textColumns * textRows {
		char, attr := v.Text[2*i], v.Text[2*i+1]
		for y := range charHeight {
			line := img.Pix[(i/textColumns*charHeight+y)*img.Stride+i%textColumns*charWidth:][:charWidth]
			for x := range line {
				line[x] = attr >> 4 & 7
				if inked(char, x, y) {
					line[x] = attr & 15
				}
			}
		}
	}
	return img
}

// InsertRow moves the text from row on down by one, and leaves a copy of the
// row there.
func (v *VGA) InsertRow(row int) {
	const pitch = 2 * textColumns
	copy(v.Text[(row+1)*pitch:], v.Text[row*pitch:(textRows-1)*pitch])
}

// Print writes over text on the screen, in the color that is where it starts.
func (v *VGA) Print(row, column int, text string) {
	at := v.Text[2*(row*textColumns+column):]
	color := at[1]
	for i := range len(text) {
		at[2*i], at[2*i+1] = text[i], color
	}
}

// lines are the box characters from B3h on: the number of strokes up, down,
// left and right.
var lines = [...][4]uint8{
	{1, 1, 0, 0}, {1, 1, 1, 0}, {1, 1, 2, 0}, {2, 2, 1, 0}, {0, 2, 1, 0}, {0, 1, 2, 0}, {2, 2, 2, 0}, {2, 2, 0, 0},
	{0, 2, 2, 0}, {2, 0, 2, 0}, {2, 0, 1, 0}, {1, 0, 2, 0}, {0, 1, 1, 0}, {1, 0, 0, 1}, {1, 0, 1, 1}, {0, 1, 1, 1},
	{1, 1, 0, 1}, {0, 0, 1, 1}, {1, 1, 1, 1}, {1, 1, 0, 2}, {2, 2, 0, 1}, {2, 0, 0, 2}, {0, 2, 0, 2}, {2, 0, 2, 2},
	{0, 2, 2, 2}, {2, 2, 0, 2}, {0, 0, 2, 2}, {2, 2, 2, 2}, {1, 0, 2, 2}, {2, 0, 1, 1}, {0, 1, 2, 2}, {0, 2, 1, 1},
	{2, 0, 0, 1}, {1, 0, 0, 2}, {0, 1, 0, 2}, {0, 2, 0, 1}, {2, 2, 1, 1}, {1, 1, 2, 2}, {1, 0, 1, 0}, {0, 1, 0, 1},
}

// inked tells whether character c of code page 437 has ink at x, y.
func inked(c byte, x, y int) bool {
	switch {
	case c > ' ' && c < 0x7F:
		f := basicfont.Face7x13
		y -= 2
		if x >= f.Width || y < 0 || y >= f.Height {
			return false
		}
		_, _, _, a := f.Mask.At(x, (int(c)-' ')*f.Height+y).RGBA()
		return a != 0
	case c >= 0xB0 && c <= 0xB2: // shades
		return [3]bool{(x+2*y)%4 == 0, (x+y)%2 == 0, (x+2*y)%4 != 0}[c-0xB0]
	case c >= 0xDB && c <= 0xDF: // blocks: all, lower, left, right, upper half
		return [5]bool{true, y >= 8, x < 4, x >= 4, y < 8}[c-0xDB]
	case c >= 0xB3 && c <= 0xDA:
		l := lines[c-0xB3]
		// a single stroke is at 0, double ones at 1 and -1 from the middle
		across, down := x-3, y-7
		return stroke(l[0], across, down <= 1) || stroke(l[1], across, down >= -1) ||
			stroke(l[2], down, across <= 1) || stroke(l[3], down, across >= -1)
	}
	return false
}

func stroke(n uint8, off int, here bool) bool {
	return here && (n == 1 && off == 0 || n == 2 && (off == 1 || off == -1))
}
